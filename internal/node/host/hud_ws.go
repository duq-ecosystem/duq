package host

import (
	"bufio"
	"context"
	"crypto/sha1" //nolint:gosec // RFC 6455 WebSocket handshake requires SHA-1.
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

type wsConn struct {
	netConn net.Conn
	br      *bufio.Reader
	writeMu sync.Mutex
}

func (c *wsConn) writeJSON(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.writeFrame(0x81, b)
}

func (c *wsConn) writeFrame(op byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	var hdr [10]byte
	hdr[0] = op
	n := len(payload)
	hLen := 2
	switch {
	case n < 126:
		hdr[1] = byte(n)
	case n <= 0xffff:
		hdr[1] = 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(n))
		hLen = 4
	default:
		hdr[1] = 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(n))
		hLen = 10
	}
	if _, err := c.netConn.Write(hdr[:hLen]); err != nil {
		return err
	}
	if n > 0 {
		if _, err := c.netConn.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func (c *wsConn) readText() ([]byte, error) {
	for {
		op, payload, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch op {
		case 0x8:
			return nil, io.EOF
		case 0x9:
			if err := c.writeFrame(0x8A, payload); err != nil {
				return nil, err
			}
		case 0x1, 0x2:
			return payload, nil
		}
	}
}

func (c *wsConn) readFrame() (byte, []byte, error) {
	var head [2]byte
	if _, err := io.ReadFull(c.br, head[:]); err != nil {
		return 0, nil, err
	}
	op := head[0] & 0x0f
	masked := head[1]&0x80 != 0
	length, err := c.readFrameLen(head[1] & 0x7f)
	if err != nil {
		return 0, nil, err
	}
	if length > 64*1024 {
		return 0, nil, errors.New("ws frame too large")
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(c.br, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return op, payload, nil
}

func (c *wsConn) readFrameLen(shortLen byte) (uint64, error) {
	switch shortLen {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return 0, err
		}
		return uint64(binary.BigEndian.Uint16(ext[:])), nil
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return 0, err
		}
		return binary.BigEndian.Uint64(ext[:]), nil
	default:
		return uint64(shortLen), nil
	}
}

func (c *wsConn) close() {
	if err := c.netConn.Close(); err != nil {
		return
	}
}

func (s *HudServer) handleWS(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "upgrade required", http.StatusUpgradeRequired)
		return
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		http.Error(w, "missing websocket key", http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijack unsupported", http.StatusInternalServerError)
		return
	}
	nc, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	if err := writeWSUpgrade(rw, key); err != nil {
		if cErr := nc.Close(); cErr != nil {
			return
		}
		return
	}
	conn := &wsConn{netConn: nc, br: rw.Reader}
	defer conn.close()
	s.serveWS(r.Context(), conn)
}

func writeWSUpgrade(rw *bufio.ReadWriter, key string) error {
	h := sha1.Sum([]byte(key + wsGUID)) //nolint:gosec // RFC 6455 WebSocket handshake requires SHA-1.
	accept := base64.StdEncoding.EncodeToString(h[:])
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := rw.WriteString(resp); err != nil {
		return err
	}
	return rw.Flush()
}

func (s *HudServer) serveWS(parentCtx context.Context, conn *wsConn) {
	ctx, cancel := context.WithCancel(parentCtx)
	defer cancel()

	ch := make(chan []byte, 16)
	s.mu.Lock()
	initial := s.snapshotLocked()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()

	if err := writeWSState(conn, initial); err != nil {
		return
	}
	go s.pumpWSState(ctx, conn, ch, cancel)
	go s.pumpWSHistory(ctx, conn)

	for {
		raw, err := conn.readText()
		if err != nil {
			return
		}
		s.handleWSCommand(ctx, conn, raw)
	}
}

func writeWSState(conn *wsConn, raw []byte) error {
	return conn.writeJSON(struct {
		Type  string          `json:"type"`
		State json.RawMessage `json:"state"`
	}{Type: "state", State: raw})
}

func (s *HudServer) pumpWSState(ctx context.Context, conn *wsConn, ch <-chan []byte, cancel context.CancelFunc) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-ch:
			if err := writeWSState(conn, msg); err != nil {
				cancel()
				return
			}
		}
	}
}

func (s *HudServer) pumpWSHistory(ctx context.Context, conn *wsConn) {
	sendItems := func(items json.RawMessage) error {
		return conn.writeJSON(struct {
			Type  string          `json:"type"`
			Items json.RawMessage `json:"items"`
		}{Type: "history", Items: items})
	}
	connected, err := s.streamWatchActivity(ctx, sendItems)
	if connected {
		// Upstream WatchActivity ended while HUD is still open; close WS so client reconnects cleanly.
		conn.close()
		return
	}
	if err != nil || strings.TrimSpace(s.cfg.ClientOrigin) == "" {
		s.sendFallbackHistory(ctx, sendItems)
	}
}

func (s *HudServer) sendFallbackHistory(ctx context.Context, sendItems func(json.RawMessage) error) {
	raw := s.fetchHistoryRaw(ctx)
	var parsed struct {
		Items json.RawMessage `json:"items"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Items) == 0 {
		parsed.Items = json.RawMessage(`[]`)
	}
	if err := sendItems(parsed.Items); err != nil {
		return
	}
}

func (s *HudServer) handleWSCommand(ctx context.Context, conn *wsConn, raw []byte) {
	var req struct {
		Action string `json:"action"`
		X      int    `json:"x"`
		Y      int    `json:"y"`
	}
	if json.Unmarshal(raw, &req) != nil {
		return
	}
	switch req.Action {
	case "drag_start":
		s.ApplyDrag(true, req.X, req.Y)
	case "drag_move":
		s.ApplyDrag(false, req.X, req.Y)
	case "sync_history":
		s.sendFallbackHistory(ctx, func(items json.RawMessage) error {
			return conn.writeJSON(struct {
				Type  string          `json:"type"`
				Items json.RawMessage `json:"items"`
			}{Type: "history", Items: items})
		})
	default:
		s.ApplyAction(req.Action)
	}
}

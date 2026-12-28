package host

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/coder/websocket"
)

const wsMaxMessageBytes = 64 * 1024

func closeWSNow(conn *websocket.Conn) {
	if err := conn.CloseNow(); err != nil {
		return
	}
}

func writeWSJSON(ctx context.Context, conn *websocket.Conn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return conn.Write(ctx, websocket.MessageText, b)
}

func (s *HudServer) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(wsMaxMessageBytes)
	defer closeWSNow(conn)
	s.serveWS(r.Context(), conn)
}

func (s *HudServer) serveWS(parentCtx context.Context, conn *websocket.Conn) {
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

	if err := writeWSState(ctx, conn, initial); err != nil {
		return
	}
	go s.pumpWSState(ctx, conn, ch, cancel)
	go s.pumpWSHistory(ctx, conn)

	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			return
		}
		s.handleWSCommand(ctx, conn, raw)
	}
}

func writeWSState(ctx context.Context, conn *websocket.Conn, raw []byte) error {
	return writeWSJSON(ctx, conn, struct {
		Type  string          `json:"type"`
		State json.RawMessage `json:"state"`
	}{Type: "state", State: raw})
}

func (s *HudServer) pumpWSState(ctx context.Context, conn *websocket.Conn, ch <-chan []byte, cancel context.CancelFunc) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-ch:
			if err := writeWSState(ctx, conn, msg); err != nil {
				cancel()
				return
			}
		}
	}
}

func (s *HudServer) pumpWSHistory(ctx context.Context, conn *websocket.Conn) {
	sendItems := func(items json.RawMessage) error {
		return writeWSJSON(ctx, conn, struct {
			Type  string          `json:"type"`
			Items json.RawMessage `json:"items"`
		}{Type: "history", Items: items})
	}
	connected, err := s.streamWatchActivity(ctx, sendItems)
	if connected {
		// Upstream WatchActivity ended while HUD is still open; close WS so client reconnects cleanly.
		closeWSNow(conn)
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

func (s *HudServer) handleWSCommand(ctx context.Context, conn *websocket.Conn, raw []byte) {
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
			return writeWSJSON(ctx, conn, struct {
				Type  string          `json:"type"`
				Items json.RawMessage `json:"items"`
			}{Type: "history", Items: items})
		})
	default:
		s.ApplyAction(req.Action)
	}
}

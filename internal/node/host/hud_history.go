package host

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

func (s *HudServer) handleHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSONBytes(w, s.fetchHistoryRaw(r.Context()))
}

func (s *HudServer) fetchHistoryRaw(ctx context.Context) []byte {
	empty := []byte(`{"items":[]}`)
	if strings.TrimSpace(s.cfg.ClientOrigin) == "" || s.cfg.Transport == nil {
		return empty
	}
	body, err := json.Marshal(struct {
		Limit            int  `json:"limit"`
		ConversationOnly bool `json:"conversationOnly"`
	}{Limit: 30, ConversationOnly: true})
	if err != nil {
		return empty
	}
	endpoint := strings.TrimRight(s.cfg.ClientOrigin, "/") + "/duq.client.v1.ClientService/ListActivity"
	req, err := s.newClientRequest(ctx, endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return empty
	}
	resp, err := (&http.Client{Transport: s.cfg.Transport}).Do(req)
	if err != nil {
		return empty
	}
	defer func() {
		if cErr := resp.Body.Close(); cErr != nil {
			_ = cErr
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		return empty
	}
	return raw
}

func (s *HudServer) newClientRequest(ctx context.Context, endpoint, contentType string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return nil, err
	}
	authID := s.cfg.NodeID
	if authID == "" {
		authID = s.cfg.NodeName
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Authorization", "node "+authID+":"+s.cfg.NodeKey)
	return req, nil
}

func (s *HudServer) streamWatchActivity(ctx context.Context, sendItems func(json.RawMessage) error) (bool, error) {
	if strings.TrimSpace(s.cfg.ClientOrigin) == "" || s.cfg.Transport == nil {
		return false, nil
	}
	payload, err := json.Marshal(struct {
		Limit            int  `json:"limit"`
		ConversationOnly bool `json:"conversationOnly"`
	}{Limit: 30, ConversationOnly: true})
	if err != nil {
		return false, err
	}
	frame := encodeConnectFrame(payload)
	endpoint := strings.TrimRight(s.cfg.ClientOrigin, "/") + "/duq.client.v1.ClientService/WatchActivity"
	req, err := s.newClientRequest(ctx, endpoint, "application/connect+json", bytes.NewReader(frame))
	if err != nil {
		return false, err
	}
	resp, err := (&http.Client{Transport: s.cfg.Transport}).Do(req)
	if err != nil {
		return false, err
	}
	defer func() {
		if cErr := resp.Body.Close(); cErr != nil {
			_ = cErr
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return false, errors.New("watch activity rejected")
	}
	return true, readConnectStream(resp.Body, sendItems)
}

func encodeConnectFrame(payload []byte) []byte {
	frame := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload))) //nolint:gosec // payload is small fixed JSON request.
	copy(frame[5:], payload)
	return frame
}

func readConnectStream(r io.Reader, sendItems func(json.RawMessage) error) error {
	var hdr [5]byte
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(hdr[1:5])
		if n > 1<<20 {
			return errors.New("connect frame too large")
		}
		buf := make([]byte, n)
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		if hdr[0]&0x02 != 0 {
			return nil
		}
		var msg struct {
			Items json.RawMessage `json:"items"`
		}
		if json.Unmarshal(buf, &msg) != nil {
			continue
		}
		if len(msg.Items) == 0 {
			msg.Items = json.RawMessage(`[]`)
		}
		if err := sendItems(msg.Items); err != nil {
			return err
		}
	}
}

func writeJSONBytes(w http.ResponseWriter, b []byte) {
	if _, err := w.Write(b); err != nil {
		return
	}
}

// WaitShutdown blocks until ctx is done or server closes.
func (s *HudServer) waitShutdown(ctx context.Context, srv *http.Server) {
	<-ctx.Done()
	if err := srv.Close(); err != nil {
		return
	}
}

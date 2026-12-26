package host

import (
	"bytes"
	"context"
	"encoding/json"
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
	if strings.TrimSpace(s.cfg.ClientOrigin) == "" || s.cfg.Transport == nil {
		writeJSONBytes(w, []byte(`{"items":[]}`))
		return
	}
	authID := s.cfg.NodeID
	if authID == "" {
		authID = s.cfg.NodeName
	}
	body, err := json.Marshal(struct {
		Limit            int  `json:"limit"`
		ConversationOnly bool `json:"conversationOnly"`
	}{Limit: 30, ConversationOnly: true})
	if err != nil {
		writeJSONBytes(w, []byte(`{"items":[]}`))
		return
	}
	endpoint := strings.TrimRight(s.cfg.ClientOrigin, "/") + "/duq.client.v1.ClientService/ListActivity"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Authorization", "node "+authID+":"+s.cfg.NodeKey)

	resp, err := (&http.Client{Transport: s.cfg.Transport}).Do(req)
	if err != nil {
		writeJSONBytes(w, []byte(`{"items":[]}`))
		return
	}
	defer func() {
		if cErr := resp.Body.Close(); cErr != nil {
			_ = cErr
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		writeJSONBytes(w, []byte(`{"items":[]}`))
		return
	}
	writeJSONBytes(w, raw)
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

package host

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
	"github.com/duq-ecosystem/duq/internal/gen/duq/client/v1/clientv1connect"
)

func (s *HudServer) clientService(opts ...connect.ClientOption) (clientv1connect.ClientServiceClient, bool) {
	origin := strings.TrimRight(strings.TrimSpace(s.cfg.ClientOrigin), "/")
	if origin == "" || s.cfg.Transport == nil {
		return nil, false
	}
	return clientv1connect.NewClientServiceClient(&http.Client{Transport: s.cfg.Transport}, origin, opts...), true
}

func withNodeAuth[T any](s *HudServer, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	authID := s.cfg.NodeID
	if authID == "" {
		authID = s.cfg.NodeName
	}
	req.Header().Set("Authorization", "node "+authID+":"+s.cfg.NodeKey)
	return req
}

func marshalActivityItems(items []*clientv1.ActivityItem) json.RawMessage {
	if len(items) == 0 {
		return json.RawMessage(`[]`)
	}
	raw, err := protojson.Marshal(&clientv1.ListActivityResponse{Items: items})
	if err != nil {
		return json.RawMessage(`[]`)
	}
	var parsed struct {
		Items json.RawMessage `json:"items"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Items) == 0 {
		return json.RawMessage(`[]`)
	}
	return parsed.Items
}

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
	client, ok := s.clientService(connect.WithProtoJSON())
	if !ok {
		return empty
	}
	resp, err := client.ListActivity(ctx, withNodeAuth(s, &clientv1.ListActivityRequest{
		Limit:            30,
		ConversationOnly: true,
	}))
	if err != nil || len(resp.Msg.GetItems()) == 0 {
		return empty
	}
	raw, err := protojson.Marshal(resp.Msg)
	if err != nil {
		return empty
	}
	return raw
}

func (s *HudServer) streamWatchActivity(ctx context.Context, sendItems func(json.RawMessage) error) (bool, error) {
	client, ok := s.clientService(connect.WithProtoJSON())
	if !ok {
		return false, nil
	}
	stream, err := client.WatchActivity(ctx, withNodeAuth(s, &clientv1.WatchActivityRequest{
		Limit:            30,
		ConversationOnly: true,
	}))
	if err != nil {
		return false, err
	}
	defer func() {
		if cErr := stream.Close(); cErr != nil {
			_ = cErr
		}
	}()
	received := false
	for stream.Receive() {
		received = true
		if err := sendItems(marshalActivityItems(stream.Msg().GetItems())); err != nil {
			return true, err
		}
	}
	if err := stream.Err(); err != nil {
		return received, err
	}
	return true, nil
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

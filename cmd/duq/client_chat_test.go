package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	nodechannel "github.com/duq-ecosystem/duq/internal/channel/node"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// Pipeline: Node HUD sends multimodal chat messages and serves turn media without WebSocket base64
func TestPipelineNodeHUDSendsMultimodalChatMessagesAndServesTurnMediaWithoutWebSocketBase64(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	sec := secretstest.New()
	rawKey := strings.Repeat("ab", 32)
	key, err := nodes.ParseKey(rawKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.Put(ctx, secrets.Node("laptop"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	nodeStore := stubNodesStore{records: []nodes.Record{{
		ID:    "11111111-1111-4111-8111-111111111111",
		Name:  mustLaptopName(t),
		Title: "Ноутбук",
	}}}

	id := identitytest.New()
	if err := id.PairOwner(ctx, identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	tg := channeltest.New("telegram")
	nodeCh := nodechannel.New(nil, slog.New(slog.DiscardHandler))

	sig := newActivitySignal()
	j := journaltest.New()
	nj := notifyingJournal{Journal: j, sig: sig}

	eng := enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
		last := req.Messages[len(req.Messages)-1]
		if !last.HasBlobs() {
			return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "no blobs")}, nil
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "saw image and video")}, nil
	})
	store := connectorstest.New()
	mgr := manager.New(manager.Dependencies{
		Store: store, Decisions: store, Servers: connectorstest.NewServers(),
		Registry: &connectorstest.Registry{}, Keys: store.Secrets(),
		SignIns: manager.NewSignIns(ctx), Return: &connectorstest.Return{},
		Notify: func(context.Context, string) {},
	}, manager.Config{HubURL: "https://duq.example", SignInStart: time.Second, SignInTimeout: time.Second, Text: 1024})
	prov, err := manager.NewProvider(mgr)
	if err != nil {
		t.Fatal(err)
	}
	disc, err := discovery.New(discovery.Limits{Search: 5, Listing: 5})
	if err != nil {
		t.Fatal(err)
	}
	ag, err := agent.New(agent.Parts{
		Log:            slog.New(slog.DiscardHandler),
		Engine:         eng,
		EngineName:     "native",
		Gate:           approval.NewGate(prov),
		Tools:          disc.Of,
		Journal:        nj,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      1,
		Version:        agent.Version{Name: "1.0.0", Notes: func(string) ([]agent.Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{tg, nodeCh},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ag.Start(ctx); err != nil {
		t.Fatal(err)
	}
	runErr := make(chan error, 1)
	go func() { runErr <- ag.Run(ctx) }()

	cs := clientStatus{
		nodesStore: nodeStore,
		records:    j,
		watch:      sig,
	}
	msgr := clientMessenger{nodeCh: nodeCh, nodesStore: nodeStore, maxBytes: 1 << 20}

	auth := "node 11111111-1111-4111-8111-111111111111:" + rawKey
	authCtx := clientHandlerAuthCtx(ctx, t, sec, nodeStore, auth)

	pushes := make(chan []client.ActivityItem, 8)
	watchDone := make(chan error, 1)
	go func() {
		watchDone <- cs.WatchActivity(ctx, 10, true, func(items []client.ActivityItem) error {
			pushes <- items
			return nil
		})
	}()

	if err := msgr.SendMessage(authCtx, client.InboundMessage{
		ID:   "hud-mm-1",
		Text: "check these",
		Attachments: []client.MessageAttachment{
			{Name: "shot.png", MimeType: "image/png", Data: []byte("png-bytes")},
			{Name: "clip.mp4", MimeType: "video/mp4", Data: []byte("mp4-bytes")},
		},
	}); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}

	var answered *client.ActivityItem
	for answered == nil {
		items := <-pushes
		for i := range items {
			if items[i].Answer == "saw image and video" {
				answered = &items[i]
				break
			}
		}
	}
	if answered.Modality != "text" || answered.Channel != "Ноутбук" || len(answered.Media) != 2 ||
		answered.Media[0].Name != "shot.png" || answered.Media[0].SizeBytes != 9 ||
		answered.Media[1].Name != "clip.mp4" || answered.Media[1].SizeBytes != 9 {
		t.Fatalf("answered item = %+v", answered)
	}

	blob, err := cs.TurnMedia(ctx, answered.Turn, 1)
	if err != nil || blob.MimeType != "video/mp4" || string(blob.Data) != "mp4-bytes" {
		t.Fatalf("TurnMedia = (%+v, %v)", blob, err)
	}
	if _, err := cs.TurnMedia(ctx, answered.Turn, 9); !errors.Is(err, client.ErrMediaNotFound) {
		t.Fatalf("TurnMedia(missing) = %v, want ErrMediaNotFound", err)
	}

	// Messenger refusal checks.
	for _, tc := range []struct {
		name   string
		m      clientMessenger
		authed bool
		msg    client.InboundMessage
	}{
		{"nil nodeCh", clientMessenger{}, true, client.InboundMessage{Text: "x"}},
		{"non-node auth", msgr, false, client.InboundMessage{Text: "x"}},
		{"empty msg", msgr, true, client.InboundMessage{Text: "   "}},
		{"empty attachment", msgr, true, client.InboundMessage{Attachments: []client.MessageAttachment{{Name: "a.bin"}}}},
		{"oversized", msgr, true, client.InboundMessage{Attachments: []client.MessageAttachment{{Name: "big.bin", Data: make([]byte, 2<<20)}}}},
	} {
		callCtx := ctx
		if tc.authed {
			callCtx = authCtx
		}
		if err := tc.m.SendMessage(callCtx, tc.msg); err == nil {
			t.Errorf("%s: expected refusal error", tc.name)
		}
	}

	cancel()
	if err := <-watchDone; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("WatchActivity exit = %v", err)
	}
	if err := <-runErr; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("agent.Run exit = %v", err)
	}
}

func clientHandlerAuthCtx(ctx context.Context, t *testing.T, sec secrets.Store, nodeStore stubNodesStore, auth string) context.Context {
	t.Helper()
	var captured context.Context
	m := clientMessengerStub(func(c context.Context, _ client.InboundMessage) error {
		captured = c
		return nil
	})
	db := database{secrets: sec, nodes: nodeStore}
	_, h := client.Handler(nil, nil, nil, nil, nil, func(c context.Context, hdr string) error {
		nodeAuth, ok := strings.CutPrefix(hdr, "node ")
		if !ok {
			return errors.New("missing node auth")
		}
		return validateNodeAuth(c, db, nodeAuth)
	}, client.WithMessenger(m))
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/duq.client.v1.ClientService/SendMessage", strings.NewReader(`{"text":"probe"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Authorization", auth)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || captured == nil || client.AuthHeader(captured) != auth {
		t.Fatalf("auth probe = (%d, %q, auth=%q)", rec.Code, rec.Body.String(), func() string {
			if captured == nil {
				return ""
			}
			return client.AuthHeader(captured)
		}())
	}
	return captured
}

type clientMessengerStub func(context.Context, client.InboundMessage) error

func (f clientMessengerStub) SendMessage(ctx context.Context, msg client.InboundMessage) error {
	return f(ctx, msg)
}

func TestClientChatRefusalType(t *testing.T) {
	t.Parallel()
	var ref connectors.ActionRefusalError
	err := (clientMessenger{}).SendMessage(t.Context(), client.InboundMessage{Text: "hi"})
	if !errors.As(err, &ref) {
		t.Fatalf("expected ActionRefusalError, got %T", err)
	}
}

func TestEqualActivityItem(t *testing.T) {
	t.Parallel()
	base := client.ActivityItem{
		Turn: 10, At: "2026-12-26T00:00:00Z", Kind: "message", Input: "hi",
		Answer: "hello", Outcome: "answered", Error: "", Channel: "Laptop", Modality: "text",
		Media: []client.MediaRef{{Index: 0, Name: "a.png", MimeType: "image/png", SizeBytes: 4, Role: "user"}},
	}
	if !equalActivityItem(base, base) {
		t.Fatal("identical items must compare equal")
	}
	mutations := []func(*client.ActivityItem){
		func(i *client.ActivityItem) { i.Turn = 11 },
		func(i *client.ActivityItem) { i.At = "2026-12-26T00:00:01Z" },
		func(i *client.ActivityItem) { i.Kind = "command" },
		func(i *client.ActivityItem) { i.Input = "other" },
		func(i *client.ActivityItem) { i.Answer = "other" },
		func(i *client.ActivityItem) { i.Outcome = "failed" },
		func(i *client.ActivityItem) { i.Error = "boom" },
		func(i *client.ActivityItem) { i.Channel = "Telegram" },
		func(i *client.ActivityItem) { i.Modality = "voice" },
		func(i *client.ActivityItem) { i.Media = nil },
		func(i *client.ActivityItem) {
			i.Media = []client.MediaRef{{Index: 0, Name: "b.png", MimeType: "image/png", SizeBytes: 4, Role: "user"}}
		},
	}
	for idx, mutate := range mutations {
		other := base
		mutate(&other)
		if equalActivityItem(base, other) {
			t.Fatalf("mutation %d compared equal", idx)
		}
	}
}

func TestClientStatusTurnMediaEdgeCases(t *testing.T) {
	t.Parallel()
	if _, err := (clientStatus{}).TurnMedia(t.Context(), 1, 0); !errors.Is(err, client.ErrMediaNotFound) {
		t.Fatalf("nil records err = %v", err)
	}
	j := journaltest.New()
	st := clientStatus{records: j}
	for _, tc := range []struct {
		turn int64
		idx  int
	}{{0, 0}, {-1, 0}, {1, -1}, {99, 0}} {
		if _, err := st.TurnMedia(t.Context(), tc.turn, tc.idx); !errors.Is(err, client.ErrMediaNotFound) {
			t.Fatalf("TurnMedia(%d, %d) = %v, want ErrMediaNotFound", tc.turn, tc.idx, err)
		}
	}
}

func TestClientMessengerAndAttachmentSanitize(t *testing.T) {
	t.Parallel()
	nodeCh := nodechannel.New(nil, slog.New(slog.DiscardHandler))
	sec := secretstest.New()
	rawKey := strings.Repeat("ab", 32)
	nodeKey, err := nodes.ParseKey(rawKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.Put(t.Context(), secrets.Node("laptop"), nodeKey.Hash()); err != nil {
		t.Fatal(err)
	}
	ns := stubNodesStore{records: []nodes.Record{{Name: mustLaptopName(t), Title: "Laptop"}}}
	m := clientMessenger{nodeCh: nodeCh, nodesStore: ns, maxBytes: 100}
	ctx := clientHandlerAuthCtx(t.Context(), t, sec, ns, "node laptop:"+rawKey)

	authCtx := func(hdr string) context.Context {
		var captured context.Context
		_, h := client.Handler(nil, nil, nil, nil, nil, func(context.Context, string) error { return nil },
			client.WithMessenger(clientMessengerStub(func(c context.Context, _ client.InboundMessage) error {
				captured = c
				return nil
			})))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/duq.client.v1.ClientService/SendMessage", strings.NewReader(`{"text":"probe"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("Authorization", hdr)
		h.ServeHTTP(httptest.NewRecorder(), req)
		return captured
	}

	for _, badCtx := range []context.Context{t.Context(), authCtx("node laptop"), authCtx("node !!!:abc")} {
		var ref connectors.ActionRefusalError
		if err := m.SendMessage(badCtx, client.InboundMessage{Text: "hi"}); !errors.As(err, &ref) {
			t.Fatalf("expected ActionRefusalError, got %v", err)
		}
	}
	var blankRef connectors.ActionRefusalError
	if err := m.SendMessage(ctx, client.InboundMessage{Text: "   "}); !errors.As(err, &blankRef) {
		t.Fatalf("expected ActionRefusalError for blank text, got %v", err)
	}
	gotIDs := make(chan string, 2)
	rxCtx, rxCancel := context.WithCancel(t.Context())
	defer rxCancel()
	go func() {
		if rErr := nodeCh.Receive(rxCtx, func(_ context.Context, in channel.Inbound) error {
			gotIDs <- in.ID
			return nil
		}); rErr != nil {
			_ = rErr
		}
	}()
	if err := m.SendMessage(ctx, client.InboundMessage{ID: "", Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	if err := m.SendMessage(ctx, client.InboundMessage{ID: "custom-id", Text: "world"}); err != nil {
		t.Fatal(err)
	}
	if id1, id2 := <-gotIDs, <-gotIDs; len(id1) != 32 || id2 != "custom-id" {
		t.Fatalf("received IDs = (%q, %q)", id1, id2)
	}
}

func TestAttachmentSanitize(t *testing.T) {
	t.Parallel()
	got, err := sanitizeAttachments(nil, 10)
	if err != nil || got != nil {
		t.Fatalf("empty sanitize = (%v, %v)", got, err)
	}
	if _, err := sanitizeAttachments([]client.MessageAttachment{{Name: "a"}}, 10); err == nil {
		t.Fatal("expected error for empty attachment data")
	}
	exact, err := sanitizeAttachments([]client.MessageAttachment{
		{Name: ".", MimeType: "image/png; charset=utf-8", Data: []byte("12345")},
		{Name: "dir/note.txt", MimeType: "application/octet-stream", Data: []byte("67890")},
	}, 10)
	if err != nil || len(exact) != 2 || exact[0].Name != "attachment" || exact[0].MimeType != "image/png" || exact[1].Name != "note.txt" || exact[1].MimeType != "text/plain" {
		t.Fatalf("exact sanitize = (%+v, %v)", exact, err)
	}
	if _, err := sanitizeAttachments([]client.MessageAttachment{
		{Name: "a", Data: []byte("123456")},
		{Name: "b", Data: []byte("78901")},
	}, 10); err == nil {
		t.Fatal("expected error when attachments exceed maxBytes")
	}
	if gotMime := resolveAttachmentMime("blob.unknownbin", "", []byte("%PDF-1.4\n")); gotMime != "application/pdf" {
		t.Fatalf("resolveAttachmentMime = %q, want application/pdf", gotMime)
	}
}

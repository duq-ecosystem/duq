package mcp

import (
	"context"
	"net/http"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// Pipeline: Core holds no board-specific connector logic
func TestSessionResourcesAndSubscription(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	subCh := make(chan string, 1)
	unsubCh := make(chan string, 1)
	srv := sdk.NewServer(&sdk.Implementation{Name: "board", Version: "1.0"}, &sdk.ServerOptions{
		Capabilities: &sdk.ServerCapabilities{
			Resources: &sdk.ResourceCapabilities{Subscribe: true},
		},
		SubscribeHandler: func(_ context.Context, req *sdk.SubscribeRequest) error {
			subCh <- req.Params.URI
			return nil
		},
		UnsubscribeHandler: func(_ context.Context, req *sdk.UnsubscribeRequest) error {
			unsubCh <- req.Params.URI
			return nil
		},
	})
	srv.AddResource(&sdk.Resource{
		URI:      "board://projects/duq/feed",
		Name:     "duq_feed",
		MIMEType: "application/json",
	}, func(_ context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{
			URI: req.Params.URI, MIMEType: "application/json", Text: `{"items":[{"id":1}]}`,
		}}}, nil
	})

	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv }, &sdk.StreamableHTTPOptions{
		Stateless:       true,
		StreamKeepAlive: 50 * time.Millisecond,
	})
	c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)

	sess, failed, err := c.Open(ctx, connectors.Server{URL: "https://hub.example/mcp"})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open: failed=%+v err=%v", failed, err)
	}
	defer sess.Close()

	resSess, ok := sess.(connectors.Resources)
	if !ok {
		t.Fatal("session does not implement connectors.Resources")
	}

	list, failed, err := resSess.Resources(ctx)
	if failed.Occurred() || err != nil {
		t.Fatalf("Resources: failed=%+v err=%v", failed, err)
	}
	if len(list) != 1 || list[0].URI != "board://projects/duq/feed" {
		t.Fatalf("got resources %+v", list)
	}

	content, failed, err := resSess.ReadResource(ctx, "board://projects/duq/feed")
	if failed.Occurred() || err != nil {
		t.Fatalf("ReadResource: failed=%+v err=%v", failed, err)
	}
	if content.Text != `{"items":[{"id":1}]}` {
		t.Fatalf("got text %q", content.Text)
	}

	if failed, err := resSess.Subscribe(ctx, "board://projects/duq/feed"); failed.Occurred() || err != nil {
		t.Fatalf("Subscribe: failed=%+v err=%v", failed, err)
	}
	if got := <-subCh; got != "board://projects/duq/feed" {
		t.Fatalf("subscribed URI = %q", got)
	}

	if err := srv.ResourceUpdated(ctx, &sdk.ResourceUpdatedNotificationParams{URI: "board://projects/duq/feed"}); err != nil {
		t.Fatalf("ResourceUpdated: %v", err)
	}
	select {
	case got := <-resSess.Updated():
		if got != "board://projects/duq/feed" {
			t.Fatalf("updated URI = %q", got)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for Updated()")
	}

	if failed, err := resSess.Unsubscribe(ctx, "board://projects/duq/feed"); failed.Occurred() || err != nil {
		t.Fatalf("Unsubscribe: failed=%+v err=%v", failed, err)
	}
	if got := <-unsubCh; got != "board://projects/duq/feed" {
		t.Fatalf("unsubscribed URI = %q", got)
	}
	if rc, ok := sess.(connectors.ResourcesChanged); !ok || rc.ResourcesChanged() != nil {
		t.Fatalf("ResourcesChanged() on server without resources.listChanged = (%v, %+v); want (true, nil)", ok, rc)
	}
	if raw, ok := sess.(*session); ok {
		raw.sayResources()
	}
}

func TestSessionResourcesChangedSignalsDynamicAdditions(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	srv := sdk.NewServer(&sdk.Implementation{Name: "board", Version: "1.0"}, &sdk.ServerOptions{
		Capabilities: &sdk.ServerCapabilities{
			Resources: &sdk.ResourceCapabilities{Subscribe: true, ListChanged: true},
		},
		SubscribeHandler:   func(context.Context, *sdk.SubscribeRequest) error { return nil },
		UnsubscribeHandler: func(context.Context, *sdk.UnsubscribeRequest) error { return nil },
	})
	readResource := func(_ context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{
			URI: req.Params.URI, MIMEType: "application/json", Text: `{"items":[{"id":1}]}`,
		}}}, nil
	}
	srv.AddResource(&sdk.Resource{
		URI:      "board://projects/duq/feed",
		Name:     "duq_feed",
		MIMEType: "application/json",
	}, readResource)

	handler := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return srv }, &sdk.StreamableHTTPOptions{
		Stateless: true,
	})
	c := newClient(t, handlerTransport{t: t, handler: handler}, resultLimit, bodyLimit, discard)
	sess, failed, err := c.Open(ctx, connectors.Server{URL: "https://hub.example/mcp"})
	if failed.Occurred() || err != nil {
		t.Fatalf("Open: failed=%+v err=%v", failed, err)
	}
	defer sess.Close()

	rc, ok := sess.(connectors.ResourcesChanged)
	if !ok {
		t.Fatal("session does not implement connectors.ResourcesChanged")
	}
	changed := rc.ResourcesChanged()
	if changed == nil {
		t.Fatal("ResourcesChanged() = nil; want channel for server declaring resources.listChanged")
	}

	srv.AddResource(&sdk.Resource{
		URI:      "board://projects/hub/feed",
		Name:     "hub_feed",
		MIMEType: "application/json",
	}, readResource)

	select {
	case <-changed:
	case <-ctx.Done():
		t.Fatal("timed out waiting for ResourcesChanged() after AddResource")
	}

	next := rc.ResourcesChanged()
	if next == nil {
		t.Fatal("ResourcesChanged() after notification = nil; want replacement channel")
	}
	select {
	case <-next:
		t.Fatal("replacement ResourcesChanged() closed before another list change")
	default:
	}

	list, failed, err := resourcesOf(t, sess).Resources(ctx)
	if failed.Occurred() || err != nil || len(list) != 2 {
		t.Fatalf("Resources() after list_changed = %+v, %+v, %v; want 2 resources", list, failed, err)
	}
}

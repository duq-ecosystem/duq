package integration

import (
	"context"
	"errors"
	"strings"
	"testing"

	nesthost "github.com/duq-ecosystem/duq/internal/nest/host"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/pkg/node/local"
)

type browserRunner interface {
	BrowserTabs(ctx context.Context, req ui.TabsRequest) ([]ui.Tab, error)
	BrowserSnapshot(ctx context.Context, req ui.BrowserSnapshotRequest) (ui.Snapshot, error)
	BrowserAct(ctx context.Context, req ui.ActRequest) (ui.ActResult, error)
	Close() error
}

func exerciseLiveHeadlessChrome(t *testing.T, b browserRunner) {
	t.Helper()
	defer func() {
		if err := b.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	const pageURL = `data:text/html,<!doctype html><title>LiveTest</title>` +
		`<button id="btn" onclick="document.getElementById('out').value='clicked'">Run</button>` +
		`<input id="out" aria-label="Query" value="">`
	tabs, err := b.BrowserTabs(t.Context(), ui.TabsRequest{
		Op:  ui.TabsOpen,
		URL: pageURL,
	})
	if errors.Is(err, ui.ErrUnavailable) {
		return
	}
	if err != nil {
		t.Fatalf("BrowserTabs(open) error = %v", err)
	}
	var tabID string
	for _, tab := range tabs {
		if tab.Active {
			tabID = tab.ID
			break
		}
	}
	if tabID == "" {
		t.Fatalf("no active tab returned: %+v", tabs)
	}

	snap, err := b.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{
		TabID:   tabID,
		Vision:  true,
		Marks:   true,
		MaxEdge: 1280,
	})
	if err != nil {
		t.Fatalf("BrowserSnapshot error = %v", err)
	}
	if snap.ID == "" || len(snap.JPEG) == 0 {
		t.Fatalf("BrowserSnapshot = (id=%q jpeg=%d)", snap.ID, len(snap.JPEG))
	}

	var btnRef, inputRef string
	for _, el := range snap.Elements {
		if !strings.HasPrefix(el.Ref, "@e") {
			t.Fatalf("expected @eN ref, got %q", el.Ref)
		}
		switch el.Role {
		case "button":
			btnRef = el.Ref
		case "textbox":
			inputRef = el.Ref
		}
	}
	if btnRef == "" || inputRef == "" {
		t.Fatalf("missing button/textbox refs in %+v", snap.Elements)
	}

	res, err := b.BrowserAct(t.Context(), ui.ActRequest{
		TabID:      tabID,
		SnapshotID: snap.ID,
		Steps: []ui.Action{
			{Kind: ui.ActionClick, Ref: btnRef},
			{Kind: ui.ActionFill, Ref: inputRef, Text: "verified"},
			{Kind: ui.ActionEvalJS, Text: `document.getElementById('out').value`},
		},
		Vision: true,
		Marks:  true,
	})
	if err != nil {
		t.Fatalf("BrowserAct error = %v", err)
	}
	if res.Completed != 3 || res.EvalOutput != "verified" || res.Snapshot.ID == "" || len(res.Snapshot.JPEG) == 0 {
		t.Fatalf("BrowserAct = %+v", res)
	}

	if _, err := b.BrowserTabs(t.Context(), ui.TabsRequest{
		Op:    ui.TabsClose,
		TabID: tabID,
	}); err != nil {
		t.Fatalf("BrowserTabs(close) error = %v", err)
	}
}

func TestLiveHeadlessChrome(t *testing.T) {
	t.Parallel()

	t.Run("nest_host", func(t *testing.T) {
		t.Parallel()
		exerciseLiveHeadlessChrome(t, nesthost.NewBrowser(nesthost.Installation(t.TempDir())))
	})

	t.Run("node_local", func(t *testing.T) {
		t.Parallel()
		trueVal := true
		exerciseLiveHeadlessChrome(t, local.NewBrowser(local.BrowserConfig{
			Mode:       "managed",
			ProfileDir: t.TempDir(),
			Headless:   &trueVal,
		}))
	})
}

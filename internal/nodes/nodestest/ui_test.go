package nodestest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

func TestMemoryUI(t *testing.T) {
	t.Parallel()

	alpha := nodestest.Name(t, "alpha")

	t.Run("disconnected", func(t *testing.T) {
		t.Parallel()
		m := nodestest.New()
		if _, err := m.BrowserTabs(t.Context(), alpha, ui.TabsRequest{RequestID: "r1"}); !errors.Is(err, nodes.ErrNotConnected) {
			t.Fatalf("BrowserTabs() = %v, want ErrNotConnected", err)
		}
		if _, err := m.ScreenWindows(t.Context(), alpha, ui.WindowsRequest{RequestID: "r2"}); !errors.Is(err, nodes.ErrNotConnected) {
			t.Fatalf("ScreenWindows() = %v, want ErrNotConnected", err)
		}
	})

	t.Run("configured_values_and_recording", func(t *testing.T) {
		t.Parallel()
		m := nodestest.New()
		m.Connect(alpha, nodestest.Peer{
			Tabs:             []ui.Tab{{ID: "t1", URL: "https://example.com", Active: true}},
			BrowserSnapshot:  ui.Snapshot{ID: "bs1", Title: "Page"},
			BrowserActResult: ui.ActResult{Completed: 2, EvalOutput: "ok"},
			Windows:          []ui.Window{{ID: "w1", Title: "Term", Focused: true}},
			ScreenSnapshot:   ui.Snapshot{ID: "ss1", Title: "Term"},
			ScreenActResult:  ui.ActResult{Completed: 1},
		})

		tabs, err := m.BrowserTabs(t.Context(), alpha, ui.TabsRequest{RequestID: "bt1", Op: ui.TabsList})
		if err != nil || len(tabs) != 1 || tabs[0].ID != "t1" {
			t.Fatalf("BrowserTabs() = (%+v, %v), want [t1]", tabs, err)
		}
		bs, err := m.BrowserSnapshot(t.Context(), alpha, ui.BrowserSnapshotRequest{RequestID: "bs1", TabID: "t1"})
		if err != nil || bs.ID != "bs1" {
			t.Fatalf("BrowserSnapshot() = (%+v, %v), want bs1", bs, err)
		}
		ba, err := m.BrowserAct(t.Context(), alpha, ui.ActRequest{RequestID: "ba1", TabID: "t1"})
		if err != nil || ba.Completed != 2 || ba.EvalOutput != "ok" {
			t.Fatalf("BrowserAct() = (%+v, %v), want completed=2", ba, err)
		}
		wins, err := m.ScreenWindows(t.Context(), alpha, ui.WindowsRequest{RequestID: "sw1"})
		if err != nil || len(wins) != 1 || wins[0].ID != "w1" {
			t.Fatalf("ScreenWindows() = (%+v, %v), want [w1]", wins, err)
		}
		ss, err := m.ScreenSnapshot(t.Context(), alpha, ui.ScreenSnapshotRequest{RequestID: "ss1", WindowID: "w1"})
		if err != nil || ss.ID != "ss1" {
			t.Fatalf("ScreenSnapshot() = (%+v, %v), want ss1", ss, err)
		}
		sa, err := m.ScreenAct(t.Context(), alpha, ui.ActRequest{RequestID: "sa1", WindowID: "w1"})
		if err != nil || sa.Completed != 1 {
			t.Fatalf("ScreenAct() = (%+v, %v), want completed=1", sa, err)
		}

		if got := m.BrowserTabsCalls(alpha); len(got) != 1 || got[0].RequestID != "bt1" {
			t.Errorf("BrowserTabsCalls() = %+v", got)
		}
		if got := m.BrowserSnapshotCalls(alpha); len(got) != 1 || got[0].RequestID != "bs1" {
			t.Errorf("BrowserSnapshotCalls() = %+v", got)
		}
		if got := m.BrowserActCalls(alpha); len(got) != 1 || got[0].RequestID != "ba1" {
			t.Errorf("BrowserActCalls() = %+v", got)
		}
		if got := m.ScreenWindowsCalls(alpha); len(got) != 1 || got[0].RequestID != "sw1" {
			t.Errorf("ScreenWindowsCalls() = %+v", got)
		}
		if got := m.ScreenSnapshotCalls(alpha); len(got) != 1 || got[0].RequestID != "ss1" {
			t.Errorf("ScreenSnapshotCalls() = %+v", got)
		}
		if got := m.ScreenActCalls(alpha); len(got) != 1 || got[0].RequestID != "sa1" {
			t.Errorf("ScreenActCalls() = %+v", got)
		}
	})

	t.Run("unavailable_and_funcs_and_canceled", func(t *testing.T) {
		t.Parallel()
		m := nodestest.New()
		m.Connect(alpha, nodestest.Peer{
			BrowserUnavailable: true,
			ScreenUnavailable:  true,
		})
		for _, err := range []error{
			func() error { _, e := m.BrowserTabs(t.Context(), alpha, ui.TabsRequest{}); return e }(),
			func() error { _, e := m.BrowserSnapshot(t.Context(), alpha, ui.BrowserSnapshotRequest{}); return e }(),
			func() error { _, e := m.BrowserAct(t.Context(), alpha, ui.ActRequest{}); return e }(),
			func() error { _, e := m.ScreenWindows(t.Context(), alpha, ui.WindowsRequest{}); return e }(),
			func() error { _, e := m.ScreenSnapshot(t.Context(), alpha, ui.ScreenSnapshotRequest{}); return e }(),
			func() error { _, e := m.ScreenAct(t.Context(), alpha, ui.ActRequest{}); return e }(),
		} {
			var re *nodes.RemoteError
			if !errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &re) {
				t.Errorf("unavailable err = %v, want ui.ErrUnavailable + *nodes.RemoteError", err)
			}
		}

		m.Connect(alpha, nodestest.Peer{
			BrowserTabsFunc: func(_ context.Context, r ui.TabsRequest) ([]ui.Tab, error) {
				return []ui.Tab{{ID: r.TabID}}, nil
			},
			BrowserSnapshotFunc: func(_ context.Context, r ui.BrowserSnapshotRequest) (ui.Snapshot, error) {
				return ui.Snapshot{ID: r.TabID}, nil
			},
			BrowserActFunc: func(_ context.Context, r ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{EvalOutput: r.SnapshotID}, nil
			},
			ScreenWindowsFunc: func(_ context.Context, r ui.WindowsRequest) ([]ui.Window, error) {
				return []ui.Window{{ID: r.FocusWindowID}}, nil
			},
			ScreenSnapshotFunc: func(_ context.Context, r ui.ScreenSnapshotRequest) (ui.Snapshot, error) {
				return ui.Snapshot{ID: r.WindowID}, nil
			},
			ScreenActFunc: func(_ context.Context, r ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{InterruptReason: r.WindowID}, nil
			},
		})
		if tabs, err := m.BrowserTabs(t.Context(), alpha, ui.TabsRequest{TabID: "fn-tab"}); err != nil || tabs[0].ID != "fn-tab" {
			t.Errorf("BrowserTabsFunc = (%+v, %v)", tabs, err)
		}
		if snap, err := m.BrowserSnapshot(t.Context(), alpha, ui.BrowserSnapshotRequest{TabID: "fn-bs"}); err != nil || snap.ID != "fn-bs" {
			t.Errorf("BrowserSnapshotFunc = (%+v, %v)", snap, err)
		}
		if res, err := m.BrowserAct(t.Context(), alpha, ui.ActRequest{SnapshotID: "fn-ba"}); err != nil || res.EvalOutput != "fn-ba" {
			t.Errorf("BrowserActFunc = (%+v, %v)", res, err)
		}
		if wins, err := m.ScreenWindows(t.Context(), alpha, ui.WindowsRequest{FocusWindowID: "fn-w"}); err != nil || wins[0].ID != "fn-w" {
			t.Errorf("ScreenWindowsFunc = (%+v, %v)", wins, err)
		}
		if snap, err := m.ScreenSnapshot(t.Context(), alpha, ui.ScreenSnapshotRequest{WindowID: "fn-ss"}); err != nil || snap.ID != "fn-ss" {
			t.Errorf("ScreenSnapshotFunc = (%+v, %v)", snap, err)
		}
		if res, err := m.ScreenAct(t.Context(), alpha, ui.ActRequest{WindowID: "fn-sa"}); err != nil || res.InterruptReason != "fn-sa" {
			t.Errorf("ScreenActFunc = (%+v, %v)", res, err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := m.BrowserTabs(ctx, alpha, ui.TabsRequest{}); !errors.Is(err, context.Canceled) {
			t.Errorf("canceled err = %v, want context.Canceled", err)
		}
	})

	t.Run("partial_act_result_error_preservation", func(t *testing.T) {
		t.Parallel()
		m := nodestest.New()
		m.Connect(alpha, nodestest.Peer{
			BrowserActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{Completed: 2, Snapshot: ui.Snapshot{ID: "after-2"}}, errors.New("click failed at step 3")
			},
			ScreenActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{}, errors.New("no partial state")
			},
		})
		res, err := m.BrowserAct(t.Context(), alpha, ui.ActRequest{})
		if err != nil {
			t.Fatalf("BrowserAct partial err = %v, want nil with ActResult.Error", err)
		}
		if res.Completed != 2 || res.Snapshot.ID != "after-2" || res.Error != "click failed at step 3" {
			t.Errorf("BrowserAct partial = %+v", res)
		}
		if _, err := m.ScreenAct(t.Context(), alpha, ui.ActRequest{}); err == nil {
			t.Fatal("ScreenAct empty partial = nil, want error")
		}

		m.Connect(alpha, nodestest.Peer{
			BrowserActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{Completed: 1}, ui.ErrUnavailable
			},
			ScreenActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{Completed: 1}, context.DeadlineExceeded
			},
		})
		if _, err := m.BrowserAct(t.Context(), alpha, ui.ActRequest{}); !errors.Is(err, ui.ErrUnavailable) {
			t.Errorf("BrowserAct ErrUnavailable = %v, want ui.ErrUnavailable", err)
		}
		if _, err := m.ScreenAct(t.Context(), alpha, ui.ActRequest{}); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("ScreenAct DeadlineExceeded = %v, want context.DeadlineExceeded", err)
		}
	})
}

package nesttest

import (
	"context"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/ui"
)

func TestMemoryUI(t *testing.T) {
	t.Parallel()

	t.Run("disconnected", func(t *testing.T) {
		t.Parallel()
		m := New()
		if _, err := m.BrowserTabs(t.Context(), ui.TabsRequest{}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("BrowserTabs() = %v, want ErrNotConnected", err)
		}
		if _, err := m.ScreenWindows(t.Context(), ui.WindowsRequest{}); !errors.Is(err, nest.ErrNotConnected) {
			t.Fatalf("ScreenWindows() = %v, want ErrNotConnected", err)
		}
	})

	t.Run("configured_values_and_recording", func(t *testing.T) {
		t.Parallel()
		m := New()
		m.Connect(Peer{
			Tabs:             []ui.Tab{{ID: "t1", Active: true}},
			BrowserSnapshot:  ui.Snapshot{ID: "bs1"},
			BrowserActResult: ui.ActResult{Completed: 3},
			Windows:          []ui.Window{{ID: "w1", Focused: true}},
			ScreenSnapshot:   ui.Snapshot{ID: "ss1"},
			ScreenActResult:  ui.ActResult{Completed: 2},
		})

		if tabs, err := m.BrowserTabs(t.Context(), ui.TabsRequest{RequestID: "bt1"}); err != nil || len(tabs) != 1 || tabs[0].ID != "t1" {
			t.Fatalf("BrowserTabs() = (%+v, %v)", tabs, err)
		}
		if snap, err := m.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{RequestID: "bs1"}); err != nil || snap.ID != "bs1" {
			t.Fatalf("BrowserSnapshot() = (%+v, %v)", snap, err)
		}
		if res, err := m.BrowserAct(t.Context(), ui.ActRequest{RequestID: "ba1"}); err != nil || res.Completed != 3 {
			t.Fatalf("BrowserAct() = (%+v, %v)", res, err)
		}
		if wins, err := m.ScreenWindows(t.Context(), ui.WindowsRequest{RequestID: "sw1"}); err != nil || len(wins) != 1 || wins[0].ID != "w1" {
			t.Fatalf("ScreenWindows() = (%+v, %v)", wins, err)
		}
		if snap, err := m.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{RequestID: "ss1"}); err != nil || snap.ID != "ss1" {
			t.Fatalf("ScreenSnapshot() = (%+v, %v)", snap, err)
		}
		if res, err := m.ScreenAct(t.Context(), ui.ActRequest{RequestID: "sa1"}); err != nil || res.Completed != 2 {
			t.Fatalf("ScreenAct() = (%+v, %v)", res, err)
		}

		if got := m.BrowserTabsCalls(); len(got) != 1 || got[0].RequestID != "bt1" {
			t.Errorf("BrowserTabsCalls() = %+v", got)
		}
		if got := m.BrowserSnapshotCalls(); len(got) != 1 || got[0].RequestID != "bs1" {
			t.Errorf("BrowserSnapshotCalls() = %+v", got)
		}
		if got := m.BrowserActCalls(); len(got) != 1 || got[0].RequestID != "ba1" {
			t.Errorf("BrowserActCalls() = %+v", got)
		}
		if got := m.ScreenWindowsCalls(); len(got) != 1 || got[0].RequestID != "sw1" {
			t.Errorf("ScreenWindowsCalls() = %+v", got)
		}
		if got := m.ScreenSnapshotCalls(); len(got) != 1 || got[0].RequestID != "ss1" {
			t.Errorf("ScreenSnapshotCalls() = %+v", got)
		}
		if got := m.ScreenActCalls(); len(got) != 1 || got[0].RequestID != "sa1" {
			t.Errorf("ScreenActCalls() = %+v", got)
		}
	})

	t.Run("unavailable_and_remote_error_and_funcs", func(t *testing.T) {
		t.Parallel()
		m := New()
		m.Connect(Peer{BrowserUnavailable: true, ScreenUnavailable: true})
		for _, err := range []error{
			func() error { _, e := m.BrowserTabs(t.Context(), ui.TabsRequest{}); return e }(),
			func() error { _, e := m.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{}); return e }(),
			func() error { _, e := m.BrowserAct(t.Context(), ui.ActRequest{}); return e }(),
			func() error { _, e := m.ScreenWindows(t.Context(), ui.WindowsRequest{}); return e }(),
			func() error { _, e := m.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{}); return e }(),
			func() error { _, e := m.ScreenAct(t.Context(), ui.ActRequest{}); return e }(),
		} {
			var re *nest.RemoteError
			if !errors.Is(err, ui.ErrUnavailable) || !errors.As(err, &re) {
				t.Errorf("unavailable err = %v, want ui.ErrUnavailable + *nest.RemoteError", err)
			}
		}

		m.Connect(Peer{Cause: "boom"})
		var re *nest.RemoteError
		if _, err := m.BrowserTabs(t.Context(), ui.TabsRequest{}); !errors.As(err, &re) || re.Cause != "boom" {
			t.Errorf("Cause err = %v, want RemoteError(boom)", err)
		}

		m.Connect(Peer{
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
		if tabs, err := m.BrowserTabs(t.Context(), ui.TabsRequest{TabID: "fn-tab"}); err != nil || tabs[0].ID != "fn-tab" {
			t.Errorf("BrowserTabsFunc = (%+v, %v)", tabs, err)
		}
		if snap, err := m.BrowserSnapshot(t.Context(), ui.BrowserSnapshotRequest{TabID: "fn-bs"}); err != nil || snap.ID != "fn-bs" {
			t.Errorf("BrowserSnapshotFunc = (%+v, %v)", snap, err)
		}
		if res, err := m.BrowserAct(t.Context(), ui.ActRequest{SnapshotID: "fn-ba"}); err != nil || res.EvalOutput != "fn-ba" {
			t.Errorf("BrowserActFunc = (%+v, %v)", res, err)
		}
		if wins, err := m.ScreenWindows(t.Context(), ui.WindowsRequest{FocusWindowID: "fn-w"}); err != nil || wins[0].ID != "fn-w" {
			t.Errorf("ScreenWindowsFunc = (%+v, %v)", wins, err)
		}
		if snap, err := m.ScreenSnapshot(t.Context(), ui.ScreenSnapshotRequest{WindowID: "fn-ss"}); err != nil || snap.ID != "fn-ss" {
			t.Errorf("ScreenSnapshotFunc = (%+v, %v)", snap, err)
		}
		if res, err := m.ScreenAct(t.Context(), ui.ActRequest{WindowID: "fn-sa"}); err != nil || res.InterruptReason != "fn-sa" {
			t.Errorf("ScreenActFunc = (%+v, %v)", res, err)
		}

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := m.BrowserTabs(ctx, ui.TabsRequest{}); !errors.Is(err, context.Canceled) {
			t.Errorf("canceled err = %v, want context.Canceled", err)
		}
	})

	t.Run("partial_act_result_error_preservation", func(t *testing.T) {
		t.Parallel()
		m := New()
		m.Connect(Peer{
			BrowserActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{Completed: 1, Snapshot: ui.Snapshot{ID: "after-1"}}, errors.New("step 2 failed")
			},
			ScreenActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{}, errors.New("no partial state")
			},
		})
		res, err := m.BrowserAct(t.Context(), ui.ActRequest{})
		if err != nil {
			t.Fatalf("BrowserAct partial err = %v, want nil with ActResult.Error", err)
		}
		if res.Completed != 1 || res.Snapshot.ID != "after-1" || res.Error != "step 2 failed" {
			t.Errorf("BrowserAct partial = %+v", res)
		}
		if _, err := m.ScreenAct(t.Context(), ui.ActRequest{}); err == nil {
			t.Fatal("ScreenAct empty partial = nil, want error")
		}

		m.Connect(Peer{
			BrowserActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{Completed: 1}, ui.ErrUnavailable
			},
			ScreenActFunc: func(_ context.Context, _ ui.ActRequest) (ui.ActResult, error) {
				return ui.ActResult{Completed: 1}, context.Canceled
			},
		})
		if _, err := m.BrowserAct(t.Context(), ui.ActRequest{}); !errors.Is(err, ui.ErrUnavailable) {
			t.Errorf("BrowserAct ErrUnavailable = %v, want ui.ErrUnavailable", err)
		}
		if _, err := m.ScreenAct(t.Context(), ui.ActRequest{}); !errors.Is(err, context.Canceled) {
			t.Errorf("ScreenAct Canceled = %v, want context.Canceled", err)
		}
	})
}

package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestElementString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		el   Element
		want string
	}{
		{
			name: "full_element_without_at",
			el: Element{
				Ref:    "e1",
				Role:   "button",
				Name:   "Sign in",
				Value:  "go",
				States: []string{"focused", "enabled"},
				Bounds: Rect{X: 10, Y: 20, W: 100, H: 40},
			},
			want: `@e1 [button] "Sign in" value="go" {focused,enabled} (10,20 100x40)`,
		},
		{
			name: "already_prefixed_ref",
			el:   Element{Ref: "@e2", Role: "textbox", Name: "Email"},
			want: `@e2 [textbox] "Email"`,
		},
		{
			name: "empty_ref_and_role",
			el:   Element{},
			want: `@? [element]`,
		},
		{
			name: "zero_bounds_omitted_nonzero_size_kept",
			el:   Element{Ref: "e3", Role: "link", Bounds: Rect{W: 50, H: 12}},
			want: `@e3 [link] (0,0 50x12)`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.el.String(); got != tc.want {
				t.Errorf("Element.String() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSnapshotText(t *testing.T) {
	t.Parallel()

	t.Run("empty_snapshot", func(t *testing.T) {
		t.Parallel()
		if got := (Snapshot{}).Text(); got != "" {
			t.Errorf("Snapshot{}.Text() = %q, want empty", got)
		}
	})

	t.Run("full_snapshot", func(t *testing.T) {
		t.Parallel()
		snap := Snapshot{
			ID:     "snap-1",
			Title:  "Example",
			URL:    "https://example.com",
			Width:  1280,
			Height: 720,
			Elements: []Element{
				{Ref: "e1", Role: "button", Name: "Sign in", Bounds: Rect{X: 10, Y: 20, W: 80, H: 32}},
				{Ref: "@e2", Role: "textbox", Value: "alice", States: []string{"focused"}},
			},
		}
		want := strings.Join([]string{
			"snapshot_id: snap-1",
			"title: Example",
			"url: https://example.com",
			"viewport: 1280x720",
			`@e1 [button] "Sign in" (10,20 80x32)`,
			`@e2 [textbox] value="alice" {focused}`,
		}, "\n")
		if got := snap.Text(); got != want {
			t.Errorf("Snapshot.Text() =\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("partial_viewport_omitted", func(t *testing.T) {
		t.Parallel()
		snap := Snapshot{ID: "snap-2", Width: 1280, Height: 0}
		if got := snap.Text(); got != "snapshot_id: snap-2" {
			t.Errorf("Snapshot.Text() = %q, want %q", got, "snapshot_id: snap-2")
		}
	})
}

func TestParseTabsOp(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw    string
		want   TabsOp
		wantOK bool
	}{
		{raw: "", want: TabsList, wantOK: true},
		{raw: "list", want: TabsList, wantOK: true},
		{raw: "open", want: TabsOpen, wantOK: true},
		{raw: "activate", want: TabsActivate, wantOK: true},
		{raw: "close", want: TabsClose, wantOK: true},
		{raw: "reload", want: "", wantOK: false},
	}

	for _, tc := range cases {
		t.Run("raw_"+tc.raw, func(t *testing.T) {
			t.Parallel()
			got, ok := ParseTabsOp(tc.raw)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("ParseTabsOp(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestActionKindValid(t *testing.T) {
	t.Parallel()

	valid := []ActionKind{
		ActionClick,
		ActionDoubleClick,
		ActionRightClick,
		ActionHover,
		ActionFill,
		ActionType,
		ActionPress,
		ActionSelect,
		ActionScroll,
		ActionDrag,
		ActionNavigate,
		ActionEvalJS,
		ActionWait,
		ActionWaitSettle,
	}
	for _, kind := range valid {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			if !kind.Valid() {
				t.Errorf("ActionKind(%q).Valid() = false, want true", kind)
			}
		})
	}

	invalid := []ActionKind{"", "unknown", "CLICK"}
	for _, kind := range invalid {
		t.Run("invalid_"+string(kind), func(t *testing.T) {
			t.Parallel()
			if kind.Valid() {
				t.Errorf("ActionKind(%q).Valid() = true, want false", kind)
			}
			if kind.ValidScreen() {
				t.Errorf("ActionKind(%q).ValidScreen() = true, want false", kind)
			}
		})
	}

	screenValid := []ActionKind{
		ActionClick,
		ActionDoubleClick,
		ActionRightClick,
		ActionHover,
		ActionFill,
		ActionType,
		ActionPress,
		ActionSelect,
		ActionScroll,
		ActionDrag,
		ActionWait,
		ActionWaitSettle,
	}
	for _, kind := range screenValid {
		if !kind.ValidScreen() {
			t.Errorf("ActionKind(%q).ValidScreen() = false, want true", kind)
		}
	}
	for _, browserOnly := range []ActionKind{ActionNavigate, ActionEvalJS} {
		if browserOnly.ValidScreen() {
			t.Errorf("browser-only ActionKind(%q).ValidScreen() = true, want false", browserOnly)
		}
	}
}

func TestErrUnavailable(t *testing.T) {
	t.Parallel()

	if ErrUnavailable == nil || !errors.Is(ErrUnavailable, ErrUnavailable) {
		t.Fatalf("ErrUnavailable = %v, want non-nil sentinel error", ErrUnavailable)
	}
	if ErrUnavailable.Error() == "" {
		t.Fatal("ErrUnavailable.Error() is empty")
	}
}

func TestActResultHasPartial(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		res  ActResult
		want bool
	}{
		{name: "empty", res: ActResult{}, want: false},
		{name: "only_error_and_reason", res: ActResult{Error: "step 2 failed", InterruptReason: "dialog"}, want: false},
		{name: "completed_nonzero", res: ActResult{Completed: 1, Error: "boom"}, want: true},
		{name: "interrupted", res: ActResult{Interrupted: true}, want: true},
		{name: "eval_output", res: ActResult{EvalOutput: "42"}, want: true},
		{name: "snapshot_id", res: ActResult{Snapshot: Snapshot{ID: "s1"}}, want: true},
		{name: "snapshot_elements", res: ActResult{Snapshot: Snapshot{Elements: []Element{{Ref: "e1"}}}}, want: true},
		{name: "snapshot_jpeg", res: ActResult{Snapshot: Snapshot{JPEG: []byte{0xff, 0xd8}}}, want: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.res.HasPartial(); got != tc.want {
				t.Errorf("ActResult.HasPartial() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestActResultAbsorbPartialError(t *testing.T) {
	t.Parallel()

	partial := ActResult{Completed: 1, Snapshot: Snapshot{ID: "s1"}}
	got, ok := partial.AbsorbPartialError(errors.New("stale ref @e2"))
	if !ok || got.Error != "stale ref @e2" || got.Completed != 1 {
		t.Fatalf("AbsorbPartialError(partial) = (%+v, %v), want absorbed error", got, ok)
	}
	for _, nonAbsorbed := range []struct {
		name string
		res  ActResult
		err  error
	}{
		{name: "nil_err", res: partial, err: nil},
		{name: "no_partial", res: ActResult{}, err: errors.New("boom")},
		{name: "unavailable", res: partial, err: fmt.Errorf("wrap: %w", ErrUnavailable)},
		{name: "canceled", res: partial, err: context.Canceled},
		{name: "deadline", res: partial, err: context.DeadlineExceeded},
	} {
		t.Run(nonAbsorbed.name, func(t *testing.T) {
			t.Parallel()
			if res, absorbed := nonAbsorbed.res.AbsorbPartialError(nonAbsorbed.err); absorbed || res.Error != "" {
				t.Errorf("AbsorbPartialError(%s) = (%+v, %v), want (_, false)", nonAbsorbed.name, res, absorbed)
			}
		})
	}
}

func TestWindowsRequestCloseWindows(t *testing.T) {
	t.Parallel()

	req := WindowsRequest{CloseWindowIDs: []string{" 0x1 ", "", "   ", "0x2"}}
	req.CloseWindows(t.Context(), nil)

	var closed []string
	req.CloseWindows(t.Context(), func(_ context.Context, id string) error {
		closed = append(closed, id)
		return errors.New("ignored")
	})
	if len(closed) != 2 || closed[0] != "0x1" || closed[1] != "0x2" {
		t.Fatalf("CloseWindows closed = %v, want [0x1 0x2]", closed)
	}
}

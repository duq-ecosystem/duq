package wire_test

import (
	"math"
	"reflect"
	"testing"

	uiv1 "github.com/duq-ecosystem/duq/internal/gen/duq/ui/v1"
	"github.com/duq-ecosystem/duq/internal/ui"
	"github.com/duq-ecosystem/duq/internal/ui/wire"
)

func TestToInt32Clamping(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   int
		want int32
	}{
		{name: "zero", in: 0, want: 0},
		{name: "within_range", in: -42, want: -42},
		{name: "max_int32", in: math.MaxInt32, want: math.MaxInt32},
		{name: "min_int32", in: math.MinInt32, want: math.MinInt32},
		{name: "above_max_int32", in: math.MaxInt32 + 100, want: math.MaxInt32},
		{name: "below_min_int32", in: math.MinInt32 - 100, want: math.MinInt32},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := wire.ToInt32(tc.in); got != tc.want {
				t.Errorf("ToInt32(%d) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}
}

func TestNilProtoPointers(t *testing.T) {
	t.Parallel()

	if got := wire.FromProtoRect(nil); got != (ui.Rect{}) {
		t.Errorf("FromProtoRect(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoOptRect(nil); got != nil {
		t.Errorf("FromProtoOptRect(nil) = %+v, want nil", got)
	}
	if got := wire.ToProtoRect(ui.Rect{}); got != nil {
		t.Errorf("ToProtoRect(zero) = %+v, want nil", got)
	}
	if got := wire.ToProtoOptRect(nil); got != nil {
		t.Errorf("ToProtoOptRect(nil) = %+v, want nil", got)
	}
	if got := wire.ToProtoOptRect(&ui.Rect{}); got == nil || got.GetX() != 0 || got.GetW() != 0 {
		t.Errorf("ToProtoOptRect(&zero) = %+v, want non-nil zero Rect", got)
	}
	if got := wire.FromProtoBrowserTabsRequest(nil); got != (ui.TabsRequest{}) {
		t.Errorf("FromProtoBrowserTabsRequest(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoBrowserSnapshotRequest(nil); got != (ui.BrowserSnapshotRequest{}) {
		t.Errorf("FromProtoBrowserSnapshotRequest(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoBrowserActRequest(nil); !reflect.DeepEqual(got, ui.ActRequest{}) {
		t.Errorf("FromProtoBrowserActRequest(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoScreenWindowsRequest(nil); !reflect.DeepEqual(got, ui.WindowsRequest{}) {
		t.Errorf("FromProtoScreenWindowsRequest(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoScreenSnapshotRequest(nil); !reflect.DeepEqual(got, ui.ScreenSnapshotRequest{}) {
		t.Errorf("FromProtoScreenSnapshotRequest(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoScreenActRequest(nil); !reflect.DeepEqual(got, ui.ActRequest{}) {
		t.Errorf("FromProtoScreenActRequest(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoSnapshot(nil); !reflect.DeepEqual(got, ui.Snapshot{}) {
		t.Errorf("FromProtoSnapshot(nil) = %+v, want zero", got)
	}
	if got := wire.FromProtoActResult(nil); !reflect.DeepEqual(got, ui.ActResult{}) {
		t.Errorf("FromProtoActResult(nil) = %+v, want zero", got)
	}
}

func TestTabsOpRoundTrip(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		op    ui.TabsOp
		proto uiv1.TabsOp
		back  ui.TabsOp
	}{
		{name: "list", op: ui.TabsList, proto: uiv1.TabsOp_TABS_OP_LIST, back: ui.TabsList},
		{name: "open", op: ui.TabsOpen, proto: uiv1.TabsOp_TABS_OP_OPEN, back: ui.TabsOpen},
		{name: "activate", op: ui.TabsActivate, proto: uiv1.TabsOp_TABS_OP_ACTIVATE, back: ui.TabsActivate},
		{name: "close", op: ui.TabsClose, proto: uiv1.TabsOp_TABS_OP_CLOSE, back: ui.TabsClose},
		{name: "empty", op: "", proto: uiv1.TabsOp_TABS_OP_UNSPECIFIED, back: ""},
		{name: "unknown_domain", op: ui.TabsOp("weird"), proto: uiv1.TabsOp_TABS_OP_UNSPECIFIED, back: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pb := wire.ToProtoTabsOp(tc.op)
			if pb != tc.proto {
				t.Errorf("ToProtoTabsOp(%q) = %v, want %v", tc.op, pb, tc.proto)
			}
			if got := wire.FromProtoTabsOp(pb); got != tc.back {
				t.Errorf("FromProtoTabsOp(%v) = %q, want %q", pb, got, tc.back)
			}
		})
	}

	if got := wire.FromProtoTabsOp(uiv1.TabsOp(999)); got != "" {
		t.Errorf("FromProtoTabsOp(999) = %q, want empty", got)
	}
}

func TestBrowserRequestsAndTabsRoundTrip(t *testing.T) {
	t.Parallel()

	tabsReq := ui.TabsRequest{
		RequestID:  "req-1",
		Op:         ui.TabsOpen,
		TabID:      "t1",
		URL:        "https://example.com",
		EndSession: true,
	}
	if got := wire.FromProtoBrowserTabsRequest(wire.ToProtoBrowserTabsRequest(tabsReq)); got != tabsReq {
		t.Errorf("BrowserTabsRequest round-trip = %+v, want %+v", got, tabsReq)
	}

	tabs := []ui.Tab{
		{ID: "t1", URL: "https://example.com", Title: "Example", Active: true},
		{ID: "t2", URL: "https://duq.dev", Title: "Duq"},
	}
	if got := wire.FromProtoTabs(wire.ToProtoTabs(tabs)); !reflect.DeepEqual(got, tabs) {
		t.Errorf("Tabs round-trip = %+v, want %+v", got, tabs)
	}
	if got := wire.FromProtoTabs(wire.ToProtoTabs(nil)); got != nil {
		t.Errorf("empty Tabs round-trip = %+v, want nil", got)
	}

	snapReq := ui.BrowserSnapshotRequest{
		RequestID: "req-2",
		TabID:     "t1",
		Vision:    true,
		Marks:     true,
		MaxEdge:   1280,
	}
	if got := wire.FromProtoBrowserSnapshotRequest(wire.ToProtoBrowserSnapshotRequest(snapReq)); got != snapReq {
		t.Errorf("BrowserSnapshotRequest round-trip = %+v, want %+v", got, snapReq)
	}
}

func TestScreenRequestsAndWindowsRoundTrip(t *testing.T) {
	t.Parallel()

	winReq := ui.WindowsRequest{RequestID: "req-3", FocusWindowID: "w1", CloseWindowIDs: []string{"w2", "w3"}, EndSession: true}
	if got := wire.FromProtoScreenWindowsRequest(wire.ToProtoScreenWindowsRequest(winReq)); !reflect.DeepEqual(got, winReq) {
		t.Errorf("ScreenWindowsRequest round-trip = %+v, want %+v", got, winReq)
	}

	windows := []ui.Window{
		{ID: "w1", Title: "Terminal", App: "kitty", Focused: true, Bounds: ui.Rect{X: 1, Y: 2, W: 800, H: 600}, Monitor: 1},
		{ID: "w2", Title: "ZeroBounds"},
	}
	if got := wire.FromProtoWindows(wire.ToProtoWindows(windows)); !reflect.DeepEqual(got, windows) {
		t.Errorf("Windows round-trip = %+v, want %+v", got, windows)
	}
	if got := wire.FromProtoWindows(wire.ToProtoWindows(nil)); got != nil {
		t.Errorf("empty Windows round-trip = %+v, want nil", got)
	}

	crop := ui.Rect{X: 0, Y: 0, W: 0, H: 0}
	snapReq := ui.ScreenSnapshotRequest{
		RequestID: "req-4",
		WindowID:  "w1",
		Vision:    true,
		Marks:     false,
		Crop:      &crop,
		MaxEdge:   1600,
	}
	gotSnapReq := wire.FromProtoScreenSnapshotRequest(wire.ToProtoScreenSnapshotRequest(snapReq))
	if !reflect.DeepEqual(gotSnapReq, snapReq) {
		t.Errorf("ScreenSnapshotRequest round-trip = %+v, want %+v", gotSnapReq, snapReq)
	}
	if gotSnapReq.Crop == nil {
		t.Fatal("ScreenSnapshotRequest round-trip lost non-nil zero Crop")
	}
}

func TestActionsAndActRequestsRoundTrip(t *testing.T) {
	t.Parallel()

	steps := []ui.Action{
		{
			Kind:      ui.ActionDrag,
			Ref:       "e1",
			X:         10,
			Y:         20,
			HasXY:     true,
			ToRef:     "e2",
			ToX:       300,
			ToY:       400,
			HasToXY:   true,
			Text:      "hello",
			Key:       "Enter",
			Modifiers: []string{"Control", "Shift"},
			DeltaX:    -5,
			DeltaY:    120,
			TimeoutMs: 2500,
		},
	}

	pbSteps := wire.ToProtoActions(steps)
	steps[0].Modifiers[0] = "Mutated"
	if pbSteps[0].GetModifiers()[0] != "Control" {
		t.Fatalf("ToProtoActions did not clone Modifiers: %v", pbSteps[0].GetModifiers())
	}

	gotSteps := wire.FromProtoActions(pbSteps)
	pbSteps[0].Modifiers[0] = "MutatedProto"
	if gotSteps[0].Modifiers[0] != "Control" {
		t.Fatalf("FromProtoActions did not clone Modifiers: %v", gotSteps[0].Modifiers)
	}

	browserAct := ui.ActRequest{
		RequestID:  "req-5",
		TabID:      "t1",
		SnapshotID: "snap-1",
		Steps:      gotSteps,
		Vision:     true,
		Marks:      true,
		MaxEdge:    1024,
	}
	if got := wire.FromProtoBrowserActRequest(wire.ToProtoBrowserActRequest(browserAct)); !reflect.DeepEqual(got, browserAct) {
		t.Errorf("BrowserActRequest round-trip = %+v, want %+v", got, browserAct)
	}

	screenAct := ui.ActRequest{
		RequestID:  "req-6",
		WindowID:   "w1",
		SnapshotID: "snap-2",
		Steps:      gotSteps,
		Vision:     false,
		Marks:      true,
		MaxEdge:    1920,
	}
	if got := wire.FromProtoScreenActRequest(wire.ToProtoScreenActRequest(screenAct)); !reflect.DeepEqual(got, screenAct) {
		t.Errorf("ScreenActRequest round-trip = %+v, want %+v", got, screenAct)
	}
}

func TestSnapshotAndActResultRoundTripAndCloning(t *testing.T) {
	t.Parallel()

	src := ui.ActResult{
		Completed:       2,
		Interrupted:     true,
		InterruptReason: "modal dialog",
		EvalOutput:      `{"ok":true}`,
		Error:           "step 3 element @e9 not found",
		Snapshot: ui.Snapshot{
			ID:     "snap-9",
			URL:    "https://example.com/login",
			Title:  "Login",
			JPEG:   []byte{0xff, 0xd8, 0xff},
			Width:  1280,
			Height: 720,
			Elements: []ui.Element{
				{
					Ref:    "e1",
					Role:   "button",
					Name:   "Sign in",
					Value:  "go",
					States: []string{"enabled", "focused"},
					Bounds: ui.Rect{X: 10, Y: 20, W: 80, H: 32},
				},
			},
		},
	}

	pb := wire.ToProtoActResult(src)
	src.Snapshot.JPEG[0] = 0x00
	src.Snapshot.Elements[0].States[0] = "disabled"
	if pb.GetSnapshot().GetJpeg()[0] != 0xff {
		t.Fatalf("ToProtoSnapshot did not clone JPEG")
	}
	if pb.GetSnapshot().GetElements()[0].GetStates()[0] != "enabled" {
		t.Fatalf("ToProtoSnapshot did not clone element States")
	}

	got := wire.FromProtoActResult(pb)
	pb.Snapshot.Jpeg[0] = 0x11
	pb.Snapshot.Elements[0].States[0] = "hidden"
	if got.Snapshot.JPEG[0] != 0xff {
		t.Fatalf("FromProtoSnapshot did not clone JPEG")
	}
	if got.Snapshot.Elements[0].States[0] != "enabled" {
		t.Fatalf("FromProtoSnapshot did not clone element States")
	}
	if got.Error != "step 3 element @e9 not found" {
		t.Errorf("ActResult.Error = %q, want %q", got.Error, "step 3 element @e9 not found")
	}
	if got.Completed != 2 || !got.Interrupted || got.InterruptReason != "modal dialog" || got.EvalOutput != `{"ok":true}` {
		t.Errorf("ActResult round-trip mismatch: %+v", got)
	}
}

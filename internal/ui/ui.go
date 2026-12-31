// Package ui defines the domain types for browser and desktop UI inspection and interaction.
package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrUnavailable reports that the browser or screen UI capability is unavailable on the target host.
var ErrUnavailable = errors.New("ui capability unavailable on target")

// Rect is an axis-aligned bounding box in CSS or screen pixels.
type Rect struct {
	X, Y, W, H int
}

// Element is one pruned interactive or semantic accessibility node (@e1..@eN).
type Element struct {
	Ref, Role, Name, Value string
	States                 []string
	Bounds                 Rect
}

// String formats e as a single human- and model-readable accessibility line.
func (e Element) String() string {
	var b strings.Builder
	switch {
	case e.Ref == "":
		b.WriteString("@?")
	case strings.HasPrefix(e.Ref, "@"):
		b.WriteString(e.Ref)
	default:
		b.WriteByte('@')
		b.WriteString(e.Ref)
	}
	role := e.Role
	if role == "" {
		role = "element"
	}
	fmt.Fprintf(&b, " [%s]", role)
	if e.Name != "" {
		fmt.Fprintf(&b, " %q", e.Name)
	}
	if e.Value != "" {
		fmt.Fprintf(&b, " value=%q", e.Value)
	}
	if len(e.States) > 0 {
		fmt.Fprintf(&b, " {%s}", strings.Join(e.States, ","))
	}
	if e.Bounds != (Rect{}) {
		fmt.Fprintf(&b, " (%d,%d %dx%d)", e.Bounds.X, e.Bounds.Y, e.Bounds.W, e.Bounds.H)
	}
	return b.String()
}

// Snapshot captures an accessibility/UI tree and optional Set-of-Marks or cropped JPEG frame.
type Snapshot struct {
	ID, URL, Title string
	Elements       []Element
	JPEG           []byte
	Width, Height  int
}

// Text formats the snapshot metadata and elements as compact plain text for model consumption.
func (s Snapshot) Text() string {
	lines := make([]string, 0, 4+len(s.Elements))
	if s.ID != "" {
		lines = append(lines, "snapshot_id: "+s.ID)
	}
	if s.Title != "" {
		lines = append(lines, "title: "+s.Title)
	}
	if s.URL != "" {
		lines = append(lines, "url: "+s.URL)
	}
	if s.Width > 0 && s.Height > 0 {
		lines = append(lines, fmt.Sprintf("viewport: %dx%d", s.Width, s.Height))
	}
	for _, el := range s.Elements {
		lines = append(lines, el.String())
	}
	return strings.Join(lines, "\n")
}

// Tab describes one open browser tab.
type Tab struct {
	ID, URL, Title string
	Active         bool
}

// TabsOp selects the browser tab operation.
type TabsOp string

// TabsList and the other TabsOp values select the browser tab operation.
const (
	TabsList     TabsOp = "list"
	TabsOpen     TabsOp = "open"
	TabsActivate TabsOp = "activate"
	TabsClose    TabsOp = "close"
)

// ParseTabsOp parses a tab operation string, mapping empty input to TabsList.
func ParseTabsOp(raw string) (TabsOp, bool) {
	switch TabsOp(raw) {
	case "", TabsList:
		return TabsList, true
	case TabsOpen:
		return TabsOpen, true
	case TabsActivate:
		return TabsActivate, true
	case TabsClose:
		return TabsClose, true
	default:
		return "", false
	}
}

// TabsRequest lists, opens, activates, or closes browser tabs, or ends the active browser UI session.
type TabsRequest struct {
	RequestID  string
	Op         TabsOp
	TabID      string
	URL        string
	EndSession bool
}

// BrowserSnapshotRequest captures the accessibility tree and optional JPEG frame of a browser tab.
type BrowserSnapshotRequest struct {
	RequestID string
	TabID     string
	Vision    bool
	Marks     bool
	MaxEdge   int
}

// Window describes one top-level desktop OS window.
type Window struct {
	ID, Title, App string
	Focused        bool
	Bounds         Rect
	Monitor        int
}

// WindowsRequest lists open desktop windows, optionally focusing FocusWindowID, closing CloseWindowIDs, or ending the screen UI session.
type WindowsRequest struct {
	RequestID      string
	FocusWindowID  string
	CloseWindowIDs []string
	EndSession     bool
}

// CloseWindows invokes closeFn best-effort for each non-empty window identifier in CloseWindowIDs.
func (r WindowsRequest) CloseWindows(ctx context.Context, closeFn func(context.Context, string) error) {
	if closeFn == nil {
		return
	}
	for _, raw := range r.CloseWindowIDs {
		if id := strings.TrimSpace(raw); id != "" {
			_ = closeFn(ctx, id) //nolint:errcheck // best-effort cleanup of task-opened temporary windows.
		}
	}
}

// ScreenSnapshotRequest captures the OS accessibility tree and optional JPEG frame of a window or screen region.
type ScreenSnapshotRequest struct {
	RequestID string
	WindowID  string
	Vision    bool
	Marks     bool
	Crop      *Rect
	MaxEdge   int
}

// ActionKind identifies one UI interaction primitive within a local action batch.
type ActionKind string

// ActionClick and the other ActionKind values identify supported UI interaction steps.
const (
	ActionClick       ActionKind = "click"
	ActionDoubleClick ActionKind = "double_click"
	ActionRightClick  ActionKind = "right_click"
	ActionHover       ActionKind = "hover"
	ActionFill        ActionKind = "fill"
	ActionType        ActionKind = "type"
	ActionPress       ActionKind = "press"
	ActionSelect      ActionKind = "select"
	ActionScroll      ActionKind = "scroll"
	ActionDrag        ActionKind = "drag"
	ActionNavigate    ActionKind = "navigate"
	ActionEvalJS      ActionKind = "eval_js"
	ActionWait        ActionKind = "wait"
	ActionWaitSettle  ActionKind = "wait_settle"
)

// Valid reports whether k is one of the defined ActionKind values.
func (k ActionKind) Valid() bool {
	switch k {
	case ActionClick, ActionDoubleClick, ActionRightClick, ActionHover,
		ActionFill, ActionType, ActionPress, ActionSelect,
		ActionScroll, ActionDrag, ActionNavigate, ActionEvalJS, ActionWait, ActionWaitSettle:
		return true
	default:
		return false
	}
}

// ValidScreen reports whether k is one of the 12 universal desktop GUI ActionKind values.
func (k ActionKind) ValidScreen() bool {
	switch k {
	case ActionClick, ActionDoubleClick, ActionRightClick, ActionHover,
		ActionFill, ActionType, ActionPress, ActionSelect,
		ActionScroll, ActionDrag, ActionWait, ActionWaitSettle:
		return true
	case ActionNavigate, ActionEvalJS:
		return false
	default:
		return false
	}
}

// Action is one UI interaction step executed locally within a batch.
type Action struct {
	Kind      ActionKind
	Ref       string
	X, Y      int
	HasXY     bool
	ToRef     string
	ToX, ToY  int
	HasToXY   bool
	Text      string
	Key       string
	Modifiers []string
	DeltaX    int
	DeltaY    int
	TimeoutMs int
}

// ActRequest runs an ordered batch of browser or desktop GUI actions locally and returns the post-action snapshot.
type ActRequest struct {
	RequestID  string
	TabID      string
	WindowID   string
	SnapshotID string
	Steps      []Action
	Vision     bool
	Marks      bool
	MaxEdge    int
}

// ActResult reports batch execution progress, interruption state, JS evaluation output, and the updated snapshot.
type ActResult struct {
	Completed       int
	Interrupted     bool
	InterruptReason string
	EvalOutput      string
	Snapshot        Snapshot
	Error           string
}

// HasPartial reports whether r carries partial execution state or a refreshed post-action snapshot.
func (r ActResult) HasPartial() bool {
	return r.Completed > 0 || r.Interrupted || r.EvalOutput != "" ||
		r.Snapshot.ID != "" || len(r.Snapshot.Elements) > 0 || len(r.Snapshot.JPEG) > 0
}

// AbsorbPartialError attaches err to r and reports true when err is a step-level failure
// (neither ErrUnavailable nor context termination) and r carries partial execution state.
func (r ActResult) AbsorbPartialError(err error) (ActResult, bool) {
	if err == nil || !r.HasPartial() ||
		errors.Is(err, ErrUnavailable) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		return r, false
	}
	r.Error = err.Error()
	return r, true
}

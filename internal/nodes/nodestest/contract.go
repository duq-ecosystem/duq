package nodestest

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/ui"
)

// Peer is what a node of the contract answers.
type Peer struct {
	// Version is answered to a request of the version.
	Version string
	// Cause, when it is not empty, is the error every request fails with.
	Cause string
	// Waits makes every request wait until the node is taken away.
	Waits bool

	Tabs                []ui.Tab
	BrowserSnapshot     ui.Snapshot
	BrowserActResult    ui.ActResult
	BrowserUnavailable  bool
	BrowserTabsFunc     func(context.Context, ui.TabsRequest) ([]ui.Tab, error)
	BrowserSnapshotFunc func(context.Context, ui.BrowserSnapshotRequest) (ui.Snapshot, error)
	BrowserActFunc      func(context.Context, ui.ActRequest) (ui.ActResult, error)
	Windows             []ui.Window
	ScreenSnapshot      ui.Snapshot
	ScreenActResult     ui.ActResult
	ScreenUnavailable   bool
	ScreenWindowsFunc   func(context.Context, ui.WindowsRequest) ([]ui.Window, error)
	ScreenSnapshotFunc  func(context.Context, ui.ScreenSnapshotRequest) (ui.Snapshot, error)
	ScreenActFunc       func(context.Context, ui.ActRequest) (ui.ActResult, error)
}

// Contract runs the contract of nodes.Nodes on what open returns: nodes with no node connected, and connect, which
// connects a node of a name and returns leave, which takes it away and returns once the nodes no longer hold it.
func Contract(t *testing.T, open func(t *testing.T) (n nodes.Nodes, connect func(name nodes.Name, peer Peer) (leave func()))) {
	t.Helper()
	alpha := Name(t, "alpha")
	for name, run := range map[string]func(t *testing.T){
		"a_name_without_a_node_is_not_connected": func(t *testing.T) {
			n, _ := open(t)
			all(t.Context(), t, n, alpha, nodes.ErrNotConnected)
		},
		"a_connected_node_answers_its_version": func(t *testing.T) {
			n, connect := open(t)
			connect(alpha, Peer{Version: "R"})
			if version, err := n.Version(t.Context(), alpha, "0123"); err != nil || version != "R" {
				t.Errorf("Version(%q, %q) = %q, %v; want %q, nil", alpha, "0123", version, err, "R")
			}
		},
		"a_node_that_fails_is_a_remote_error_of_its_text": func(t *testing.T) {
			n, connect := open(t)
			connect(alpha, Peer{Cause: "boom"})
			for call, ask := range requests(n, alpha) {
				if _, err := ask(t.Context()); !remote(err, "boom") {
					t.Errorf("%s returned %v; want a *nodes.RemoteError of the text %q", call, err, "boom")
				}
			}
		},
		"a_node_taken_away_is_not_connected": func(t *testing.T) {
			n, connect := open(t)
			connect(alpha, Peer{Version: "R"})()
			all(t.Context(), t, n, alpha, nodes.ErrNotConnected)
		},
		"a_request_waiting_when_its_node_is_taken_away_fails_as_disconnected": func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				leave, answers := waiting(t.Context(), t, open, alpha)
				leave()
				for call, answer := range answers {
					if err := <-answer; !remote(err, "node disconnected") {
						t.Errorf("%s waiting when its node is taken away returned %v; want a *nodes.RemoteError of the cause %q",
							call, err, "node disconnected")
					}
				}
			})
		},
		"a_context_that_ends_while_its_request_waits_is_its_error": func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				_, answers := waiting(ctx, t, open, alpha)
				cancel()
				for call, answer := range answers {
					is(t, call, <-answer, context.Canceled)
				}
			})
		},
		"a_context_ended_before_the_call_to_a_name_without_a_node_is_its_error": func(t *testing.T) {
			n, _ := open(t)
			ended, cancel := context.WithCancel(t.Context())
			cancel()
			all(ended, t, n, alpha, context.Canceled)
		},
		"a_context_ended_before_the_call_is_its_error": func(t *testing.T) {
			n, connect := open(t)
			connect(alpha, Peer{Version: "R"})
			ended, cancel := context.WithCancel(t.Context())
			cancel()
			all(ended, t, n, alpha, context.Canceled)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t)
		})
	}
}

// waiting asks, with ctx, both requests of a node that waits, in a bubble whose Wait returns once both wait on the
// node, and returns what takes the node away and the answers of the requests.
func waiting(
	ctx context.Context, t *testing.T, open func(t *testing.T) (nodes.Nodes, func(nodes.Name, Peer) func()), alpha nodes.Name,
) (leave func(), answers map[string]chan error) {
	t.Helper()
	n, connect := open(t)
	leave = connect(alpha, Peer{Waits: true})
	answers = make(map[string]chan error)
	for call, ask := range requests(n, alpha) {
		answers[call] = make(chan error, 1)
		go func() {
			_, err := ask(ctx)
			answers[call] <- err
		}()
	}
	synctest.Wait()
	return leave, answers
}

// all asks, with ctx, both requests of the node and reports one whose error is not want.
func all(ctx context.Context, t *testing.T, n nodes.Nodes, alpha nodes.Name, want error) {
	t.Helper()
	for call, ask := range requests(n, alpha) {
		_, err := ask(ctx)
		is(t, call, err, want)
	}
}

// is reports a call whose error is not want.
func is(t *testing.T, call string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s returned %v; want %v", call, err, want)
	}
}

// requests are the requests of the port to the node name, by their descriptions.
func requests(n nodes.Nodes, name nodes.Name) map[string]func(ctx context.Context) (string, error) {
	return map[string]func(context.Context) (string, error){
		`Version("alpha", "0123")`: func(ctx context.Context) (string, error) {
			return n.Version(ctx, name, "0123")
		},
	}
}

// remote reports whether err is a *nodes.RemoteError of the cause whose text is the cause alone.
func remote(err error, cause string) bool {
	var r *nodes.RemoteError
	return errors.As(err, &r) && r.Cause == cause && err.Error() == cause
}

// Name returns the node name text, and ends the test when the text is none.
func Name(t *testing.T, text string) nodes.Name {
	t.Helper()
	name, err := nodes.ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

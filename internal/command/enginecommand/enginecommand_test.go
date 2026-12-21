package enginecommand_test

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

// serverNode is the name of the node the engines of these tests switch through.
const serverNode = "server"

// switchingNode is the node of a core: the nodes in memory, and the request identifiers the core asked them with.
type switchingNode struct {
	*nodestest.Memory
	mu       sync.Mutex
	requests []string
}

// command returns the engine command of a core on native that switches through the node serverNode of n.
func (n *switchingNode) command() command.Command {
	return enginecommand.New("native", []string{"antigravity", "claude", "native"},
		func(ctx context.Context, requestID, engine string) error {
			n.mu.Lock()
			n.requests = append(n.requests, requestID)
			n.mu.Unlock()
			return n.SwitchEngine(ctx, serverNode, requestID, engine)
		})
}

// Requests returns the request identifiers the core asked the node with, in order.
func (n *switchingNode) Requests() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.requests)
}

// replies records the replies of the calls of a command.
type replies struct {
	mu   sync.Mutex
	sent []command.Reply
}

// call returns the call telegram:7 of the command with the words, whose replies r records.
func (r *replies) call(words ...string) command.Call {
	return command.Call{ID: "telegram:7", Words: words, Reply: func(_ context.Context, reply command.Reply) error {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.sent = append(r.sent, reply)
		return nil
	}}
}

// Texts returns the texts of the replies, in order.
func (r *replies) Texts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.sent))
	for _, reply := range r.sent {
		out = append(out, reply.Text)
	}
	return out
}

// assertNodeNotAsked checks that the core asked the node nothing.
func assertNodeNotAsked(t *testing.T, n *switchingNode) {
	t.Helper()
	if requests := n.Requests(); len(requests) != 0 {
		t.Errorf("the node is asked %q, want nothing", requests)
	}
}

func TestTheCommandIsNamedEngine(t *testing.T) {
	t.Parallel()
	if name := (&switchingNode{Memory: nodestest.New()}).command().Name(); name != "engine" {
		t.Errorf("the command is named %q, want engine", name)
	}
}

func TestTheMenuOffersEveryOtherEngine(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call()); err != nil {
		t.Fatal(err)
	}

	want := []command.Reply{{
		Text:    "Engine: native",
		Choices: []command.Choice{{Argument: "antigravity", Label: "antigravity"}, {Argument: "claude", Label: "claude"}},
		Plain:   "Switch: /engine antigravity, /engine claude",
	}}
	if !reflect.DeepEqual(r.sent, want) {
		t.Errorf("the owner is replied %+v, want %+v", r.sent, want)
	}
	assertNodeNotAsked(t, n)
}

func TestTheEngineTheCoreRunsOnIsAnsweredWithoutTheNode(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("native")); err != nil {
		t.Fatal(err)
	}

	if got, want := r.Texts(), []string{"Engine: native"}; !slices.Equal(got, want) {
		t.Errorf("the owner is replied %q, want %q", got, want)
	}
	assertNodeNotAsked(t, n)
}

func TestTheNodesErrorIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	n.Fail(serverNode, "boom")
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("claude")); err != nil {
		t.Fatal(err)
	}

	want := []string{"Switching the engine to claude.", "Engine not switched: boom"}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("the owner is replied %q, want %q", got, want)
	}
	if requests, switched := n.Requests(), n.Switched(serverNode); !slices.Equal(requests, []string{"telegram:7"}) ||
		!slices.Equal(switched, []string{"claude"}) {
		t.Errorf("the node is asked %q to switch to %q, want telegram:7 and claude", requests, switched)
	}
}

func TestANodeThatIsNotConnectedIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("claude")); err != nil {
		t.Fatal(err)
	}

	want := []string{"Switching the engine to claude.", "Engine not switched: node not connected"}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("the owner is replied %q, want %q", got, want)
	}
}

func TestASwitchThatDidNotRestartTheCoreIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	n.Hold(serverNode, "R")
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("claude")); err != nil {
		t.Fatal(err)
	}

	want := []string{"Switching the engine to claude.", "Engine not switched: the stack was not started again."}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("the owner is replied %q, want %q", got, want)
	}
}

func TestASwitchCutShortByTheEndOfTheCoreFails(t *testing.T) {
	t.Parallel()
	asked := make(chan struct{})
	c := enginecommand.New("native", []string{"antigravity", "claude", "native"},
		func(ctx context.Context, _, _ string) error {
			close(asked)
			<-ctx.Done()
			return ctx.Err()
		})
	r := &replies{}
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)

	go func() { ran <- c.Run(ctx, r.call("claude")) }()
	<-asked
	cancel()

	if err := <-ran; err == nil {
		t.Error("Run returned nil, want an error that leaves the message unconfirmed")
	}
	if got, want := r.Texts(), []string{"Switching the engine to claude."}; !slices.Equal(got, want) {
		t.Errorf("the owner is replied %q, want %q", got, want)
	}
}

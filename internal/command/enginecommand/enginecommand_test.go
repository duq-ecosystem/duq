package enginecommand_test

import (
	"context"
	"errors"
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

// command returns the engine command of a core on three that switches through the node serverNode of n.
func (n *switchingNode) command() command.Command {
	return enginecommand.New("three", []string{"one", "two", "three"},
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

// call returns the call example:7 of the command with the words, whose replies r records.
func (r *replies) call(words ...string) command.Call {
	return command.Call{ID: "example:7", Words: words, Reply: func(_ context.Context, reply command.Reply) error {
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

func TestTheCommandIsNamedEngine(t *testing.T) {
	t.Parallel()
	if name := (&switchingNode{Memory: nodestest.New()}).command().Name(); name != "engine" {
		t.Errorf("Name() = %q, want engine", name)
	}
}

func TestTheMenuOffersEveryOtherEngine(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call()); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []command.Reply{{
		Text:    "Engine: three",
		Choices: []command.Choice{{Argument: "one", Label: "one"}, {Argument: "two", Label: "two"}},
		Plain:   "Switch: /engine one, /engine two",
	}}
	if !reflect.DeepEqual(r.sent, want) {
		t.Errorf("Run() replied %+v, want %+v", r.sent, want)
	}
	if requests := n.Requests(); len(requests) != 0 {
		t.Errorf("Run() asked the node %q, want nothing", requests)
	}
}

func TestTheEngineTheCoreRunsOnIsAnsweredWithoutTheNode(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("three")); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	if got, want := r.Texts(), []string{"Engine: three"}; !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
	if requests := n.Requests(); len(requests) != 0 {
		t.Errorf("Run() asked the node %q, want nothing", requests)
	}
}

func TestTheNodesErrorIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	n.Fail(serverNode, "boom")
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("two")); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []string{"Switching the engine to two.", "Engine not switched: boom"}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
	if requests, switched := n.Requests(), n.Switched(serverNode); !slices.Equal(requests, []string{"example:7"}) ||
		!slices.Equal(switched, []string{"two"}) {
		t.Errorf("Run() asked the node %q to switch to %q, want example:7 and two", requests, switched)
	}
}

func TestANodeThatIsNotConnectedIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("two")); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []string{"Switching the engine to two.", "Engine not switched: node not connected"}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
}

func TestASwitchThatDidNotRestartTheCoreIsTold(t *testing.T) {
	t.Parallel()
	n := &switchingNode{Memory: nodestest.New()}
	n.Hold(serverNode, "R")
	r := &replies{}

	if err := n.command().Run(t.Context(), r.call("two")); err != nil {
		t.Fatalf("Run() returned %v", err)
	}

	want := []string{"Switching the engine to two.", "Engine not switched: the stack was not started again."}
	if got := r.Texts(); !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
}

func TestASwitchCutShortByTheEndOfTheCoreFails(t *testing.T) {
	t.Parallel()
	asked := make(chan struct{})
	c := enginecommand.New("three", []string{"one", "two", "three"},
		func(ctx context.Context, _, _ string) error {
			close(asked)
			<-ctx.Done()
			return ctx.Err()
		})
	r := &replies{}
	ctx, cancel := context.WithCancel(t.Context())
	ran := make(chan error, 1)

	go func() { ran <- c.Run(ctx, r.call("two")) }()
	<-asked
	cancel()

	if err := <-ran; !errors.Is(err, context.Canceled) {
		t.Errorf("Run() returned %v, want %v, which leaves the message unconfirmed", err, context.Canceled)
	}
	if got, want := r.Texts(), []string{"Switching the engine to two."}; !slices.Equal(got, want) {
		t.Errorf("Run() replied %q, want %q", got, want)
	}
}

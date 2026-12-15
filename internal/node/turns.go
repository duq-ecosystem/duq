package node

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"strconv"
	"sync"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/duq-ecosystem/duq/internal/bus"
	"github.com/duq-ecosystem/duq/internal/engine"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// newInstance returns the identifier of this node process: 16 random bytes in hex.
func newInstance() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// responder runs the turns the core commands on the engine and publishes their progress and outcome.
type responder struct {
	ctx context.Context
	log *slog.Logger
	nc  *nats.Conn
	js  jetstream.JetStream
	eng engine.Engine
	// system and tools are the system text and the tool server of the lead's session.
	system   string
	tools    []engine.ToolServer
	instance string
	// failed receives the first error that stops the node: a progress or outcome that could not be published.
	failed chan error

	mu sync.Mutex
	// known holds the turns this process has accepted. It describes turns of this process only, so it lives in
	// memory.
	known map[int64]bool
}

// handle answers one turn command with TurnAccepted and starts the turn unless this process already runs it.
func (r *responder) handle(msg *nats.Msg) {
	var cmd nodev1.TurnCommand
	requestID, err := bus.Decode(msg, &cmd)
	if err != nil {
		if err := bus.RespondError(msg, err.Error()); err != nil {
			r.log.Error("bus error", "error", err)
		}
		return
	}
	r.log.Info("turn command", "request_id", requestID)
	if err := bus.Respond(msg, &nodev1.TurnAccepted{Instance: r.instance}); err != nil {
		r.log.Error("bus error", "request_id", requestID, "error", err)
		return
	}
	r.mu.Lock()
	known := r.known[cmd.GetTurnId()]
	r.known[cmd.GetTurnId()] = true
	r.mu.Unlock()
	if !known {
		go r.run(&cmd)
	}
}

// run runs one turn. A turn cut short by the node's own stop publishes nothing: the core learns of it from the next
// NodeReady.
func (r *responder) run(cmd *nodev1.TurnCommand) {
	id := cmd.GetTurnId()
	requestID := strconv.FormatInt(id, 10)
	session, answer, err := r.eng.Turn(r.ctx, engine.Request{Session: cmd.GetSession(), Text: cmd.GetText(), System: r.system, Tools: r.tools}, func(ev engine.Event) {
		kind := nodev1.TurnDelta_KIND_TEXT
		if ev.Kind == engine.Thought {
			kind = nodev1.TurnDelta_KIND_THOUGHT
		}
		if err := bus.Publish(r.nc, bus.TurnDeltaSubject(id), requestID, &nodev1.TurnDelta{Kind: kind, Text: ev.Text}); err != nil {
			r.fail(err)
		}
	})
	if r.ctx.Err() != nil {
		return
	}
	done := &nodev1.TurnDone{TurnId: id}
	switch {
	case err == nil:
		done.Outcome, done.Session, done.Text = nodev1.TurnDone_OUTCOME_ANSWERED, session, answer
	case errors.Is(err, engine.ErrSessionLost):
		done.Outcome = nodev1.TurnDone_OUTCOME_SESSION_LOST
	default:
		done.Outcome, done.Error = nodev1.TurnDone_OUTCOME_FAILED, err.Error()
	}
	r.log.Info("turn done", "request_id", requestID, "outcome", done.GetOutcome().String())
	if err := bus.PublishEvent(r.ctx, r.js, bus.TurnDoneSubject(id), requestID, done); err != nil {
		r.fail(err)
	}
}

// fail stops the node with err; only the first error is kept.
func (r *responder) fail(err error) {
	select {
	case r.failed <- err:
	default:
	}
}

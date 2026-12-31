package agent

import (
	"context"
	"fmt"
	"slices"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// joining offers the running step the messages that join its turn, one at a time in the order of the journal: those
// that stand behind the turn, and those that arrive. It changes nothing: every message stays an open turn until the
// outcome of the step records it as joined. The first input that cannot join, and everything behind it, waits for the
// end of the turn.
type joining struct {
	ledger *ledger
	turn   *turn
	// request is the call of the step with the messages offered so far, and fits whether one request of the engine
	// carries it.
	request engine.Request
	fits    func(engine.Request) bool
	// messages is where the engine receives the messages, and taken are the seqs of those it received, in order.
	messages chan dialog.Message
	taken    []int64
	// last is the seq of the last event of the journal the inputs were read up to.
	last int64
	// asked is closed once the step has asked for an approval: a message then closes the approval as a turn of its own.
	asked  <-chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

// join starts offering messages to the step of the turn t with the request req, until it is stopped; asked is closed
// when the step asks for an approval. While an earlier approval waits for the owner nothing joins, and nil is
// returned.
func (tr *turns) join(ctx context.Context, t *turn, req engine.Request, asked <-chan struct{}) *joining {
	if len(tr.ledger.pending()) > 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	j := &joining{
		ledger: tr.ledger, turn: t, request: req, fits: tr.fits, messages: make(chan dialog.Message),
		last: tr.ledger.last, asked: asked, cancel: cancel, done: make(chan struct{}),
	}
	behind := slices.DeleteFunc(slices.Clone(tr.ledger.open), func(o *turn) bool {
		return o.seq <= t.seq || o.input.Kind == kindTalk
	})
	go func() {
		defer close(j.done)
		j.offer(ctx, behind)
	}()
	return j
}

// offer offers the inputs, then those the journal gets, until one of them cannot join or ctx ends. It takes the
// wake-ups of the runner, which reads the journal after the step before it waits for one. A journal that cannot be
// read ends the offers, and is the error of the runner's next read.
func (j *joining) offer(ctx context.Context, inputs []*turn) {
	for {
		for _, in := range inputs {
			if !j.offered(ctx, in) {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-j.ledger.wake:
		}
		var err error
		if inputs, err = j.arrived(ctx); err != nil {
			if ctx.Err() == nil {
				j.ledger.log.Error("messages of the running turn not read", "request_id", j.turn.origin, "error", err)
			}
			return
		}
	}
}

// arrived returns the turns of the inputs the journal got since it was last read.
func (j *joining) arrived(ctx context.Context) ([]*turn, error) {
	events, err := j.ledger.journal.Read(ctx, j.last)
	if err != nil {
		return nil, err
	}
	var inputs []*turn
	for _, e := range events {
		j.last = e.Seq
		if e.Type != string(inputReceived) {
			continue
		}
		in, err := opened(e)
		if err != nil {
			return nil, err
		}
		if in.input.Kind == kindTalk {
			continue
		}
		inputs = append(inputs, in)
	}
	return inputs, nil
}

func (j *joining) canJoin(in *turn) bool {
	return in.input.Kind == kindMessage &&
		in.sessionKey() == j.turn.sessionKey() &&
		in.input.Channel == j.turn.input.Channel &&
		in.input.Address == j.turn.input.Address &&
		in.input.User == j.turn.input.User &&
		in.input.ByOwner == j.turn.input.ByOwner
}

// offered offers the message of the turn in and reports whether the engine received it. An input that is no message,
// one of another session, place, or user, and one with which no request of the engine carries the context are not offered.
func (j *joining) offered(ctx context.Context, in *turn) bool {
	if !j.canJoin(in) {
		return false
	}
	seen := in.messageSeen(j.ledger.nodeLabel, "")
	with := j.request
	with.Messages = append(slices.Clip(with.Messages), seen)
	if !j.fits(with) {
		return false
	}
	select {
	case <-j.asked:
		return false
	default:
	}
	select {
	case j.messages <- seen:
		j.request, j.taken = with, append(j.taken, in.seq)
		return true
	case <-j.asked:
	case <-ctx.Done():
	}
	return false
}

// stop ends the offers and waits until they have ended.
func (j *joining) stop() {
	if j == nil {
		return
	}
	j.cancel()
	<-j.done
}

// records returns the turn.joined of the first n messages the engine received, which the model read. More than it
// received is an error.
func (j *joining) records(n int) ([]record, error) {
	var taken []int64
	if j != nil {
		taken = j.taken
	}
	if n > len(taken) {
		return nil, fmt.Errorf("the engine reported that the model read %d messages sent during the step, and received %d", n, len(taken))
	}
	records := make([]record, n)
	for i, seq := range taken[:n] {
		records[i] = turnJoined.of(joinedData{Into: j.turn.seq}).in(seq)
	}
	return records, nil
}

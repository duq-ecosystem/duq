// Package turns owns the turn queue (A-7) and the engine session of each chat: the tables turns and sessions, the
// state machine of a turn (A-6), and the runner that dispatches turns to the node and delivers their outcomes.
package turns

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/duq-ecosystem/duq/internal/bus"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// The errors a finished turn stores when the node did not report one. They are shown to the owner after
// "Turn failed: ".
const (
	errNodeRestarted = "the node restarted."
	errSessionLost   = "the conversation was lost; the next message starts a new one."
)

// consumerName is the durable consumer of the turn stream that the core reads.
const consumerName = "core"

// Sender sends a text to a chat; internal/telegram implements it.
type Sender interface {
	Send(ctx context.Context, chatID int64, text string) error
}

// signalKind tells what happened.
type signalKind int

const (
	stored signalKind = iota + 1
	accepted
	noResponder
	done
	ready
)

// signal is one thing the runner is told about. reply, when set, receives the outcome of handling it.
type signal struct {
	kind     signalKind
	chat     int64
	turn     int64
	instance string
	// readySeq is the runner's count of NodeReady events when the command of a noResponder signal was sent.
	readySeq  uint64
	turnDone  *nodev1.TurnDone
	nodeReady *nodev1.NodeReady
	reply     chan error
}

// Runner is the one goroutine that decides what happens to turns; everything else sends it a signal.
type Runner struct {
	log    *slog.Logger
	pool   *pgxpool.Pool
	nc     *nats.Conn
	node   string
	sender Sender
	// signals carries every signal to the runner.
	signals chan signal
	// readySeq counts the NodeReady events of the node; it lives in memory because it describes this process only.
	readySeq uint64
}

// New returns a runner that runs turns on the node named node and sends their outcomes with sender.
func New(log *slog.Logger, pool *pgxpool.Pool, nc *nats.Conn, node string, sender Sender) *Runner {
	return &Runner{log: log, pool: pool, nc: nc, node: node, sender: sender, signals: make(chan signal)}
}

// Accept stores a message of a chat as a queued turn and tells the runner. The poller calls it before it confirms
// the update to Telegram; an update stored before is not stored again.
func (r *Runner) Accept(ctx context.Context, updateID, chatID int64, text string) error {
	tag, err := r.pool.Exec(ctx,
		`INSERT INTO turns (update_id, chat_id, text, state) VALUES ($1, $2, $3, 'queued') ON CONFLICT (update_id) DO NOTHING`,
		updateID, chatID, text)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		r.log.Info("turn stored", "request_id", strconv.FormatInt(updateID, 10))
	}
	return r.send(ctx, signal{kind: stored, chat: chatID})
}

// send hands s to the runner.
func (r *Runner) send(ctx context.Context, s signal) error {
	select {
	case r.signals <- s:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Start prepares the turns after a start of the core: a turn the node never accepted is queued again; then every
// chat with an open turn advances.
func (r *Runner) Start(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, `UPDATE turns SET state = 'queued' WHERE state = 'running' AND instance IS NULL`); err != nil {
		return err
	}
	return r.advanceAll(ctx)
}

// Run handles signals until ctx ends. It returns the first error, which stops the core.
func (r *Runner) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case s := <-r.signals:
			err := r.handle(ctx, s)
			if s.reply != nil {
				s.reply <- err
			}
			if err != nil {
				return err
			}
		}
	}
}

func (r *Runner) handle(ctx context.Context, s signal) error {
	switch s.kind {
	case stored:
		return r.advance(ctx, s.chat)
	case accepted:
		if _, err := r.pool.Exec(ctx, `UPDATE turns SET instance = $2 WHERE update_id = $1 AND state = 'running'`,
			s.turn, s.instance); err != nil {
			return err
		}
		return r.advance(ctx, s.chat)
	case noResponder:
		if _, err := r.pool.Exec(ctx, `UPDATE turns SET state = 'queued' WHERE update_id = $1 AND state = 'running'`,
			s.turn); err != nil {
			return err
		}
		// Without a node the turn waits for its NodeReady; dispatching again now would only find no node again.
		// A NodeReady that arrived after the command was sent has already advanced the chat, while the turn was
		// still running, so the chat advances once more.
		if s.readySeq == r.readySeq {
			return nil
		}
		return r.advance(ctx, s.chat)
	case done:
		chat, ok, err := r.finish(ctx, s.turnDone)
		if err != nil || !ok {
			return err
		}
		return r.advance(ctx, chat)
	case ready:
		if s.nodeReady.GetName() != r.node {
			return nil
		}
		r.readySeq++
		if _, err := r.pool.Exec(ctx,
			`UPDATE turns SET state = 'finished', error = $2 WHERE state = 'running' AND instance IS NOT NULL AND instance <> $1`,
			s.nodeReady.GetInstance(), errNodeRestarted); err != nil {
			return err
		}
		return r.advanceAll(ctx)
	default:
		return fmt.Errorf("unknown signal %d", s.kind)
	}
}

// finish stores the outcome of a running turn and the chat's session, and returns the chat. A turn that is not
// running is left as it is: the event that finishes it is a repeat.
func (r *Runner) finish(ctx context.Context, d *nodev1.TurnDone) (int64, bool, error) {
	var chat int64
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT chat_id FROM turns WHERE update_id = $1 AND state = 'running' FOR UPDATE`,
			d.GetTurnId()).Scan(&chat)
		if err != nil {
			return err
		}
		var answer, cause *string
		switch d.GetOutcome() {
		case nodev1.TurnDone_OUTCOME_ANSWERED:
			answer = &d.Text
			_, err = tx.Exec(ctx, `INSERT INTO sessions (chat_id, engine_session) VALUES ($1, $2)
				ON CONFLICT (chat_id) DO UPDATE SET engine_session = EXCLUDED.engine_session`, chat, d.GetSession())
		case nodev1.TurnDone_OUTCOME_FAILED:
			cause = &d.Error
		case nodev1.TurnDone_OUTCOME_SESSION_LOST:
			lost := errSessionLost
			cause = &lost
			_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE chat_id = $1`, chat)
		default:
			return fmt.Errorf("turn %d: unknown outcome %s", d.GetTurnId(), d.GetOutcome())
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE turns SET state = 'finished', answer = $2, error = $3 WHERE update_id = $1`,
			d.GetTurnId(), answer, cause)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return chat, err == nil, err
}

// advanceAll advances every chat that has a turn not yet delivered.
func (r *Runner) advanceAll(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT chat_id FROM turns WHERE state <> 'delivered' ORDER BY chat_id`)
	if err != nil {
		return err
	}
	chats, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, chat := range chats {
		if err := r.advance(ctx, chat); err != nil {
			return err
		}
	}
	return nil
}

// advance delivers the finished turns of the chat in order and then dispatches its oldest queued turn when none is
// running. A failed send stops it; the turn stays finished and is sent again on the chat's next signal.
func (r *Runner) advance(ctx context.Context, chat int64) error {
	delivered, err := r.deliver(ctx, chat)
	if err != nil || !delivered {
		return err
	}
	return r.dispatch(ctx, chat)
}

// deliver sends the outcome of every finished turn of the chat and reports whether all were sent.
func (r *Runner) deliver(ctx context.Context, chat int64) (bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT update_id, coalesce(answer, ''), coalesce(error, '') FROM turns
		WHERE chat_id = $1 AND state = 'finished' ORDER BY update_id`, chat)
	if err != nil {
		return false, err
	}
	type outcome struct {
		Turn          int64
		Answer, Cause string
	}
	finished, err := pgx.CollectRows(rows, pgx.RowToStructByPos[outcome])
	if err != nil {
		return false, err
	}
	for _, o := range finished {
		text := o.Answer
		if o.Cause != "" {
			text = "Turn failed: " + o.Cause
		}
		if err := r.sender.Send(ctx, chat, text); err != nil {
			r.log.Error("telegram send failed", "request_id", strconv.FormatInt(o.Turn, 10), "error", err)
			return false, nil
		}
		if _, err := r.pool.Exec(ctx, `UPDATE turns SET state = 'delivered' WHERE update_id = $1 AND state = 'finished'`,
			o.Turn); err != nil {
			return false, err
		}
	}
	return true, nil
}

// dispatch marks the oldest queued turn of the chat running, unless one is running, and sends its command.
func (r *Runner) dispatch(ctx context.Context, chat int64) error {
	var cmd nodev1.TurnCommand
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var busy bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM turns WHERE chat_id = $1 AND state = 'running')`,
			chat).Scan(&busy); err != nil || busy {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT t.update_id, t.text, coalesce(s.engine_session, '') FROM turns t
			LEFT JOIN sessions s ON s.chat_id = t.chat_id
			WHERE t.chat_id = $1 AND t.state = 'queued' ORDER BY t.update_id LIMIT 1`, chat).
			Scan(&cmd.TurnId, &cmd.Text, &cmd.Session)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE turns SET state = 'running', instance = NULL WHERE update_id = $1`, cmd.GetTurnId())
		return err
	})
	if err != nil || cmd.GetTurnId() == 0 {
		return err
	}
	seq := r.readySeq
	go r.command(ctx, chat, &cmd, seq)
	return nil
}

// command sends the turn command to the node and tells the runner whether the node accepted it.
func (r *Runner) command(ctx context.Context, chat int64, cmd *nodev1.TurnCommand, readySeq uint64) {
	requestID := strconv.FormatInt(cmd.GetTurnId(), 10)
	var reply nodev1.TurnAccepted
	s := signal{kind: accepted, chat: chat, turn: cmd.GetTurnId()}
	err := bus.Request(ctx, r.nc, bus.NodeTurnSubject(r.node), requestID, cmd, &reply)
	switch {
	case err == nil:
		s.instance = reply.GetInstance()
	case errors.Is(err, nats.ErrNoResponders):
		r.log.Info("node not ready", "request_id", requestID)
		s.kind, s.readySeq = noResponder, readySeq
	default:
		r.log.Error("turn command failed", "request_id", requestID, "error", err)
		s.kind, s.readySeq = noResponder, readySeq
	}
	if err := r.send(ctx, s); err != nil {
		r.log.Info("turn command reply dropped at stop", "request_id", requestID)
	}
}

// Consume reads the turn stream until ctx ends: every TurnDone and NodeReady goes to the runner, and is acknowledged
// after the runner has stored its effect.
func (r *Runner) Consume(ctx context.Context, js jetstream.JetStream) error {
	if err := bus.EnsureTurnStream(ctx, js); err != nil {
		return err
	}
	consumer, err := js.CreateOrUpdateConsumer(ctx, bus.TurnStream, jetstream.ConsumerConfig{
		Durable:       consumerName,
		AckPolicy:     jetstream.AckExplicitPolicy,
		MaxAckPending: 1,
	})
	if err != nil {
		return err
	}
	consuming, err := consumer.Consume(func(msg jetstream.Msg) { r.event(ctx, msg) },
		jetstream.ConsumeErrHandler(func(_ jetstream.ConsumeContext, err error) { r.log.Error("bus error", "error", err) }))
	if err != nil {
		return err
	}
	<-ctx.Done()
	consuming.Stop()
	return nil
}

// event hands one stream message to the runner and acknowledges it once the runner has handled it.
func (r *Runner) event(ctx context.Context, msg jetstream.Msg) {
	s := signal{reply: make(chan error, 1)}
	var err error
	if strings.HasSuffix(msg.Subject(), ".done") {
		s.kind, s.turnDone = done, &nodev1.TurnDone{}
		_, err = bus.DecodeEvent(msg, s.turnDone)
	} else {
		s.kind, s.nodeReady = ready, &nodev1.NodeReady{}
		_, err = bus.DecodeEvent(msg, s.nodeReady)
	}
	if err != nil {
		// A message that cannot be decoded will never be: it is dropped with an error line, so that it does not
		// hold back every event behind it.
		r.log.Error("stream message dropped", "subject", msg.Subject(), "error", err)
		if err := msg.Term(); err != nil {
			r.log.Error("bus error", "error", err)
		}
		return
	}
	if r.send(ctx, s) != nil {
		return
	}
	select {
	case err := <-s.reply:
		if err != nil {
			return
		}
		if err := msg.Ack(); err != nil {
			r.log.Error("bus error", "error", err)
		}
	case <-ctx.Done():
	}
}

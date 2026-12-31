package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// turns runs the turns, on the engine or, a turn of a command of the core, by its command, one at a time in journal
// order, compacts the context of the turns, and delivers their answers.
type turns struct {
	log           *slog.Logger
	engine        engine.Engine
	compactEngine engine.Engine
	engineDown    string
	// tools returns the tools of one turn, whose calls with consequences record is given as pending approvals.
	tools func(record func(approval.Pending)) tools.Provider
	// fits reports whether the context of a request is within what one request of the engine carries.
	fits             func(engine.Request) bool
	compactWatermark func(engine.Request) bool
	// keepTurns is the number of latest turns a compaction leaves word for word.
	keepTurns int
	channels  map[string]channel.Channel
	// commands are the commands of the core by name.
	commands       map[string]command.Command
	ledger         *ledger
	approvals      *approvals
	place          place
	allowlist      identity.Allowlist
	locations      identity.Locations
	speech         speech.Speech
	onApprovalDone func(ctx context.Context, tool string, approved bool, outcome string)
	startTurn      func(ctx context.Context, turn int64, kind, channel string) (context.Context, func(outcome string, err error))
	tagCompaction  func(ctx context.Context, turn int64) context.Context
	chatTools      []tools.Tool
	replyModes     map[int64]string
}

// advance runs the open turns in the order of the journal, one at a time: it runs and delivers a turn, until none is
// left. When no turn is open and an untold failure awaits, it wakes the model with a failure notice.
func (tr *turns) advance(ctx context.Context) error {
	for {
		t := tr.ledger.next()
		switch {
		case t == nil:
			woke, err := tr.ledger.wakeForFailure(ctx, tr.place)
			if err != nil {
				return err
			}
			if woke {
				continue
			}
			return tr.compactIdle(ctx)
		case !t.finished:
			if err := tr.run(ctx, t); err != nil {
				return err
			}
		default:
			if err := tr.deliver(ctx, t); err != nil {
				return err
			}
		}
	}
}

// run runs the turn t, which is not finished: a turn of a command of the core by its command, any other by a step
// on the engine.
func (tr *turns) run(ctx context.Context, t *turn) error {
	if kinds[t.input.Kind].coreCommand {
		return tr.command(ctx, t)
	}
	return tr.step(ctx, t)
}

// step closes the approvals a message leaves unanswered or readies the turn t of a press, then, unless that finished
// the turn, starts the turn, compacts its context until one request of the engine carries it, has the model answer it
// in one call, and appends the events of its answer; a call that fails fails the turn, and a summary the journal
// refuses is returned. While the calls run, a channel with drafts shows the turn's draft, whose id is the
// turn's seq. A call cut short leaves nothing in the journal, and its turn is taken again from the journal: one the
// end of ctx cut, by the next start of the core, and one the stop of the engine's service cut
// (engine.ErrUnreachable), by the runner at once, whose next call waits until the service serves.
func (tr *turns) step(ctx context.Context, t *turn) (err error) {
	outcome := "ok"
	var turnErr error
	if tr.startTurn != nil {
		var finish func(string, error)
		ctx, finish = tr.startTurn(ctx, t.seq, string(t.input.Kind), t.input.Channel)
		defer func() { finish(outcome, cmp.Or(err, turnErr)) }()
	}
	ctx = tr.bindTurnMedia(ctx, t)
	switch spec := kinds[t.input.Kind]; {
	case spec.closesApprovals:
		err = tr.approvals.closeUnanswered(ctx, t)
	case spec.preparesApproval:
		err = tr.approvals.prepare(ctx, t)
	}
	if err != nil {
		outcome = "error"
		return err
	}
	if t.finished {
		outcome = "skipped"
		return nil
	}
	if err = tr.ledger.start(ctx, t); err != nil {
		outcome = "error"
		return err
	}
	var live *drafter
	req, failure, err := tr.fit(ctx, t, &live)
	if err != nil {
		live.close()
		outcome = "error"
		return err
	}
	var records []record
	if failure == nil {
		records, failure = tr.answer(ctx, t, req, &live)
	}
	live.close()
	outcome, turnErr, err = tr.finishStep(ctx, t, records, failure)
	return err
}

func (tr *turns) finishStep(ctx context.Context, t *turn, records []record, failure error) (outcome string, turnErr, err error) {
	if errors.Is(failure, engine.ErrUnreachable) {
		tr.log.InfoContext(ctx, "step cut by the stop of the engine's service", "request_id", t.origin)
		// The step took the wake-ups of what came during it, and nothing is appended that reads the journal.
		return "unreachable", failure, tr.ledger.refresh(ctx)
	}
	if failure != nil {
		return "failed", failure, tr.ledger.append(ctx, t.seq, turnFinished.of(finishedData{Error: failure.Error()}))
	}
	if err = tr.ledger.append(ctx, t.seq, records...); err != nil {
		return "error", nil, err
	}
	return "ok", nil, nil
}

func (tr *turns) ensureDraft(ctx context.Context, t *turn, live **drafter, compacting bool) *drafter {
	if *live != nil {
		if compacting {
			(*live).beginCompaction()
		} else {
			(*live).endCompaction()
		}
		return *live
	}
	if t.input.Modality == "voice" {
		return nil
	}
	if t.isGroupChat() {
		if t.input.Addressed {
			if ra, ok := tr.channels[t.input.Channel].(channel.RichActions); ok {
				if err := ra.SendAction(ctx, t.input.Address, "typing"); err != nil && ctx.Err() == nil {
					tr.log.DebugContext(ctx, "group typing action failed", "request_id", t.origin, "error", err)
				}
			}
		}
		return nil
	}
	drafts, ok := tr.channels[t.input.Channel].(channel.Drafts)
	if !ok {
		return nil
	}
	*live = startDrafter(ctx, drafts, t.input.Address, t.seq, channel.Draft{Compacting: compacting})
	return *live
}

// fit returns the model call of the turn t as one request of the engine carries it: it compacts the context, in the
// call, until the request is carried or no earlier turn is left, and appends each summary; a turn that is too large by
// itself is given as within gives it. failure is what fails the turn, a compaction that failed, and err the journal's
// refusal of a summary.
func (tr *turns) fit(call context.Context, t *turn, live **drafter) (req engine.Request, failure, err error) {
	for {
		req := tr.withOwnerLocation(call, t, tr.ledger.request(t.seq))
		earlier := tr.ledger.before(t.seq)
		if tr.fits(req) || len(earlier) == 0 {
			req, failure := within(req, tr.fits)
			return req, failure, nil
		}
		summary, failure := tr.compact(call, t, earlier, live)
		if failure != nil {
			return engine.Request{}, failure, nil
		}
		if err := tr.ledger.append(call, t.seq, summary); err != nil {
			return engine.Request{}, nil, err
		}
	}
}

// answer has the model answer the turn t by the request req in the call, and returns the events of the answer: the messages that joined the
// turn, the model's reply, the approvals it requested, and the turn's end.
func (tr *turns) answer(call context.Context, t *turn, req engine.Request, live **drafter) ([]record, error) {
	d := tr.ensureDraft(call, t, live, false)
	var pendingMu sync.Mutex
	var pending []approval.Pending
	asked := make(chan struct{})
	ask := sync.OnceFunc(func() { close(asked) })
	req.Watch, req.Tools = d.watcher(), tr.turnTools(t, func(p approval.Pending) {
		ask()
		pendingMu.Lock()
		pending = append(pending, p)
		pendingMu.Unlock()
	})
	joining := tr.join(call, t, req, asked)
	if joining != nil {
		req.Joining = joining.messages
	}
	call = tr.bindReplySenders(call, t, d)
	reply, err := tr.call(call, t, req)
	joining.stop()
	if err != nil {
		return nil, err
	}
	orderApprovals(pending)
	records, err := joining.records(reply.Joined)
	if err != nil {
		return nil, err
	}
	if reply.Joined > 0 {
		tr.log.InfoContext(call, "messages joined the turn", "request_id", t.origin, "count", reply.Joined)
	}
	var level string
	if t.input.Modality != "" {
		level = "default"
	}
	replied := repliedData{
		Message:  reply.Message,
		Usage:    reply.Usage,
		Session:  reply.Session,
		Engine:   tr.ledger.engine,
		Level:    level,
		Modality: tr.replyModality(t),
	}
	records = append(records, modelReplied.of(replied))
	records = append(records, tr.approvals.requestEvents(t, pending)...)
	return append(records, turnFinished.of(finishedData{})), nil
}

func (tr *turns) turnTools(t *turn, record func(approval.Pending)) tools.Provider {
	if t.isOwnerTurn() {
		return wrapCalls(tr.log, tr.tools(record))
	}
	safe := tr.safeNonOwnerTools()
	return wrapCalls(tr.log, tools.ProviderFunc(func(context.Context) ([]tools.Tool, error) {
		return slices.Clone(safe), nil
	}))
}

func (tr *turns) safeNonOwnerTools() []tools.Tool {
	safe := make([]tools.Tool, 0, len(tr.chatTools))
	for _, tl := range tr.chatTools {
		if !tl.Consequences {
			safe = append(safe, tl)
		}
	}
	return safe
}

type turnPlaceKey struct{}

type turnPlace struct {
	channel       string
	address       string
	parentAddress string
	title         string
	group         bool
}

func withTurnPlace(ctx context.Context, ch, addr, parent, title string, group bool) context.Context {
	return context.WithValue(ctx, turnPlaceKey{}, turnPlace{
		channel:       ch,
		address:       addr,
		parentAddress: parent,
		title:         title,
		group:         group,
	})
}

func turnPlaceFromContext(ctx context.Context) (ch, addr, parent string) {
	p, ok := ctx.Value(turnPlaceKey{}).(turnPlace)
	if !ok {
		return "", "", ""
	}
	return p.channel, p.address, p.parentAddress
}

func groupPlaceFromContext(ctx context.Context) (turnPlace, bool) {
	p, ok := ctx.Value(turnPlaceKey{}).(turnPlace)
	if !ok || !p.group {
		return turnPlace{}, false
	}
	return p, true
}

func (tr *turns) bindTurnMedia(ctx context.Context, t *turn) context.Context {
	if ms, ok := tr.channels[t.input.Channel].(channel.MediaSender); ok {
		return withMediaSender(ctx, ms, t.input.Address)
	}
	return ctx
}

func (tr *turns) bindReplySenders(call context.Context, t *turn, d *drafter) context.Context {
	call = withTurnPlace(call, t.input.Channel, t.input.Address, t.input.ParentAddress, t.input.ChatTitle, t.isGroupChat())
	call = speech.WithReplyMode(call, func(modality string) {
		if tr.replyModes == nil {
			tr.replyModes = make(map[int64]string)
		}
		tr.replyModes[t.seq] = modality
		if modality == "voice" {
			d.close()
		}
	})
	if vs, ok := tr.channels[t.input.Channel].(channel.VoiceSender); ok {
		call = speech.WithAudioSender(call, func(ogg []byte) error {
			return vs.SendVoice(call, t.input.Address, ogg)
		})
	}
	call = tr.bindTurnMedia(call, t)
	if ch := tr.channels[t.input.Channel]; ch != nil {
		ownerTurn := t.isOwnerTurn()
		var allowTarget func(context.Context, string) (string, error)
		if ownerTurn && tr.allowlist != nil {
			allowTarget = func(ctx context.Context, addr string) (string, error) {
				return resolveAllowedTarget(ctx, tr.allowlist, t.input.Channel, addr)
			}
		}
		call = withRichTarget(call, ch, t.input.Address, ownerTurn, allowTarget)
	}
	return call
}

// orderApprovals stably sorts pending approvals by call-order index when stamped via tools.WithCallIndex.
func orderApprovals(pending []approval.Pending) {
	slices.SortStableFunc(pending, func(a, b approval.Pending) int {
		switch {
		case a.HasOrder && b.HasOrder:
			return cmp.Compare(a.Order, b.Order)
		case a.HasOrder:
			return -1
		case b.HasOrder:
			return 1
		default:
			return 0
		}
	})
}

func (tr *turns) replyModality(t *turn) string {
	if m, ok := tr.replyModes[t.seq]; ok && m != "" {
		return m
	}
	return t.input.Modality
}

// call has the engine take the request; a reply without tool parts whose text is nothing but white space is
// engine.ErrNoText, for every engine.
func (tr *turns) call(ctx context.Context, t *turn, req engine.Request) (engine.Reply, error) {
	return tr.callOn(ctx, tr.engine, t, req)
}

func (tr *turns) callOn(ctx context.Context, eng engine.Engine, t *turn, req engine.Request) (engine.Reply, error) {
	if t != nil {
		req.Waiting = func() { tr.notifyEngineDown(ctx, t) }
	}
	reply, err := cmp.Or(eng, tr.engine).Step(ctx, req)
	if err == nil && !reply.Message.HasToolParts() && strings.TrimSpace(reply.Message.Text()) == "" {
		err = engine.ErrNoText
	}
	return reply, err
}

// notifyEngineDown sends Parts.EngineDown to the owner in the default channel once per turn and records engine.awaited.
func (tr *turns) notifyEngineDown(ctx context.Context, t *turn) {
	if t.awaited || tr.engineDown == "" {
		return
	}
	ch := tr.channels[tr.place.channel]
	err := send(ctx, ch, tr.place.address, tr.engineDown)
	if ctx.Err() != nil {
		return
	}
	var d awaitedData
	if err != nil {
		d.Error = err.Error()
		tr.log.ErrorContext(ctx, "engine down notice not sent", "request_id", t.origin, "error", err)
	}
	if err := tr.ledger.append(ctx, t.seq, engineAwaited.of(d)); err != nil {
		tr.log.ErrorContext(ctx, "engine awaited event not appended", "request_id", t.origin, "error", err)
	}
}

// compact returns the context.compacted of the summary the model makes, in the call, of the oldest turns of the
// context, of the turns earlier than the turn t, that one request of the engine carries, keeping its latest keepTurns
// turns.
func (tr *turns) compact(call context.Context, t *turn, earlier []int64, live **drafter) (record, error) {
	req, through, err := tr.ledger.summarising(t.sessionKey(), earlier, tr.keepTurns, tr.fits)
	if err != nil {
		return record{}, fmt.Errorf("context compaction failed: %w", err)
	}
	d := tr.ensureDraft(call, t, live, true)
	req.Watch = d.compactionWatcher()
	compactCtx := call
	if tr.tagCompaction != nil {
		compactCtx = tr.tagCompaction(compactCtx, t.seq)
	}
	reply, err := tr.callOn(compactCtx, tr.compactEngine, t, req)
	if err != nil {
		return record{}, fmt.Errorf("context compaction failed: %w", err)
	}
	tr.log.InfoContext(compactCtx, "context compacted", "request_id", t.origin)
	return contextCompacted.of(compactedData{Summary: reply.Message.Text(), Through: through, Usage: reply.Usage}), nil
}

// compactIdle runs background watermark compaction on compactEngine once the turn queue is empty, appending
// context.compacted outside live user turns when older turns before keepTurns exceed compactWatermark.
func (tr *turns) compactIdle(ctx context.Context) error {
	if tr.compactWatermark == nil || tr.compactWatermark(tr.ledger.request(0)) {
		return nil
	}
	req, through, ok, err := tr.ledger.idleSummarisable(tr.keepTurns, tr.fits)
	if err != nil || !ok {
		return nil //nolint:nilerr // background idle compaction skips non-fittable prefix without crashing the runner.
	}
	compactCtx := ctx
	if tr.tagCompaction != nil {
		compactCtx = tr.tagCompaction(compactCtx, through)
	}
	reply, err := tr.callOn(compactCtx, tr.compactEngine, nil, req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		tr.log.WarnContext(compactCtx, "idle context compaction failed", "through", through, "error", err)
		return nil
	}
	tr.log.InfoContext(compactCtx, "context compacted in idle background", "through", through)
	return tr.ledger.append(ctx, through, contextCompacted.of(compactedData{
		Summary: reply.Message.Text(),
		Through: through,
		Usage:   reply.Usage,
	}))
}

// deliver shows the cards of the approvals of the finished turn t with its outcome on the last of them, one message,
// and sends the outcome through the channel of its input when no card carried it, unless it was sent before or its send
// failed.
func (tr *turns) deliver(ctx context.Context, t *turn) error {
	before := t.answered
	if err := tr.approvals.show(ctx, t, tr.onCard(t)); err != nil || before {
		return err
	}
	if t.answered {
		delete(tr.replyModes, t.seq)
		tr.log.InfoContext(ctx, "answer delivered", "request_id", t.origin)
	} else if err := tr.deliverAnswer(ctx, t); err != nil {
		return err
	}
	if t.input.Kind == kindApproval && t.decided != nil && tr.onApprovalDone != nil {
		outcome := "rejected"
		if t.status == approved {
			outcome = "approved"
		}
		tr.onApprovalDone(ctx, t.decided.Tool, t.status == approved, outcome)
	}
	return nil
}

// onCard returns the outcome of the finished turn t that the card of its approval carries: words to the chat the cards
// are shown in, not sent yet. An outcome that is spoken or belongs to another chat is sent there by itself.
func (tr *turns) onCard(t *turn) string {
	text, sent := t.text()
	here := t.input.Channel == tr.place.channel && t.input.Address == tr.place.address
	if !sent || t.answered || !here || tr.spoken(t) {
		return ""
	}
	return text
}

// spoken reports whether the outcome of the turn t is sent as a voice message.
func (tr *turns) spoken(t *turn) bool {
	_, speaks := tr.channels[t.input.Channel].(channel.VoiceSender)
	return speaks && tr.speech != nil && tr.replyModality(t) == "voice"
}

// deliverAnswer sends the outcome of the finished turn t message by message, from the one after the last its
// answer.part records, appends an answer.part after each message that has a later one and its answer.delivered after
// the last; an answer that is the silence marker is not sent, and the turn gets answer.withheld instead. It is the
// one place that reads the outcome of a send: a message whose send failed closes the turn with send.failed and the
// error, and nothing sends it or a later one again. A send the core's stop cut short ends in a context in which the
// journal appends nothing, so its turn stays as it was for the next start; what the journal refused is returned.
func (tr *turns) deliverAnswer(ctx context.Context, t *turn) error {
	ch := tr.channels[t.input.Channel]
	text, sent := t.text()
	if !sent {
		delete(tr.replyModes, t.seq)
		if err := tr.ledger.append(ctx, t.seq, answerWithheld.of(noData{})); err != nil {
			return err
		}
		tr.log.InfoContext(ctx, "answer withheld", "request_id", t.origin)
		return nil
	}
	if vs, ok := ch.(channel.VoiceSender); ok && tr.spoken(t) {
		return tr.deliverVoice(ctx, t, vs, text)
	}
	if t.input.Channel == "node" && t.input.Modality == "text" {
		return tr.markDelivered(ctx, t)
	}
	if t.parts == 0 && t.isGroupChat() && t.input.MessageID != "" {
		if rs, ok := ch.(channel.ReplySender); ok {
			if _, err := rs.SendReply(ctx, t.input.Address, channel.Reply{Text: text, ReplyTo: t.input.MessageID}); err != nil {
				return tr.sendFailed(ctx, t, err)
			}
			return tr.markDelivered(ctx, t)
		}
	}
	return tr.deliverChannelParts(ctx, ch, t, text)
}

func (tr *turns) markDelivered(ctx context.Context, t *turn) error {
	delete(tr.replyModes, t.seq)
	if err := tr.ledger.append(ctx, t.seq, answerDelivered.of(noData{})); err != nil {
		return err
	}
	tr.log.InfoContext(ctx, "answer delivered", "request_id", t.origin)
	return nil
}

func (tr *turns) deliverChannelParts(ctx context.Context, ch channel.Channel, t *turn, text string) error {
	for part := t.parts; ; part++ {
		more, err := ch.Send(ctx, t.input.Address, text, part)
		if err != nil {
			return tr.sendFailed(ctx, t, err)
		}
		if !more {
			return tr.markDelivered(ctx, t)
		}
		if err := tr.ledger.append(ctx, t.seq, answerPart.of(noData{})); err != nil {
			return err
		}
	}
}

func (tr *turns) deliverVoice(ctx context.Context, t *turn, vs channel.VoiceSender, text string) error {
	delete(tr.replyModes, t.seq)
	audio, err := tr.speech.Synthesize(ctx, text, "ogg_opus")
	if err != nil {
		return tr.sendFailed(ctx, t, err)
	}
	if err := vs.SendVoice(ctx, t.input.Address, audio); err != nil {
		return tr.sendFailed(ctx, t, err)
	}
	if err := tr.ledger.append(ctx, t.seq, answerDelivered.of(noData{})); err != nil {
		return err
	}
	tr.log.InfoContext(ctx, "answer delivered", "request_id", t.origin)
	return nil
}

// sendFailed appends the send.failed of the turn t whose send failed with cause, and logs it once the journal holds
// it.
func (tr *turns) sendFailed(ctx context.Context, t *turn, cause error) error {
	if err := tr.ledger.append(ctx, t.seq, sendFailed.of(sendFailedData{Error: cause.Error(), Refused: errors.Is(cause, channel.ErrRefused)})); err != nil {
		return err
	}
	tr.ledger.answers.Store(false)
	tr.log.ErrorContext(ctx, "answer not delivered", "request_id", t.origin, "error", cause)
	return nil
}

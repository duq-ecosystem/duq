package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
)

// Snapshot is an immutable, lock-free view of the conversation context for the fast talker (cheap tier).
type Snapshot struct {
	System          string
	TalkerSystem    string
	OwnerLanguage   string
	Summary         string
	Messages        []dialog.Message
	TalkerMessages  []dialog.Message
	ActiveTasks     []string
	ActiveNodeTasks map[string]int
}

type pendingTalk struct {
	origin      string
	messages    [2]dialog.Message
	interrupted bool
}

type approvalOrigin struct {
	session string
	channel string
	address string
}

const failureWakeText = "Something failed after your last answer, and nobody was waiting for its outcome. The lines in square brackets above say what failed and why. Nothing is repeated by itself: decide what to do now, such as sending your owner again what did not arrive, doing it another way, or staying silent."

// ledger is the journal and its fold: it alone appends to the journal and reads it into its state, which the parts
// see through its methods.
type ledger struct {
	log     *slog.Logger
	journal journal.Journal
	// wake tells the runner that the journal has new inputs. It holds at most one signal: the runner reads everything
	// new on each.
	wake chan struct{}
	// answers reports whether the default channel has answered since the last failed send or unshown card.
	answers      atomic.Bool
	snapshot     atomic.Pointer[Snapshot]
	ownerLang    atomic.Pointer[string]
	talkerSystem string

	snapMu           sync.Mutex
	foldedSystem     string
	foldedSummary    string
	foldedMsgs       []dialog.Message
	foldedTalkerMsgs []dialog.Message
	foldedActive     []string
	foldedNodeTasks  map[string]int
	pendingTalks     []pendingTalk
	foldedTalks      map[string]struct{}

	approvalMu      sync.RWMutex
	approvalOrigins map[string]approvalOrigin

	state
}

func (l *ledger) setOwnerLanguage(language string) {
	lang := strings.TrimSpace(language)
	if lang == "" {
		return
	}
	l.ownerLang.Store(&lang)
	l.snapMu.Lock()
	defer l.snapMu.Unlock()
	if l.foldedSystem != "" {
		l.storeSnapshotLocked()
	}
}

func (l *ledger) currentOwnerLanguage() string {
	if p := l.ownerLang.Load(); p != nil {
		return *p
	}
	return ""
}

// load reads the journal at the start of the core and has check take every open turn, whose error is its own.
func (l *ledger) load(ctx context.Context, check func(*turn) error) error {
	if err := l.refresh(ctx); err != nil {
		return err
	}
	for _, t := range l.open {
		if err := check(t); err != nil {
			return err
		}
	}
	return nil
}

// put appends the input.received of the origin with the data to the journal and wakes the runner. An origin the
// journal holds is a repeat: it changes nothing and wakes nobody.
func (l *ledger) put(ctx context.Context, origin string, data inputData) error {
	r := inputReceived.of(data)
	raw, err := r.data()
	if err != nil {
		return err
	}
	err = l.journal.Append(ctx, journal.Event{Origin: origin, Type: r.eventType, Data: raw})
	if errors.Is(err, journal.ErrDuplicate) {
		return nil
	}
	if err != nil {
		return err
	}
	l.log.Info("input received", "request_id", origin)
	l.signalWake()
	return nil
}

// signalWake sends one signal to wake the runner without blocking.
func (l *ledger) signalWake() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// wakeForFailure appends the input that has the model see a failure no call followed, and reports whether it did.
func (l *ledger) wakeForFailure(ctx context.Context, p place) (bool, error) {
	if l.untold == 0 || (l.again && !l.answers.Load()) {
		return false, nil
	}
	if err := l.put(ctx, fmt.Sprintf("%s%d", failureOrigin, l.untold), p.input(kindNotice, failureWakeText)); err != nil {
		return false, err
	}
	if err := l.refresh(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// start appends the turn.started of the turn t when it is not started, followed by the events of the turn, in one
// append. A turn that calls the engine and is already started was running when its step was cut, by the stop of the
// core or of the engine's service: it is taken again in a new engine session, as the runtime's session may hold its
// message unanswered. A command calls no engine and keeps the session.
func (l *ledger) start(ctx context.Context, t *turn, records ...record) error {
	if t.started {
		if t.input.Kind != kindCommand {
			l.thread(t.sessionKey()).session = ""
		}
	} else {
		records = append([]record{turnStarted.of(noData{})}, records...)
	}
	if len(records) == 0 {
		return nil
	}
	return l.append(ctx, t.seq, records...)
}

// append appends the records as events of the turn seq, or of no turn when seq is zero, but a record of another turn as
// an event of that one, in one append and reads the journal.
func (l *ledger) append(ctx context.Context, seq int64, records ...record) error {
	events := make([]journal.Event, 0, len(records))
	for _, r := range records {
		raw, err := r.data()
		if err != nil {
			return err
		}
		events = append(events, journal.Event{Turn: cmp.Or(r.turn, seq), Type: r.eventType, Data: raw})
	}
	if err := l.journal.Append(ctx, events...); err != nil {
		return err
	}
	return l.refresh(ctx)
}

// await waits for a wake-up and folds what the journal has new into the state. It ends with the error of ctx when ctx
// ends first.
func (l *ledger) await(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.wake:
		return l.refresh(ctx)
	}
}

// refresh folds the events appended since the last read into the state and publishes an updated Snapshot.
func (l *ledger) refresh(ctx context.Context) error {
	l.ownerLanguage = l.currentOwnerLanguage()
	events, err := l.journal.Read(ctx, l.last)
	if err != nil {
		return err
	}
	if err := l.fold(events); err != nil {
		return err
	}
	var foldedOrigins []string
	for _, e := range events {
		if e.Type == string(inputReceived) && e.Origin != "" {
			foldedOrigins = append(foldedOrigins, e.Origin)
		}
	}
	l.publishSnapshot(foldedOrigins)
	l.syncApprovalOrigins()
	return nil
}

func (l *ledger) syncApprovalOrigins() {
	l.approvalMu.Lock()
	defer l.approvalMu.Unlock()
	if len(l.approvals) == 0 {
		l.approvalOrigins = nil
		return
	}
	origins := make(map[string]approvalOrigin, len(l.approvals))
	for _, ap := range l.approvals {
		origins[ap.ID] = approvalOrigin{
			session: normalizeSession(ap.session),
			channel: ap.turnChannel,
			address: ap.turnAddress,
		}
	}
	l.approvalOrigins = origins
}

func (l *ledger) approvalOrigin(id string) (session, ch, addr string) {
	l.approvalMu.RLock()
	defer l.approvalMu.RUnlock()
	orig := l.approvalOrigins[id]
	return orig.session, orig.channel, orig.address
}

// recordTalk adds a committed talk turn to the lock-protected pendingTalks overlay and updates Snapshot immediately.
func (l *ledger) recordTalk(origin string, userMsg, replyMsg dialog.Message, interrupted bool) {
	l.snapMu.Lock()
	defer l.snapMu.Unlock()
	if _, ok := l.foldedTalks[origin]; ok {
		return
	}
	if !slices.ContainsFunc(l.pendingTalks, func(pt pendingTalk) bool { return pt.origin == origin }) {
		l.pendingTalks = append(l.pendingTalks, pendingTalk{
			origin:      origin,
			messages:    [2]dialog.Message{userMsg, replyMsg},
			interrupted: interrupted,
		})
	}
	l.storeSnapshotLocked()
}

func activeTasksSnapshot(open []*turn) ([]string, map[string]int) {
	var active []string
	var activeByNode map[string]int
	for _, t := range open {
		if t.sessionKey() != mainSession || t.finished || t.answered || t.input.Kind == kindCommand || t.input.Kind == kindTalk {
			continue
		}
		if txt := t.input.Message.Text(); txt != "" {
			active = append(active, fmt.Sprintf("[%s] %s", t.input.Channel, txt))
		}
		if t.input.Node != "" {
			if activeByNode == nil {
				activeByNode = make(map[string]int)
			}
			activeByNode[t.input.Node]++
		}
	}
	return active, activeByNode
}

func (l *ledger) publishSnapshot(foldedOrigins []string) {
	main := l.mainThread()
	msgs := make([]dialog.Message, len(main.context))
	for i, e := range main.context {
		msgs[i] = e.message
	}
	var talkerMsgs []dialog.Message
	for _, entry := range l.talkerTurns {
		talkerMsgs = append(talkerMsgs, entry.msgs...)
	}
	active, activeByNode := activeTasksSnapshot(l.open)
	l.snapMu.Lock()
	defer l.snapMu.Unlock()
	l.foldedSystem = l.system
	l.foldedSummary = summary(main.summary)
	l.foldedMsgs = slices.Clip(msgs)
	l.foldedTalkerMsgs = slices.Clip(talkerMsgs)
	l.foldedActive = slices.Clip(active)
	l.foldedNodeTasks = activeByNode
	l.reconcileFoldedOriginsLocked(foldedOrigins)
	l.storeSnapshotLocked()
}

func (l *ledger) reconcileFoldedOriginsLocked(foldedOrigins []string) {
	for _, o := range foldedOrigins {
		if strings.HasPrefix(o, "voice:") {
			if l.foldedTalks == nil {
				l.foldedTalks = make(map[string]struct{})
			}
			l.foldedTalks[o] = struct{}{}
		}
	}
	if len(foldedOrigins) > 0 && len(l.pendingTalks) > 0 {
		l.pendingTalks = slices.DeleteFunc(l.pendingTalks, func(pt pendingTalk) bool {
			return slices.Contains(foldedOrigins, pt.origin)
		})
	}
}

func (l *ledger) storeSnapshotLocked() {
	sys := l.foldedSystem
	if sys == "" {
		sys = l.system
	}
	msgs := make([]dialog.Message, 0, len(l.foldedMsgs)+len(l.pendingTalks)*2)
	msgs = append(msgs, l.foldedMsgs...)
	talkerMsgs := make([]dialog.Message, 0, len(l.foldedTalkerMsgs)+len(l.pendingTalks)*2)
	talkerMsgs = append(talkerMsgs, l.foldedTalkerMsgs...)
	for _, pt := range l.pendingTalks {
		msgs = append(msgs, pt.messages[0], pt.messages[1])
		talkerMsgs = append(talkerMsgs, buildTurnTalkerMsgs(pt.messages[:1], pt.messages[1], pt.interrupted)...)
	}
	l.snapshot.Store(&Snapshot{
		System:          sys,
		TalkerSystem:    l.talkerSystem,
		OwnerLanguage:   l.currentOwnerLanguage(),
		Summary:         l.foldedSummary,
		Messages:        slices.Clip(msgs),
		TalkerMessages:  slices.Clip(talkerMsgs),
		ActiveTasks:     slices.Clip(l.foldedActive),
		ActiveNodeTasks: maps.Clone(l.foldedNodeTasks),
	})
}

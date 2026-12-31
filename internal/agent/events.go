package agent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/said"
)

// The types of the events, kept in the append-only journal (A-6).
const (
	// The events of a turn, in the order a delivered answer leaves them.
	inputReceived event[inputData] = "input.received"
	turnStarted   event[noData]    = "turn.started"
	// turnJoined closes the turn of a message the model read during another turn, whose answer answers it.
	turnJoined   event[joinedData]   = "turn.joined"
	modelReplied event[repliedData]  = "model.replied"
	turnFinished event[finishedData] = "turn.finished"
	// answerPart follows each sent message of an answer that has a later one: their count is the message to continue
	// from.
	answerPart event[noData] = "answer.part"
	// sendFailed closes a turn at the message of its outcome whose send failed, with the cause.
	sendFailed event[sendFailedData] = "send.failed"
	// answerUndelivered is the send.failed of a message refused for good as earlier versions recorded it, with its
	// error alone; journals written by them hold it.
	answerUndelivered event[sendFailedData] = "answer.undelivered"
	answerDelivered   event[noData]         = "answer.delivered"
	// answerWithheld closes a turn whose answer sends nothing: nothing was sent.
	answerWithheld event[noData] = "answer.withheld"
	// contextCompacted records a summary of the conversation, made before the model call of the turn it names.
	contextCompacted event[compactedData] = "context.compacted"
	// ownerGreeted recorded the fixed greeting of the owner through a channel, which earlier versions sent; journals
	// written by them hold it, and it changes nothing.
	ownerGreeted = "owner.greeted"
	// The events of an approval lifecycle.
	approvalRequested event[approvalRequestedData] = "approval.requested"
	approvalShown     event[approvalShownData]     = "approval.shown"
	approvalDecided   event[approvalDecidedData]   = "approval.decided"
	// toolStarted precedes the run of an approved call: without its tool.executed after it, the call was cut off.
	toolStarted  event[toolStartedData]  = "tool.started"
	toolExecuted event[toolExecutedData] = "tool.executed"
	// faultNoted records a failure of an action of the core that has no other event of its own.
	faultNoted event[faultNotedData] = "fault.noted"
	// engineAwaited records that the owner was told (or attempted to be told) that the engine's service is down.
	engineAwaited event[awaitedData] = "engine.awaited"
	// commandReceived and commandEnded recorded a command of the core beside the turns, which earlier versions
	// did; journals written by them hold both, and they change nothing.
	commandReceived = "command.received"
	commandEnded    = "command.ended"
)

// The beginnings of the origins of the core's own inputs: of a version, followed by the version, of a notice,
// followed by a random text, and of a failure wake-up, followed by the seq of the turn or the message's origin.
const (
	versionOrigin = "version:"
	noticeOrigin  = "notice:"
	signalOrigin  = "connector:"
	triggerOrigin = "trigger:"
	failureOrigin = "failure:"
)

// kind is what an input is.
type kind string

// The kinds of input: a person's message through a channel, the core's own notice that it came up on a version, the
// owner's press on an approval card, the core's notice of what happened outside a turn, an external MCP connector signal,
// a fired time or event trigger, and the owner's command of the core, sent as a message or as a press on a choice.
const (
	kindMessage  kind = "message"
	kindVersion  kind = "version"
	kindApproval kind = "approval"
	kindNotice   kind = "notice"
	kindSignal   kind = "signal"
	kindTrigger  kind = "trigger"
	kindCommand  kind = "command"
	kindTalk     kind = "talk"
	kindTask     kind = "task"
)

// kindSpec declares the lifecycle and formatting properties of an input kind in one table.
type kindSpec struct {
	ownerSpoke       bool
	closesApprovals  bool
	preparesApproval bool
	coreCommand      bool
	autonomous       bool
	carriesOwnerLang bool
}

var kinds = map[kind]kindSpec{ //nolint:gochecknoglobals // declarative table of input kind properties.
	kindMessage:  {ownerSpoke: true, closesApprovals: true},
	kindTalk:     {ownerSpoke: true},
	kindTask:     {},
	kindApproval: {preparesApproval: true},
	kindCommand:  {coreCommand: true},
	kindVersion:  {autonomous: true, carriesOwnerLang: true},
	kindNotice:   {autonomous: true, carriesOwnerLang: true},
	kindSignal:   {autonomous: true},
	kindTrigger:  {autonomous: true, carriesOwnerLang: true},
}

const mainSession = "main"

func normalizeSession(s string) string {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return trimmed
	}
	return mainSession
}

func ownerTopicSession(ch, addr string) string { return "topic:" + ch + ":" + addr }
func groupSession(ch, addr string) string      { return "group:" + ch + ":" + addr }
func dmSession(ch, sender string) string       { return "dm:" + ch + ":" + sender }

// inputData is the data of an input.received.
type inputData struct {
	Kind          kind   `json:"kind"`
	Session       string `json:"session,omitempty"`
	Channel       string `json:"channel"`
	Address       string `json:"address"`
	ParentAddress string `json:"parent_address,omitempty"`
	User          string `json:"user"`
	Modality      string `json:"modality,omitempty"`
	Node          string `json:"node,omitempty"`
	Connector     string `json:"connector,omitempty"`
	URI           string `json:"uri,omitempty"`
	TriggerID     string `json:"trigger_id,omitempty"`
	TriggerName   string `json:"trigger_name,omitempty"`
	Payload       string `json:"payload,omitempty"`
	// Command is the name of the command of the messenger the message begins with, or of the command of the core an
	// input of the kind command calls; empty for none, and for an input of a journal written before inputs kept it.
	Command string `json:"command,omitempty"`
	// Words are the words of the call of a command of the core, which its turn runs it with.
	Words       []string       `json:"words,omitempty"`
	ApprovalID  string         `json:"approval_id,omitempty"`
	Approved    bool           `json:"approved,omitempty"`
	MessageID   string         `json:"message_id,omitempty"`
	Reply       *replyData     `json:"reply,omitempty"`
	Reaction    *reactionData  `json:"reaction,omitempty"`
	MediaMeta   string         `json:"media_meta,omitempty"`
	SenderID    string         `json:"sender_id,omitempty"`
	SenderName  string         `json:"sender_name,omitempty"`
	ByOwner     bool           `json:"by_owner,omitempty"`
	Addressed   bool           `json:"addressed,omitempty"`
	ChatTitle   string         `json:"chat_title,omitempty"`
	ChatContext string         `json:"chat_context,omitempty"`
	GroupPrompt string         `json:"group_prompt,omitempty"`
	RoomContext []roomLine     `json:"room_context,omitempty"`
	Message     dialog.Message `json:"message"`
}

type roomLine struct {
	SenderName string `json:"sender_name,omitempty"`
	SenderID   string `json:"sender_id,omitempty"`
	MessageID  string `json:"message_id,omitempty"`
	Text       string `json:"text,omitempty"`
	MediaMeta  string `json:"media_meta,omitempty"`
	ByOwner    bool   `json:"by_owner,omitempty"`
}

type replyData struct {
	MessageID     string `json:"message_id,omitempty"`
	Sender        string `json:"sender,omitempty"`
	Text          string `json:"text,omitempty"`
	Quote         string `json:"quote,omitempty"`
	ForwardedFrom string `json:"forwarded_from,omitempty"`
}

type reactionData struct {
	MessageID string `json:"message_id,omitempty"`
	Emoji     string `json:"emoji,omitempty"`
}

func toReplyData(r *channel.ReplyInfo) *replyData {
	if r == nil {
		return nil
	}
	return &replyData{
		MessageID:     r.MessageID,
		Sender:        r.Sender,
		Text:          r.Text,
		Quote:         r.Quote,
		ForwardedFrom: r.ForwardedFrom,
	}
}

func toReactionData(r *channel.ReactionInfo) *reactionData {
	if r == nil {
		return nil
	}
	return &reactionData{
		MessageID: r.MessageID,
		Emoji:     r.Emoji,
	}
}

func (in inputData) sessionKey() string { return normalizeSession(in.Session) }

// joinedData is the data of a turn.joined: the seq of the input.received of the turn that took the message.
type joinedData struct {
	Into int64 `json:"into"`
}

// repliedData is the data of a model.replied.
type repliedData struct {
	Message dialog.Message `json:"message"`
	Usage   dialog.Usage   `json:"usage"`
	Session string         `json:"session"`
	// Engine is the name of the engine that replied, whose runtime alone knows the session; empty in a journal
	// written before replies kept it.
	Engine      string `json:"engine"`
	Level       string `json:"level,omitempty"`
	Modality    string `json:"modality,omitempty"`
	Interrupted bool   `json:"interrupted,omitempty"`
	DurationMs  int64  `json:"duration_ms,omitempty"`
}

// compactedData is the data of a context.compacted: the summary of the turns up to the one whose input.received has
// the seq Through, and the usage of the summarising call.
type compactedData struct {
	Summary string       `json:"summary"`
	Through int64        `json:"through"`
	Usage   dialog.Usage `json:"usage"`
}

// finishedData is the data of a turn.finished; Error is empty when the model answered.
type finishedData struct {
	Error string `json:"error,omitempty"`
}

// sendFailedData is the data of a send.failed: the error of the send, and whether the platform refused the message
// for good; a message not refused did not arrive.
type sendFailedData struct {
	Error   string `json:"error"`
	Refused bool   `json:"refused,omitempty"`
}

// noData is the data of a turn.started, an answer.part, an answer.delivered and an answer.withheld: nothing.
type noData struct{}

// approvalRequestedData is the data of an approval.requested event: the pending call and where its card is shown.
type approvalRequestedData struct {
	ID          string          `json:"id"`
	Tool        string          `json:"tool"`
	Description string          `json:"description"`
	Arguments   json.RawMessage `json:"arguments"`
	Channel     string          `json:"channel"`
	Address     string          `json:"address"`
}

// approvalShownData is the data of an approval.shown event.
type approvalShownData struct {
	ID        string `json:"id"`
	MessageID string `json:"message_id"`
}

// decision is how an approval was decided, as an approval.decided keeps it.
type decision string

// The decisions of an approval: by the owner's press, left unanswered by the owner's next message, or closed because
// its card could not be shown.
const (
	approved   decision = "approved"
	rejected   decision = "rejected"
	unanswered decision = "unanswered"
	unshown    decision = "unshown"
)

// approvalDecidedData is the data of an approval.decided event; Error is why the card of an unshown one could not be
// shown.
type approvalDecidedData struct {
	ID     string   `json:"id"`
	Status decision `json:"status"`
	Error  string   `json:"error,omitempty"`
}

// toolStartedData is the data of a tool.started event.
type toolStartedData struct {
	ID string `json:"id"`
}

// toolExecutedData is the data of a tool.executed event: the outcome of the approved call of the approval ID, whose
// tool and arguments its approval.requested holds.
type toolExecutedData struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	IsError bool   `json:"is_error"`
}

// faultNotedData is the data of a fault.noted event: the action of the core that failed and its error.
type faultNotedData struct {
	Action string `json:"action"`
	Error  string `json:"error"`
}

// awaitedData is the data of an engine.awaited event; Error is empty when the notice was sent.
type awaitedData struct {
	Error string `json:"error,omitempty"`
}

// event is a type of event whose data is a T: an event is written and folded with the data of its type only.
type event[T any] string

// record is an event of a turn before it is marshalled: its type and its data, and the turn when it is another than the
// one it is appended with.
type record struct {
	eventType string
	data      func() ([]byte, error)
	turn      int64
}

// in returns the record as an event of the turn.
func (r record) in(turn int64) record {
	r.turn = turn
	return r
}

// of returns the record of an event of the type e with its data.
func (e event[T]) of(data T) record {
	return record{eventType: string(e), data: func() ([]byte, error) { return json.Marshal(data) }}
}

// handler is the handler of the events of one type of an open turn.
type handler struct {
	eventType string
	handle    func(*state, *turn, journal.Event) error
}

// on returns the handler of the events of the type e of an open turn: it decodes the data and has handle take it.
func on[T any](e event[T], handle func(*state, *turn, T) error) handler {
	return handler{string(e), func(s *state, t *turn, ev journal.Event) error {
		var d T
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return err
		}
		return handle(s, t, d)
	}}
}

// turn is what the journal says about one open turn: one whose answer is not delivered or withheld yet, or one of
// whose requested approvals is not shown yet.
type turn struct {
	seq            int64
	origin         string
	input          inputData
	started        bool
	talkGenAtStart uint64
	messages       []dialog.Message
	// answer is the text of the model's message once it replied.
	answer string
	// failure is the cause of a failed turn.
	failure  string
	finished bool
	// parts is the count of the messages of its answer that were sent and have a later one.
	parts    int
	answered bool
	// owed are the approvals it requested whose cards are not shown yet, in order.
	owed []*openApproval
	// requestedApproval records whether this turn requested at least one approval card.
	requestedApproval bool
	// ownerJoined records whether a live owner message joined this turn while it was running.
	ownerJoined bool
	// decided is the approval the press of a turn of an approval decided, as status; nil before.
	decided *openApproval
	status  decision
	// called is whether its approved call was started.
	called   bool
	executed *toolExecutedData
	// awaited is whether the owner has already been notified in this turn that the engine is down.
	awaited bool
}

func (t *turn) sessionKey() string { return t.input.sessionKey() }

func (t *turn) isOwnerSession() bool {
	s := t.sessionKey()
	return s == mainSession || strings.HasPrefix(s, "topic:") || strings.HasPrefix(s, "trigger:")
}

func (t *turn) isGroupChat() bool {
	return strings.HasPrefix(t.sessionKey(), "group:")
}

func (t *turn) isOwnerTurn() bool {
	return t.isOwnerSession() || t.input.ByOwner || t.input.Kind == kindTrigger || t.input.Kind == kindApproval
}

// openApproval holds a pending approval folded from approval.requested until it is decided.
type openApproval struct {
	approvalRequestedData
	messageID   string
	session     string
	turnChannel string
	turnAddress string
}

// text is what the owner is sent once the turn has finished, and whether anything is sent: the failure of a failed
// turn, and otherwise what is seen of the model's answer. A turn that ended without a step, of a command or of a press
// on an approval no longer pending, has no answer, and nothing is sent of it.
func (t *turn) text() (string, bool) {
	if t.failure != "" {
		return channel.Plain("Turn failed: " + t.failure), true
	}
	return visible(t.answer, false)
}

const (
	talkerKeepTurns       = 30
	maxTalkerTurns        = 100
	interruptedSpeechMark = " [interrupted mid-speech]"
)

type talkerTurn struct {
	turn int64
	msgs []dialog.Message
}

type thread struct {
	// context holds the user message of every started turn as the model sees it, the model message of every
	// model.replied and, for a failed turn, the core's note of the failure as a user message, of the turns the
	// summary does not reach.
	context []entry
	// summary is the summary of the latest context.compacted.
	summary string
	// summaryThrough is the turn seq of the latest context.compacted.
	summaryThrough int64
	// session is the engine session of the latest model.replied after the latest context.compacted and the latest
	// failed turn, when the engine the core runs is the one that replied: a session is a name in the runtime of the
	// engine that issued it, and no other engine is asked for it.
	session string
	// silent holds turn seqs of autonomous turns that ended with answer.withheld and no approval request.
	silent map[int64]bool
}

// state is the view of the journal the runner works from.
type state struct {
	// engine is the name of the engine the core runs.
	engine string
	// system is the boot-sealed compiled system text for Default and compaction calls.
	system string
	// ownerLanguage is the owner's stored IETF language tag folded for pre-conversation core turns.
	ownerLanguage string
	// ownerSpoke reports whether the journal holds at least one main owner message or talk turn.
	ownerSpoke bool
	// last is the seq of the last event read.
	last int64
	// open holds the turns without answer.delivered or answer.withheld, or with a requested approval not shown, in
	// seq order.
	open []*turn
	// threads partitions context, summary, runtime engine session, and silent tracking by session key.
	threads map[string]*thread
	// turnSession maps every seen turn seq to its normalized session key.
	turnSession map[int64]string
	// talkGen increments whenever a main cheap/talk turn commits, invalidating in-flight Default engine sessions.
	talkGen uint64
	// versions are the versions of the input.received of the kind version, in order: the ones greeted.
	versions []string
	// approvals holds the still-undecided approval requests in journal order.
	approvals []*openApproval
	// untold is the seq of the latest main turn with a failure after which no model call was started; zero for none.
	untold int64
	// again is whether that turn was itself started by a failure.
	again     bool
	nodeLabel func(string) string
	// talkerTurns holds all uncompacted main interactive turns (up to maxTalkerTurns) and at least talkerKeepTurns across compactions.
	talkerTurns []talkerTurn
}

func (s *state) thread(session string) *thread {
	key := normalizeSession(session)
	if s.threads == nil {
		s.threads = make(map[string]*thread)
	}
	th := s.threads[key]
	if th == nil {
		th = &thread{}
		s.threads[key] = th
	}
	return th
}

func (s *state) mainThread() *thread {
	return s.thread(mainSession)
}

// next returns the first open turn; nil for none.
func (s *state) next() *turn {
	if len(s.open) == 0 {
		return nil
	}
	return s.open[0]
}

// lastGreeted returns the last version greeted; empty for none.
func (s *state) lastGreeted() string {
	if len(s.versions) == 0 {
		return ""
	}
	return s.versions[len(s.versions)-1]
}

// greeted reports whether the version was greeted.
func (s *state) greeted(version string) bool { return slices.Contains(s.versions, version) }

// pending returns the still-undecided approvals in journal order.
func (s *state) pending() []*openApproval { return slices.Clone(s.approvals) }

// approval returns the still-undecided approval of the id; nil for none.
func (s *state) approval(id string) *openApproval {
	for _, ap := range s.approvals {
		if ap.ID == id {
			return ap
		}
	}
	return nil
}

// turn returns the open turn whose input.received has the seq.
func (s *state) turn(seq int64) *turn {
	for _, t := range s.open {
		if t.seq == seq {
			return t
		}
	}
	return nil
}

// fold applies the events, read in order, to the state.
func (s *state) fold(events []journal.Event) error {
	for _, e := range events {
		if err := s.apply(e); err != nil {
			return fmt.Errorf("event %d: %w", e.Seq, err)
		}
		s.last = e.Seq
	}
	return nil
}

func (s *state) apply(e journal.Event) error {
	switch e.Type {
	case string(inputReceived):
		return s.received(e)
	case ownerGreeted, commandReceived, commandEnded:
		return nil
	}
	t := s.turn(e.Turn)
	if t == nil {
		if e.Type == string(contextCompacted) {
			var d compactedData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				return fmt.Errorf("%s: %w", e.Type, err)
			}
			return s.compact(nil, d)
		}
		return fmt.Errorf("turn %d is not open", e.Turn)
	}
	i := slices.IndexFunc(turnEvents, func(h handler) bool { return h.eventType == e.Type })
	if i < 0 {
		return fmt.Errorf("unknown event type %q", e.Type)
	}
	if err := turnEvents[i].handle(s, t, e); err != nil {
		return fmt.Errorf("%s: %w", e.Type, err)
	}
	return nil
}

// turnEvents are the handlers of the events of an open turn, one for each type.
var turnEvents = []handler{ //nolint:gochecknoglobals // the table of the fold: a slice cannot be a constant.
	on(turnStarted, (*state).start),
	on(turnJoined, (*state).joined),
	on(contextCompacted, (*state).compact),
	on(modelReplied, (*state).reply),
	on(turnFinished, (*state).finish),
	on(answerPart, (*state).part),
	on(sendFailed, (*state).failed),
	on(answerUndelivered, (*state).refused),
	on(answerDelivered, (*state).answered),
	on(answerWithheld, (*state).withheld),
	on(approvalRequested, (*state).requested),
	on(approvalShown, (*state).cardShown),
	on(approvalDecided, (*state).decided),
	on(toolStarted, (*state).called),
	on(toolExecuted, (*state).executed),
	on(faultNoted, (*state).noted),
	on(engineAwaited, (*state).awaited),
}

// opened returns the turn the input.received e opens.
func opened(e journal.Event) (*turn, error) {
	t := &turn{seq: e.Seq, origin: e.Origin}
	if err := json.Unmarshal(e.Data, &t.input); err != nil {
		return nil, err
	}
	if _, ok := kinds[t.input.Kind]; !ok {
		return nil, fmt.Errorf("unknown input kind %q", t.input.Kind)
	}
	return t, nil
}

// received opens the turn of the input.received e; the version of an input of a version is greeted.
func (s *state) received(e journal.Event) error {
	t, err := opened(e)
	if err != nil {
		return err
	}
	if s.turnSession == nil {
		s.turnSession = make(map[int64]string)
	}
	s.turnSession[t.seq] = t.sessionKey()
	if t.input.Kind == kindVersion {
		s.versions = append(s.versions, strings.TrimPrefix(e.Origin, versionOrigin))
	}
	if kinds[t.input.Kind].ownerSpoke && t.sessionKey() == mainSession {
		s.ownerSpoke = true
	}
	s.open = append(s.open, t)
	return nil
}

func (s *state) fallbackLanguage(session string) string {
	norm := normalizeSession(session)
	if strings.HasPrefix(norm, "trigger:") {
		return s.ownerLanguage
	}
	if norm != mainSession || s.ownerSpoke || s.mainThread().summary != "" {
		return ""
	}
	return s.ownerLanguage
}

func (s *state) clearUntold(session string) {
	if normalizeSession(session) == mainSession {
		s.untold, s.again = 0, false
	}
}

// start records the turn.started of the turn t and buffers its message on t until reply or failure; a press on
// an approval no longer open puts nothing, and neither does a command of the core, of which the model is given
// nothing.
func (s *state) start(t *turn, _ noData) error {
	t.started = true
	t.talkGenAtStart = s.talkGen
	session := t.sessionKey()
	switch spec := kinds[t.input.Kind]; {
	case spec.coreCommand:
	case spec.preparesApproval:
		if t.decided != nil {
			t.messages = []dialog.Message{t.approvalNotice()}
			s.clearUntold(session)
		}
	default:
		t.messages = []dialog.Message{t.messageSeen(s.nodeLabel, s.fallbackLanguage(session))}
		s.clearUntold(session)
	}
	return nil
}

// joined records the turn.joined of the turn t: its message, as the model sees it, is buffered onto the turn
// that took it, whose answer answers it, and nothing is owed of t.
func (s *state) joined(t *turn, d joinedData) error {
	target := s.turn(d.Into)
	if target == nil {
		return fmt.Errorf("turn %d, which it joined, is not open", d.Into)
	}
	if kinds[t.input.Kind].ownerSpoke && target.sessionKey() == mainSession {
		target.ownerJoined = true
	}
	target.messages = append(target.messages, t.messageSeen(s.nodeLabel, s.fallbackLanguage(t.sessionKey())))
	return s.answered(t, noData{})
}

// part records the answer.part of the turn t.
func (*state) part(t *turn, _ noData) error {
	t.parts++
	return nil
}

// failed records the send.failed of the turn t, which closes it as an answer does, and tells the model how many
// messages of what the turn sent, its answer or the text of its failure, arrived, how the send of the next failed and
// why.
func (s *state) failed(t *turn, d sendFailedData) error {
	how := "the next did not arrive and may or may not have been posted: "
	if d.Refused {
		how = "the platform refused the next for good: "
	}
	s.fault(t, said.Text{
		said.Ours(fmt.Sprintf("[send failed: %d of the messages of the answer above, or of the text sent instead of one, reached the owner; %s", t.parts, how)),
		said.Theirs(d.Error), said.Ours("]"),
	})
	return s.answered(t, noData{})
}

// refused records the answer.undelivered of the turn t as the send.failed of a refused message that it is.
func (s *state) refused(t *turn, d sendFailedData) error {
	d.Refused = true
	return s.failed(t, d)
}

// tell puts the notice, framed, into the context of the turn's thread as a user message, where the fold stands: before
// the message of a turn not started yet, and otherwise after the turn's assistant message, so that the next model call
// gives it to the engine session as it gives every message after the last assistant one.
func (s *state) tell(t *turn, notice said.Text) {
	th := s.thread(t.sessionKey())
	th.context = append(th.context, entry{turn: t.seq, message: dialog.TextMessage(dialog.User, notice.Framed())})
}

// fault gives the model the failure of an action of the turn t: the one place a failure enters the context.
func (s *state) fault(t *turn, notice said.Text) {
	s.tell(t, notice)
	if t.sessionKey() == mainSession {
		s.untold, s.again = t.seq, strings.HasPrefix(t.origin, failureOrigin)
	}
}

// noted records the fault.noted of the turn t and tells the model what failed.
func (s *state) noted(t *turn, d faultNotedData) error {
	s.fault(t, said.Text{
		said.Ours("[failed: " + d.Action + ": "),
		said.Theirs(d.Error),
		said.Ours("]"),
	})
	return nil
}

// answered records the answer.delivered of the turn t.
func (s *state) answered(t *turn, _ noData) error {
	t.answered = true
	s.closeIfComplete(t)
	return nil
}

// withheld records the answer.withheld of the turn t and marks silent autonomous turns for keepTurns hygiene.
func (s *state) withheld(t *turn, _ noData) error {
	if kinds[t.input.Kind].autonomous && !t.requestedApproval && !t.ownerJoined {
		th := s.thread(t.sessionKey())
		if th.silent == nil {
			th.silent = make(map[int64]bool)
		}
		th.silent[t.seq] = true
	}
	return s.answered(t, noData{})
}

// closeIfComplete closes the turn t once its answer is delivered or withheld and every approval it requested is
// shown.
func (s *state) closeIfComplete(t *turn) {
	if !t.answered || len(t.owed) > 0 {
		return
	}
	s.open = slices.DeleteFunc(s.open, func(o *turn) bool { return o == t })
}

// finish records the turn.finished of the turn t. A started turn that failed tells the model, in the core's words and
// not as a message of the assistant, that it produced no answer, why, and what the core sends the owner in its place,
// so that the model neither takes the failure for an answer of its own that was not delivered nor answers the turn's
// message in a later turn; and a failed turn ends the engine session, which may hold that message unanswered, so that
// the next call builds one from the context.
func (s *state) finish(t *turn, d finishedData) error {
	t.failure, t.finished = d.Error, true
	if t.failure == "" {
		return nil
	}
	th := s.thread(t.sessionKey())
	th.session = ""
	if t.started {
		for _, m := range t.messages {
			th.context = append(th.context, entry{turn: t.seq, message: m})
		}
		t.messages = nil
		told, _ := t.text()
		s.tell(t, said.Text{
			said.Ours("[the turn of the message above failed before it produced an answer: "), said.Theirs(t.failure),
			said.Ours(". The core sends the owner "), said.Theirs(told), said.Ours(" instead of an answer; no answer is owed for that message]"),
		})
	}
	return nil
}

// compact replaces the turns a context.compacted summarises by its summary, and starts a new engine session.
func (s *state) compact(t *turn, d compactedData) error {
	session := mainSession
	if t != nil {
		session = t.sessionKey()
	} else if mapped, ok := s.turnSession[d.Through]; ok {
		session = mapped
	}
	th := s.thread(session)
	th.summary, th.summaryThrough, th.session = d.Summary, max(th.summaryThrough, d.Through), ""
	lastIdx := -1
	for i, c := range th.context {
		if c.turn == d.Through {
			lastIdx = i
		}
	}
	if lastIdx >= 0 {
		th.context = slices.Clone(th.context[lastIdx+1:])
	}
	for seq := range th.silent {
		if seq <= d.Through {
			delete(th.silent, seq)
		}
	}
	if session == mainSession {
		s.trimTalkerTurns()
	}
	return nil
}

// reply records the model.replied of the turn t: atomically flushes t.messages and d.Message into the thread's context
// in completion order, and updates the thread's engine session (invalidated whenever a main cheap/talk turn commits).
func (s *state) reply(t *turn, d repliedData) error {
	t.answer = d.Message.Text()
	session := t.sessionKey()
	if s.shouldRecordTalkerTurn(t, d) {
		if msgs := buildTurnTalkerMsgs(t.messages, d.Message, d.Interrupted); len(msgs) > 0 {
			s.appendTalkerTurn(t.seq, msgs)
		}
	}
	th := s.thread(session)
	for _, m := range t.messages {
		th.context = append(th.context, entry{turn: t.seq, message: m})
	}
	t.messages = nil
	th.context = append(th.context, entry{turn: t.seq, message: d.Message})
	if d.Level == "cheap" || t.input.Kind == kindTalk {
		if session == mainSession {
			s.talkGen++
		}
		th.session = ""
		return nil
	}
	th.session = ""
	if d.Engine == s.engine && (session != mainSession || t.talkGenAtStart == s.talkGen) {
		th.session = d.Session
	}
	return nil
}

func (s *state) shouldRecordTalkerTurn(t *turn, d repliedData) bool {
	if t.sessionKey() != mainSession || t.input.Kind == kindSignal || t.input.Kind == kindTrigger {
		return false
	}
	if kinds[t.input.Kind].autonomous {
		_, hasVisible := visible(d.Message.Text(), false)
		return hasVisible
	}
	return true
}

func (s *state) appendTalkerTurn(turnSeq int64, msgs []dialog.Message) {
	s.talkerTurns = append(s.talkerTurns, talkerTurn{turn: turnSeq, msgs: msgs})
	s.trimTalkerTurns()
}

func (s *state) trimTalkerTurns() {
	if len(s.talkerTurns) <= talkerKeepTurns {
		return
	}
	summaryThrough := s.mainThread().summaryThrough
	uncompacted := 0
	for i := len(s.talkerTurns) - 1; i >= 0; i-- {
		if s.talkerTurns[i].turn <= summaryThrough {
			break
		}
		uncompacted++
	}
	keep := min(max(talkerKeepTurns, uncompacted), maxTalkerTurns)
	if len(s.talkerTurns) > keep {
		s.talkerTurns = slices.Clone(s.talkerTurns[len(s.talkerTurns)-keep:])
	}
}

func buildTurnTalkerMsgs(userMsgs []dialog.Message, assistantMsg dialog.Message, interrupted bool) []dialog.Message {
	var out []dialog.Message
	for _, m := range userMsgs {
		if clean, ok := stripToolParts(m); ok {
			out = append(out, clean)
		}
	}
	cleanAssistant, ok := stripAssistantTalkerMsg(assistantMsg, interrupted)
	switch {
	case ok:
		out = append(out, cleanAssistant)
	case len(out) > 0 && assistantMsg.HasToolParts():
		out = append(out, dialog.TextMessage(dialog.Assistant, "[delegated]"))
	default:
		return nil
	}
	return out
}

func stripAssistantTalkerMsg(msg dialog.Message, interrupted bool) (dialog.Message, bool) {
	var parts []dialog.Part
	lastTextIdx := -1
	for _, p := range msg.Parts {
		switch p.Type {
		case dialog.ToolCall, dialog.ToolResponse, dialog.Reasoning:
			continue
		case dialog.Text:
			vis, ok := visible(p.Content, false)
			if !ok {
				continue
			}
			p.Content = vis
			lastTextIdx = len(parts)
			parts = append(parts, p)
		case dialog.Blob:
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return dialog.Message{}, false
	}
	if interrupted && lastTextIdx >= 0 && !strings.HasSuffix(parts[lastTextIdx].Content, interruptedSpeechMark) {
		parts[lastTextIdx].Content += interruptedSpeechMark
	}
	return dialog.Message{Role: msg.Role, Parts: parts}, true
}

func stripToolParts(msg dialog.Message) (dialog.Message, bool) {
	var parts []dialog.Part
	for _, p := range msg.Parts {
		if p.Type == dialog.ToolCall || p.Type == dialog.ToolResponse || p.Type == dialog.Reasoning {
			continue
		}
		if p.Type == dialog.Text && p.Content == "" {
			continue
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return dialog.Message{}, false
	}
	return dialog.Message{Role: msg.Role, Parts: parts}, true
}

// requested records the approval.requested of the turn t.
func (s *state) requested(t *turn, d approvalRequestedData) error {
	ap := &openApproval{
		approvalRequestedData: d,
		session:               t.sessionKey(),
		turnChannel:           t.input.Channel,
		turnAddress:           t.input.Address,
	}
	s.approvals = append(s.approvals, ap)
	t.owed = append(t.owed, ap)
	t.requestedApproval = true
	return nil
}

// cardShown records the approval.shown of the turn t.
func (s *state) cardShown(t *turn, d approvalShownData) error {
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	ap.messageID = d.MessageID
	t.owed = slices.DeleteFunc(t.owed, func(owed *openApproval) bool { return owed == ap })
	s.closeIfComplete(t)
	return nil
}

// decided records the approval.decided of the turn t: an approval left unanswered by the message of t or a card of t
// that could not be shown, both of which the model is told of, or the decision of the press of t.
func (s *state) decided(t *turn, d approvalDecidedData) error {
	ap := s.approval(d.ID)
	if ap == nil {
		return fmt.Errorf("approval %q is not open", d.ID)
	}
	s.approvals = slices.DeleteFunc(s.approvals, func(cur *openApproval) bool { return cur == ap })
	switch d.Status {
	case unanswered:
		s.tell(t, said.Text{said.Ours(fmt.Sprintf("[%s %s (%s): the owner sent a new message without answering the confirmation prompt; the action did not run]", unansweredMark, ap.Tool, string(ap.Arguments)))})
	case unshown:
		s.fault(t, said.Text{
			said.Ours(fmt.Sprintf("[unshown approval for %s (%s): the confirmation prompt could not be shown to the owner: ", ap.Tool, string(ap.Arguments))),
			said.Theirs(d.Error), said.Ours("; the action did not run]"),
		})
		t.owed = slices.DeleteFunc(t.owed, func(owed *openApproval) bool { return owed == ap })
		s.closeIfComplete(t)
	case approved, rejected:
		t.decided, t.status = ap, d.Status
	default:
		return fmt.Errorf("unknown approval status %q", d.Status)
	}
	return nil
}

// called records the tool.started of the turn t.
func (*state) called(t *turn, _ toolStartedData) error {
	t.called = true
	return nil
}

// executed records the tool.executed of the turn t.
func (s *state) executed(t *turn, d toolExecutedData) error {
	t.executed = &d
	return nil
}

// awaited records the engine.awaited of the turn t.
func (*state) awaited(t *turn, _ awaitedData) error {
	t.awaited = true
	return nil
}

// failureOf returns the failure descriptions recorded by e, or nil when e is not a failure.
func failureOf(e journal.Event) []string {
	if fn, ok := failureKinds[e.Type]; ok {
		return fn(e)
	}
	return nil
}

// failureKinds maps each event type that can carry a failure to its extractor.
var failureKinds = map[string]func(journal.Event) []string{ //nolint:gochecknoglobals // lookup table of event failure decoders.
	string(sendFailed):        sendFailure,
	string(answerUndelivered): sendFailure,
	string(faultNoted): func(e journal.Event) []string {
		return decodeFailure(e.Data, func(d faultNotedData) []string {
			if d.Action != "" {
				return labeled(d.Action, d.Error)
			}
			return labeled(e.Type, d.Error)
		})
	},
	string(turnFinished): func(e journal.Event) []string {
		return decodeFailure(e.Data, func(d finishedData) []string {
			if d.Error == "" {
				return nil
			}
			return []string{d.Error}
		})
	},
	string(approvalDecided): func(e journal.Event) []string {
		return decodeFailure(e.Data, func(d approvalDecidedData) []string {
			if d.Status != unshown {
				return nil
			}
			return labeled("approval unshown", d.Error)
		})
	},
	string(toolExecuted): func(e journal.Event) []string {
		return decodeFailure(e.Data, func(d toolExecutedData) []string {
			if !d.IsError {
				return nil
			}
			return labeled("tool error", d.Content)
		})
	},
	string(modelReplied): func(e journal.Event) []string { return replyFailures(e.Data) },
	string(engineAwaited): func(e journal.Event) []string {
		return decodeFailure(e.Data, func(d awaitedData) []string { return labeled(string(engineAwaited), d.Error) })
	},
}

func sendFailure(e journal.Event) []string {
	return decodeFailure(e.Data, func(d sendFailedData) []string { return labeled(e.Type, d.Error) })
}

// decodeFailure unmarshals data into T and passes it to fn, returning nil on invalid JSON.
func decodeFailure[T any](data json.RawMessage, fn func(T) []string) []string {
	var d T
	if json.Unmarshal(data, &d) != nil {
		return nil
	}
	return fn(d)
}

// labeled returns "prefix: detail", or "prefix" when detail is empty.
func labeled(prefix, detail string) []string {
	if detail == "" {
		return []string{prefix}
	}
	return []string{prefix + ": " + detail}
}

// replyFailures returns one failure line for each is_error tool_call_response part of a model.replied event.
func replyFailures(data json.RawMessage) []string {
	var d repliedData
	if json.Unmarshal(data, &d) != nil {
		return nil
	}
	var out []string
	for _, p := range d.Message.Parts {
		if p.Type == dialog.ToolResponse && p.IsError {
			if p.Name != "" {
				out = append(out, p.Name+": "+p.Content)
			} else {
				out = append(out, "tool error: "+p.Content)
			}
		}
	}
	return out
}

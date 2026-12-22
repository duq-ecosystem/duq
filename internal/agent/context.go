package agent

import (
	_ "embed"
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/said"
)

// The marks that precede the text of a message the model is given, the same in the system text that tells the model
// about them: the command of the messenger an owner's message was sent as, an approval it left unanswered, and the
// core's notice.
const (
	commandMark    = "command /"
	unansweredMark = "unanswered approval for"
	noticeMark     = "notice"
)

// systemText is the system text of Duq with the places of the silence marker and the marks.
//
//go:embed system.md
var systemText string

// system returns the system text of Duq, given to the model in every call.
func system() string {
	return fmt.Sprintf(systemText, silence, commandMark, unansweredMark, noticeMark)
}

// compaction is the instruction that has the model summarise the conversation before it.
//
//go:embed compaction.md
var compaction string

// errTurnTooLarge is the failure of a compaction whose oldest turn no request of the engine carries with the summary
// and the instruction.
var errTurnTooLarge = errors.New("the oldest turn of the context is larger than one request of the engine carries")

// entry is a message of the context with the seq of the input.received of its turn.
type entry struct {
	turn    int64
	message dialog.Message
}

// messageSeen returns the message of a turn of a message, a version or a notice as the model sees it: preceded by the
// notice of every approval it left unanswered, by the mark of its command, and by the mark of a notice.
func (t *turn) messageSeen() dialog.Message {
	if len(t.unanswered) == 0 && t.input.Command == "" && t.input.Kind != kindNotice {
		return t.input.Message
	}
	var b strings.Builder
	for _, ap := range t.unanswered {
		fmt.Fprintf(&b, "[%s %s (%s): the owner sent a new message without answering the confirmation prompt; the action did not run]\n", unansweredMark, ap.Tool, string(ap.Arguments))
	}
	if t.input.Command != "" {
		fmt.Fprintf(&b, "[%s%s]\n", commandMark, t.input.Command)
	}
	if t.input.Kind == kindNotice {
		fmt.Fprintf(&b, "[%s]\n", noticeMark)
	}
	b.WriteString(t.input.Message.Text())
	return dialog.TextMessage(t.input.Message.Role, b.String())
}

// approvalNotice returns the message of a turn of an approval as the model sees it: the notice of its decision and,
// of an approved call, its outcome, the tool's words quoted, or that it was cut off when it was started and has no
// outcome.
func (t *turn) approvalNotice() dialog.Message {
	d := t.decided
	if t.status == rejected {
		return dialog.TextMessage(dialog.User, fmt.Sprintf("[rejected tool %s (%s): the owner declined this action]", d.Tool, string(d.Arguments)))
	}
	outcome, content := "interrupted", said.Ours("The core stopped while this call ran and its outcome was not recorded: the action may have run or not. It was not run again.")
	if e := t.executed; e != nil {
		outcome, content = "executed", said.Theirs(e.Content)
		if e.IsError {
			outcome = "error"
		}
	}
	return dialog.TextMessage(dialog.User, said.Text{said.Ours(fmt.Sprintf("[approved tool %s (%s): %s]\n", d.Tool, string(d.Arguments), outcome)), content}.Framed())
}

// messages returns the messages of the context of the turns up to the one whose input.received has the seq through.
func (s *state) messages(through int64) []dialog.Message {
	var out []dialog.Message
	for _, e := range s.context {
		if e.turn <= through {
			out = append(out, e.message)
		}
	}
	return out
}

// request returns the model call of the turn seq: the system text, the summary, the context up to the turn and the
// engine session.
func (s *state) request(seq int64) engine.Request {
	return engine.Request{System: system(), Summary: summary(s.summary), Messages: s.messages(seq), Session: s.session}
}

// summarising returns the call that has the model summarise the turns of the context that started before the turn
// current but the latest keep of them, or all of them when that leaves none, and the seq of the latest turn it
// summarises: of those turns, the oldest that one request of the engine carries with the instruction, as fits tells.
// A context without a turn before current has nothing to summarise, and one whose oldest turn no request carries
// cannot be summarised: summarising fails.
func (s *state) summarising(current int64, keep int, fits func(engine.Request) bool) (engine.Request, int64, error) {
	var turns []int64
	for _, e := range s.context {
		if e.turn < current && (len(turns) == 0 || turns[len(turns)-1] != e.turn) {
			turns = append(turns, e.turn)
		}
	}
	if len(turns) == 0 {
		return engine.Request{}, 0, fmt.Errorf("the context holds no turn before turn %d to summarise", current)
	}
	if len(turns) > keep {
		turns = turns[:len(turns)-keep]
	}
	for _, through := range slices.Backward(turns) {
		messages := append(s.messages(through), dialog.TextMessage(dialog.User, compaction))
		if req := (engine.Request{System: system(), Summary: summary(s.summary), Messages: messages}); fits(req) {
			return req, through, nil
		}
	}
	return engine.Request{}, 0, errTurnTooLarge
}

// summary returns the block of the conversation's summary given to the model before the messages, the summary escaped
// so that no text of it closes the block; empty for none.
func summary(text string) string {
	if text == "" {
		return ""
	}
	return "<conversation_summary>\n" + html.EscapeString(text) + "\n</conversation_summary>"
}

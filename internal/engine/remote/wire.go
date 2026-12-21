package remote

import (
	"encoding/json"
	"errors"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	enginev1 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v1"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// failureError is the error of a call the served engine failed: its text, and the port's error it is.
type failureError struct {
	text  string
	named error
}

func (f failureError) Error() string { return f.text }

func (f failureError) Unwrap() error { return f.named }

// kinds is the port's error each kind of failure names, in the order kindOf tries them.
func kinds() []struct {
	kind  enginev1.FailureKind
	named error
} {
	return []struct {
		kind  enginev1.FailureKind
		named error
	}{
		{enginev1.FailureKind_FAILURE_KIND_SIGNED_OUT, engine.ErrSignedOut},
		{enginev1.FailureKind_FAILURE_KIND_NO_TEXT, engine.ErrNoText},
		{enginev1.FailureKind_FAILURE_KIND_CUT_OFF, engine.ErrCutOff},
		{enginev1.FailureKind_FAILURE_KIND_REFUSED, engine.ErrRefused},
		{enginev1.FailureKind_FAILURE_KIND_TIMEOUT, engine.ErrTimeout},
		{enginev1.FailureKind_FAILURE_KIND_NO_USAGE, engine.ErrNoUsage},
		{enginev1.FailureKind_FAILURE_KIND_TOOL_REJECTED, engine.ErrToolRejected},
		{enginev1.FailureKind_FAILURE_KIND_CLOSED, engine.ErrClosed},
	}
}

// kindOf returns the kind of the port's error that err is, or FAILURE_KIND_OTHER.
func kindOf(err error) enginev1.FailureKind {
	for _, k := range kinds() {
		if errors.Is(err, k.named) {
			return k.kind
		}
	}
	return enginev1.FailureKind_FAILURE_KIND_OTHER
}

// named returns the port's error of kind, or nil for a kind that names none.
func named(kind enginev1.FailureKind) error {
	for _, k := range kinds() {
		if k.kind == kind {
			return k.named
		}
	}
	return nil
}

func toMessages(ms []dialog.Message) []*enginev1.Message {
	out := make([]*enginev1.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, toMessage(m))
	}
	return out
}

func toMessage(m dialog.Message) *enginev1.Message {
	parts := make([]*enginev1.Part, 0, len(m.Parts))
	for _, p := range m.Parts {
		parts = append(parts, &enginev1.Part{
			Type:      string(p.Type),
			Content:   p.Content,
			Id:        p.ID,
			Name:      p.Name,
			Arguments: p.Arguments,
			IsError:   p.IsError,
		})
	}
	return &enginev1.Message{Role: string(m.Role), Parts: parts}
}

func fromMessages(ms []*enginev1.Message) []dialog.Message {
	out := make([]dialog.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, fromMessage(m))
	}
	return out
}

func fromMessage(m *enginev1.Message) dialog.Message {
	parts := make([]dialog.Part, 0, len(m.GetParts()))
	for _, p := range m.GetParts() {
		parts = append(parts, dialog.Part{
			Type:      dialog.PartType(p.GetType()),
			Content:   p.GetContent(),
			ID:        p.GetId(),
			Name:      p.GetName(),
			Arguments: json.RawMessage(p.GetArguments()),
			IsError:   p.GetIsError(),
		})
	}
	return dialog.Message{Role: dialog.Role(m.GetRole()), Parts: parts}
}

func toReply(reply engine.Reply) *enginev1.Reply {
	return &enginev1.Reply{
		Message: toMessage(reply.Message),
		Usage: &enginev1.Usage{
			InputTokens:          reply.Usage.InputTokens,
			OutputTokens:         reply.Usage.OutputTokens,
			CacheReadInputTokens: reply.Usage.CacheReadInputTokens,
		},
		Session: reply.Session,
	}
}

func fromReply(r *enginev1.Reply) engine.Reply {
	return engine.Reply{
		Message: fromMessage(r.GetMessage()),
		Usage:   fromUsage(r.GetUsage()),
		Session: r.GetSession(),
	}
}

func toTools(ts []tools.Tool) []*enginev1.Tool {
	out := make([]*enginev1.Tool, 0, len(ts))
	for _, t := range ts {
		out = append(out, &enginev1.Tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return out
}

func fromTools(ts []*enginev1.Tool) []tools.Tool {
	out := make([]tools.Tool, 0, len(ts))
	for _, t := range ts {
		out = append(out, tools.Tool{
			Name:        t.GetName(),
			Description: t.GetDescription(),
			InputSchema: json.RawMessage(t.GetInputSchema()),
		})
	}
	return out
}

func fromUsage(u *enginev1.Usage) dialog.Usage {
	return dialog.Usage{
		InputTokens:          u.GetInputTokens(),
		OutputTokens:         u.GetOutputTokens(),
		CacheReadInputTokens: u.GetCacheReadInputTokens(),
	}
}

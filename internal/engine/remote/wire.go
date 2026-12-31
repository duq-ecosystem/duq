package remote

import (
	"encoding/json"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	enginev2 "github.com/duq-ecosystem/duq/internal/gen/duq/engine/v2"
	"github.com/duq-ecosystem/duq/internal/tools"
)

func toMessages(ms []dialog.Message) []*enginev2.Message {
	out := make([]*enginev2.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, toMessage(m))
	}
	return out
}

func toMessage(m dialog.Message) *enginev2.Message {
	parts := make([]*enginev2.Part, 0, len(m.Parts))
	for _, p := range m.Parts {
		parts = append(parts, &enginev2.Part{
			Type:      string(p.Type),
			Content:   p.Content,
			Id:        p.ID,
			Name:      p.Name,
			Arguments: p.Arguments,
			IsError:   p.IsError,
			MimeType:  p.MimeType,
			Data:      p.Data,
		})
	}
	return &enginev2.Message{Role: string(m.Role), Parts: parts}
}

func fromMessages(ms []*enginev2.Message) []dialog.Message {
	out := make([]dialog.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, fromMessage(m))
	}
	return out
}

func fromMessage(m *enginev2.Message) dialog.Message {
	parts := make([]dialog.Part, 0, len(m.GetParts()))
	for _, p := range m.GetParts() {
		parts = append(parts, dialog.Part{
			Type:      dialog.PartType(p.GetType()),
			Content:   p.GetContent(),
			ID:        p.GetId(),
			Name:      p.GetName(),
			Arguments: json.RawMessage(p.GetArguments()),
			IsError:   p.GetIsError(),
			MimeType:  p.GetMimeType(),
			Data:      p.GetData(),
		})
	}
	return dialog.Message{Role: dialog.Role(m.GetRole()), Parts: parts}
}

func toUsage(u dialog.Usage) *enginev2.Usage {
	return &enginev2.Usage{
		InputTokens:              u.InputTokens,
		OutputTokens:             u.OutputTokens,
		CacheReadInputTokens:     u.CacheReadInputTokens,
		CacheCreationInputTokens: u.CacheCreationInputTokens,
		ReasoningOutputTokens:    u.ReasoningOutputTokens,
		UsageState:               u.UsageState,
	}
}

func fromUsage(u *enginev2.Usage) dialog.Usage {
	if u == nil {
		return dialog.Usage{UsageState: dialog.UsageUnavailable}
	}
	return dialog.Usage{
		InputTokens:              u.GetInputTokens(),
		OutputTokens:             u.GetOutputTokens(),
		CacheReadInputTokens:     u.GetCacheReadInputTokens(),
		CacheCreationInputTokens: u.GetCacheCreationInputTokens(),
		ReasoningOutputTokens:    u.GetReasoningOutputTokens(),
		UsageState:               u.GetUsageState(),
	}
}

func toReply(reply engine.Reply) *enginev2.Reply {
	return &enginev2.Reply{
		Message: toMessage(reply.Message),
		Usage:   toUsage(reply.Usage),
		Session: reply.Session,
		Joined:  int32(reply.Joined), //nolint:gosec // G115: a step reads no more messages than a person writes while it runs.
	}
}

func fromReply(r *enginev2.Reply) engine.Reply {
	return engine.Reply{
		Message: fromMessage(r.GetMessage()),
		Usage:   fromUsage(r.GetUsage()),
		Session: r.GetSession(),
		Joined:  int(r.GetJoined()),
	}
}

func toTools(ts []tools.Tool) []*enginev2.Tool {
	out := make([]*enginev2.Tool, 0, len(ts))
	for _, t := range ts {
		out = append(out, &enginev2.Tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
		})
	}
	return out
}

func fromTools(ts []*enginev2.Tool) []tools.Tool {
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

func toToolBlobs(bs []tools.Blob) []*enginev2.ToolBlob {
	if len(bs) == 0 {
		return nil
	}
	out := make([]*enginev2.ToolBlob, 0, len(bs))
	for _, b := range bs {
		out = append(out, &enginev2.ToolBlob{
			Name:     b.Name,
			MimeType: b.MimeType,
			Data:     b.Data,
		})
	}
	return out
}

func fromToolBlobs(bs []*enginev2.ToolBlob) []tools.Blob {
	if len(bs) == 0 {
		return nil
	}
	out := make([]tools.Blob, 0, len(bs))
	for _, b := range bs {
		out = append(out, tools.Blob{
			Name:     b.GetName(),
			MimeType: b.GetMimeType(),
			Data:     b.GetData(),
		})
	}
	return out
}

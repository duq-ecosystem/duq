// Package tools provides built-in speech tools (voice_synthesize, voice_transcribe, voice_converse, set_reply)
// that pass through approval.Gate with Consequences: false.
package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// WithReplyMode attaches a per-turn callback invoked by set_reply to set the reply modality ("text" or "voice").
func WithReplyMode(ctx context.Context, set func(modality string)) context.Context {
	return speech.WithReplyMode(ctx, set)
}

// List returns the four built-in speech tools (Consequences: false).
func List(s speech.Speech) []tools.Tool {
	return []tools.Tool{
		synthesizeTool(s),
		transcribeTool(s),
		converseTool(s),
		setReplyTool(),
	}
}

func failResult(msg string) (tools.Result, error) {
	return tools.Result{Content: msg, IsError: true}, nil
}

func synthesizeTool(s speech.Speech) tools.Tool {
	return tools.Tool{
		Name:        "voice_synthesize",
		Description: "Synthesize text into speech audio via duq-voice.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"},"format":{"type":"string","enum":["ogg_opus","pcm_s16le"]}},"required":["text"],"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				Text   string `json:"text"`
				Format string `json:"format"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error())
			}
			if args.Format == "" {
				args.Format = "ogg_opus"
			}
			audio, err := s.Synthesize(ctx, args.Text, args.Format)
			if err != nil {
				return failResult(err.Error())
			}
			return tools.Result{Content: fmt.Sprintf("synthesized %d bytes (%s)", len(audio), args.Format)}, nil
		},
	}
}

func transcribeTool(s speech.Speech) tools.Tool {
	return tools.Tool{
		Name:        "voice_transcribe",
		Description: "Transcribe base64-encoded audio into text via duq-voice.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"audio_base64":{"type":"string"},"mime_type":{"type":"string"}},"required":["audio_base64","mime_type"],"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				AudioBase64 string `json:"audio_base64"`
				MimeType    string `json:"mime_type"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error())
			}
			audio, err := base64.StdEncoding.DecodeString(args.AudioBase64)
			if err != nil {
				return failResult(fmt.Sprintf("invalid base64 audio: %v", err))
			}
			text, err := s.Transcribe(ctx, audio, args.MimeType)
			if err != nil {
				return failResult(err.Error())
			}
			return tools.Result{Content: text}, nil
		},
	}
}

func converseTool(s speech.Speech) tools.Tool {
	return tools.Tool{
		Name:        "voice_converse",
		Description: "Initiate a proactive voice conversation on a paired node.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"node":{"type":"string"},"prompt":{"type":"string"}},"required":["node","prompt"],"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				Node   string `json:"node"`
				Prompt string `json:"prompt"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error())
			}
			started, err := s.Converse(ctx, args.Node, args.Prompt)
			if err != nil {
				return failResult(err.Error())
			}
			return tools.Result{Content: fmt.Sprintf("started=%t node=%s", started, args.Node)}, nil
		},
	}
}

func setReplyTool() tools.Tool {
	return tools.Tool{
		Name:        "set_reply",
		Description: "Choose the reply modality for the current turn (text or voice).",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"modality":{"type":"string","enum":["text","voice"]}},"required":["modality"],"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				Modality string `json:"modality"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error())
			}
			if args.Modality != "text" && args.Modality != "voice" {
				return failResult(fmt.Sprintf("unsupported modality %q", args.Modality))
			}
			speech.SetReplyMode(ctx, args.Modality)
			return tools.Result{Content: "reply modality set to " + args.Modality}, nil
		},
	}
}

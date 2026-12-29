// Package tools provides built-in speech tools (voice_synthesize, voice_transcribe, voice_converse, set_reply)
// that pass through approval.Gate with Consequences: false.
package tools

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// WithReplyMode attaches a per-turn callback invoked by set_reply to set the reply modality ("text" or "voice").
func WithReplyMode(ctx context.Context, set func(modality string)) context.Context {
	return speech.WithReplyMode(ctx, set)
}

// List returns the built-in speech tools (Consequences: false).
func List(s speech.Speech) []tools.Tool {
	return []tools.Tool{
		synthesizeTool(s),
		transcribeTool(s),
		converseTool(s),
		callTool(s),
		setReplyTool(),
	}
}

func failResult(msg string) (tools.Result, error) {
	return tools.Result{Content: msg, IsError: true}, nil
}

func synthesizeTool(s speech.Speech) tools.Tool {
	return tools.Tool{
		Name:        "voice_synthesize",
		Description: "Synthesize text (or input_path) into speech audio via duq-voice, optionally saving to output_path or sending to the active channel.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"},"input_path":{"type":"string"},"output_path":{"type":"string"},"format":{"type":"string","enum":["ogg_opus","pcm_s16le"]},"send_to_channel":{"type":"boolean"}},"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			return runSynthesize(ctx, s, raw)
		},
	}
}

func runSynthesize(ctx context.Context, s speech.Speech, raw json.RawMessage) (tools.Result, error) {
	var args struct {
		Text          string `json:"text"`
		InputPath     string `json:"input_path"`
		OutputPath    string `json:"output_path"`
		Format        string `json:"format"`
		SendToChannel bool   `json:"send_to_channel"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return failResult(err.Error())
	}
	text := args.Text
	if text == "" && args.InputPath != "" {
		data, err := os.ReadFile(args.InputPath)
		if err != nil {
			return failResult(err.Error())
		}
		text = string(data)
	}
	if text == "" {
		return failResult("text or input_path is required")
	}
	if args.Format == "" {
		args.Format = "ogg_opus"
	}
	audio, err := s.Synthesize(ctx, text, args.Format)
	if err != nil {
		return failResult(err.Error())
	}
	if args.OutputPath != "" {
		if err := os.WriteFile(args.OutputPath, audio, 0o600); err != nil { //nolint:gosec // user-requested output path.
			return failResult(err.Error())
		}
	}
	if args.SendToChannel {
		if err := speech.SendAudio(ctx, audio); err != nil {
			return failResult(err.Error())
		}
	}
	return tools.Result{Content: fmt.Sprintf("synthesized %d bytes (%s)", len(audio), args.Format)}, nil
}

func transcribeTool(s speech.Speech) tools.Tool {
	return tools.Tool{
		Name:        "voice_transcribe",
		Description: "Transcribe audio from file_path or audio_base64 into text via duq-voice, optionally saving to output_path.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"file_path":{"type":"string"},"audio_base64":{"type":"string"},"mime_type":{"type":"string"},"output_path":{"type":"string"}},"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				FilePath    string `json:"file_path"`
				AudioBase64 string `json:"audio_base64"`
				MimeType    string `json:"mime_type"`
				OutputPath  string `json:"output_path"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error())
			}
			audio, mimeType, errMsg := loadTranscribeAudio(args.FilePath, args.AudioBase64, args.MimeType)
			if errMsg != "" {
				return failResult(errMsg)
			}
			text, err := s.Transcribe(ctx, audio, mimeType)
			if err != nil {
				return failResult(err.Error())
			}
			if args.OutputPath != "" {
				if err := os.WriteFile(args.OutputPath, []byte(text), 0o600); err != nil {
					return failResult(err.Error())
				}
			}
			return tools.Result{Content: text}, nil
		},
	}
}

func loadTranscribeAudio(filePath, audioBase64, mimeType string) ([]byte, string, string) {
	if filePath != "" {
		audio, err := os.ReadFile(filePath) //nolint:gosec // user-requested input audio path.
		if err != nil {
			return nil, "", err.Error()
		}
		if mimeType == "" {
			mimeType = mimeFromExt(filePath)
		}
		return audio, mimeType, ""
	}
	if audioBase64 == "" {
		return nil, "", "file_path or audio_base64 is required"
	}
	audio, err := base64.StdEncoding.DecodeString(audioBase64)
	if err != nil {
		return nil, "", fmt.Sprintf("invalid base64 audio: %v", err)
	}
	if mimeType == "" {
		return nil, "", "mime_type is required with audio_base64"
	}
	return audio, mimeType, ""
}

func mimeFromExt(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a", ".mp4":
		return "audio/mp4"
	case ".webm":
		return "audio/webm"
	case ".flac":
		return "audio/flac"
	case ".pcm", ".raw":
		return "audio/pcm;rate=16000"
	default:
		return "audio/ogg"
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

func callTool(s speech.Speech) tools.Tool {
	return tools.Tool{
		Name:        "voice_call",
		Description: "Ring paired voice node(s) and speak prompt once the owner accepts the call.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"prompt":{"type":"string"},"node":{"type":"string"},"reason":{"type":"string"},"timeout_seconds":{"type":"number","minimum":1}},"required":["prompt"],"additionalProperties":false}`),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args struct {
				Prompt         string  `json:"prompt"`
				Node           string  `json:"node"`
				Reason         string  `json:"reason"`
				TimeoutSeconds float64 `json:"timeout_seconds"`
			}
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error())
			}
			if strings.TrimSpace(args.Prompt) == "" {
				return failResult("prompt is required")
			}
			if args.TimeoutSeconds <= 0 {
				args.TimeoutSeconds = 30
			}
			timeout := time.Duration(args.TimeoutSeconds * float64(time.Second))
			res, err := s.Call(ctx, args.Node, args.Prompt, args.Reason, timeout)
			if err != nil {
				return failResult(err.Error())
			}
			return tools.Result{Content: string(res.Outcome)}, nil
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

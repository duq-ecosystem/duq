// Package speech is the port for speech-to-text, text-to-speech, and proactive node voice conversations (A-4).
package speech

import "context"

// Speech provides speech recognition, synthesis, and proactive node conversations backed by duq-voice (P-7).
type Speech interface {
	// Transcribe converts audio bytes of mimeType into recognized text.
	Transcribe(ctx context.Context, audio []byte, mimeType string) (string, error)
	// Synthesize converts text into audio bytes in the requested format ("ogg_opus" or "pcm_s16le").
	Synthesize(ctx context.Context, text, format string) ([]byte, error)
	// Converse initiates a proactive voice conversation on the named paired node with prompt.
	Converse(ctx context.Context, node, prompt string) (bool, error)
}

type replyModeKey struct{}

// WithReplyMode attaches a per-turn callback invoked by set_reply to choose the reply modality ("text" or "voice").
func WithReplyMode(ctx context.Context, set func(modality string)) context.Context {
	return context.WithValue(ctx, replyModeKey{}, set)
}

// SetReplyMode invokes the per-turn reply modality callback attached to ctx, if any.
func SetReplyMode(ctx context.Context, modality string) {
	if set, ok := ctx.Value(replyModeKey{}).(func(string)); ok && set != nil {
		set(modality)
	}
}

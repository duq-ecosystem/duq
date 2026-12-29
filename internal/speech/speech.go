// Package speech is the port for speech-to-text, text-to-speech, and proactive node voice conversations (A-4).
package speech

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"time"
)

// CallOutcome reports the terminal result of an outgoing VoiceService.Call attempt.
type CallOutcome string

// CallAccepted and the other CallOutcome constants represent the terminal result of an outgoing call.
const (
	CallAccepted CallOutcome = "accepted"
	CallDeclined CallOutcome = "declined"
	CallNoAnswer CallOutcome = "no_answer"
	CallOffline  CallOutcome = "offline"
)

// CallResult reports the outcome of an outgoing Call and which node answered (if any).
type CallResult struct {
	Outcome CallOutcome
	Node    string
}

// Speech provides speech recognition, synthesis, and proactive node conversations backed by duq-voice (P-7).
type Speech interface { //nolint:interfacebloat // VoiceService port covers STT, TTS, converse, call, and owner voiceprint.
	// Transcribe converts audio bytes of mimeType into recognized text.
	Transcribe(ctx context.Context, audio []byte, mimeType string) (string, error)
	// Synthesize converts text into audio bytes in the requested format ("ogg_opus" or "pcm_s16le").
	Synthesize(ctx context.Context, text, format string) ([]byte, error)
	// Converse initiates a proactive voice conversation on the named paired node with prompt.
	Converse(ctx context.Context, node, prompt string) (bool, error)
	// Call rings target voice node(s) and plays prompt once accepted.
	Call(ctx context.Context, node, prompt, reason string, timeout time.Duration) (CallResult, error)
	// ExtractVoiceprint extracts a normalized speaker embedding from audio bytes or the node's latest utterance.
	ExtractVoiceprint(ctx context.Context, audio []byte, mimeType, node string) ([]float32, uint32, error)
	// SetOwnerVoiceprint configures (or clears when empty) the active single-owner speaker voiceprint in duq-voice.
	SetOwnerVoiceprint(ctx context.Context, embedding []float32, threshold float32) (bool, error)
}

// EncodeVoiceprint encodes a float32 speaker embedding as little-endian IEEE-754 bytes.
func EncodeVoiceprint(embedding []float32) []byte {
	if len(embedding) == 0 {
		return nil
	}
	buf := make([]byte, len(embedding)*4)
	for i, v := range embedding {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	return buf
}

// DecodeVoiceprint decodes little-endian IEEE-754 bytes into a float32 speaker embedding.
func DecodeVoiceprint(raw []byte) []float32 {
	if len(raw) == 0 || len(raw)%4 != 0 {
		return nil
	}
	out := make([]float32, len(raw)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return out
}

// BlendVoiceprints averages existing and incoming embeddings when lengths match and L2-normalizes the result.
func BlendVoiceprints(existing, incoming []float32) []float32 {
	if len(incoming) == 0 {
		return nil
	}
	out := slices.Clone(incoming)
	if len(existing) == len(incoming) {
		for i := range out {
			out[i] = (existing[i] + incoming[i]) / 2
		}
	}
	var sumSq float64
	for _, v := range out {
		sumSq += float64(v) * float64(v)
	}
	if sumSq > 0 {
		invNorm := float32(1.0 / math.Sqrt(sumSq))
		for i := range out {
			out[i] *= invNorm
		}
	}
	return out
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

type audioSenderKey struct{}

// WithAudioSender attaches a per-turn callback invoked by voice_synthesize(send_to_channel=true) to send OGG/Opus audio.
func WithAudioSender(ctx context.Context, send func([]byte) error) context.Context {
	return context.WithValue(ctx, audioSenderKey{}, send)
}

// SendAudio invokes the per-turn audio sender attached to ctx.
func SendAudio(ctx context.Context, oggBytes []byte) error {
	send, ok := ctx.Value(audioSenderKey{}).(func([]byte) error)
	if !ok || send == nil {
		return errors.New("speech: no audio sender in context")
	}
	return send(oggBytes)
}

// Package speechtest provides an in-memory speech.Speech test double and contract suite.
package speechtest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/speech"
)

// TranscribeCall records one Transcribe invocation.
type TranscribeCall struct {
	Audio    []byte
	MimeType string
}

// SynthesizeCall records one Synthesize invocation.
type SynthesizeCall struct {
	Text   string
	Format string
}

// ConverseCall records one Converse invocation.
type ConverseCall struct {
	Node   string
	Prompt string
}

// CallRecord records one Call invocation.
type CallRecord struct {
	Node    string
	Prompt  string
	Reason  string
	Timeout time.Duration
}

// ExtractVoiceprintCall records one ExtractVoiceprint invocation.
type ExtractVoiceprintCall struct {
	Audio    []byte
	MimeType string
	Node     string
}

// SetOwnerVoiceprintCall records one SetOwnerVoiceprint invocation.
type SetOwnerVoiceprintCall struct {
	Embedding []float32
	Threshold float32
}

// Memory is an in-memory speech.Speech test double that records all calls.
type Memory struct {
	mu                sync.Mutex
	TranscribeText    string
	TranscribeErr     error
	SynthesizeAudio   []byte
	SynthesizeErr     error
	ConverseStarted   bool
	ConverseErr       error
	CallResult        speech.CallResult
	CallErr           error
	ExtractEmbedding  []float32
	ExtractDurationMs uint32
	ExtractErr        error
	SetVoiceprintErr  error
	Transcribed       []TranscribeCall
	Synthesized       []SynthesizeCall
	Conversed         []ConverseCall
	Called            []CallRecord
	Extracted         []ExtractVoiceprintCall
	SetVoiceprints    []SetOwnerVoiceprintCall
	OwnerVoiceprint   []float32
	OwnerThreshold    float32
}

var _ speech.Speech = (*Memory)(nil)

// New returns a Memory double with default non-error responses.
func New() *Memory {
	return &Memory{
		TranscribeText:    "test transcript",
		SynthesizeAudio:   []byte("OggS"),
		ConverseStarted:   true,
		CallResult:        speech.CallResult{Outcome: speech.CallAccepted, Node: "kitchen"},
		ExtractEmbedding:  []float32{1, 0, 0, 0},
		ExtractDurationMs: 1200,
	}
}

// Transcribe records the call and returns the configured text or error.
func (m *Memory) Transcribe(_ context.Context, audio []byte, mimeType string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Transcribed = append(m.Transcribed, TranscribeCall{
		Audio:    append([]byte(nil), audio...),
		MimeType: mimeType,
	})
	return m.TranscribeText, m.TranscribeErr
}

// Synthesize records the call and returns the configured audio or error.
func (m *Memory) Synthesize(_ context.Context, text, format string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Synthesized = append(m.Synthesized, SynthesizeCall{Text: text, Format: format})
	return append([]byte(nil), m.SynthesizeAudio...), m.SynthesizeErr
}

// Converse records the call and returns the configured started flag or error.
func (m *Memory) Converse(_ context.Context, node, prompt string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Conversed = append(m.Conversed, ConverseCall{Node: node, Prompt: prompt})
	return m.ConverseStarted, m.ConverseErr
}

// Call records the call and returns the configured CallResult or error.
func (m *Memory) Call(_ context.Context, node, prompt, reason string, timeout time.Duration) (speech.CallResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Called = append(m.Called, CallRecord{Node: node, Prompt: prompt, Reason: reason, Timeout: timeout})
	return m.CallResult, m.CallErr
}

// ExtractVoiceprint records the call and returns the configured embedding, duration, or error.
func (m *Memory) ExtractVoiceprint(_ context.Context, audio []byte, mimeType, node string) ([]float32, uint32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Extracted = append(m.Extracted, ExtractVoiceprintCall{
		Audio:    slices.Clone(audio),
		MimeType: mimeType,
		Node:     node,
	})
	return slices.Clone(m.ExtractEmbedding), m.ExtractDurationMs, m.ExtractErr
}

// SetOwnerVoiceprint records the call and updates the active owner voiceprint in memory.
func (m *Memory) SetOwnerVoiceprint(_ context.Context, embedding []float32, threshold float32) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.SetVoiceprints = append(m.SetVoiceprints, SetOwnerVoiceprintCall{
		Embedding: slices.Clone(embedding),
		Threshold: threshold,
	})
	if m.SetVoiceprintErr != nil {
		return false, m.SetVoiceprintErr
	}
	m.OwnerVoiceprint = slices.Clone(embedding)
	m.OwnerThreshold = threshold
	return len(embedding) > 0, nil
}

// Package speechtest provides an in-memory speech.Speech test double and contract suite.
package speechtest

import (
	"context"
	"sync"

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

// Memory is an in-memory speech.Speech test double that records all calls.
type Memory struct {
	mu              sync.Mutex
	TranscribeText  string
	TranscribeErr   error
	SynthesizeAudio []byte
	SynthesizeErr   error
	ConverseStarted bool
	ConverseErr     error
	Transcribed     []TranscribeCall
	Synthesized     []SynthesizeCall
	Conversed       []ConverseCall
}

var _ speech.Speech = (*Memory)(nil)

// New returns a Memory double with default non-error responses.
func New() *Memory {
	return &Memory{
		TranscribeText:  "test transcript",
		SynthesizeAudio: []byte("OggS"),
		ConverseStarted: true,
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

package speechtest

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/speech"
)

// Contract verifies the basic contract of any speech.Speech implementation.
func Contract(t *testing.T, makeSpeech func(t *testing.T) speech.Speech) {
	t.Run("transcribe_synthesize_converse", func(t *testing.T) {
		t.Parallel()
		s := makeSpeech(t)
		text, err := s.Transcribe(t.Context(), []byte("audio"), "audio/ogg")
		if err != nil {
			t.Fatalf("Transcribe() error = %v", err)
		}
		if text == "" {
			t.Fatal("Transcribe() returned empty text")
		}
		audio, err := s.Synthesize(t.Context(), "hello", "ogg_opus")
		if err != nil {
			t.Fatalf("Synthesize() error = %v", err)
		}
		if len(audio) == 0 {
			t.Fatal("Synthesize() returned empty audio")
		}
		started, err := s.Converse(t.Context(), "kitchen", "Dinner is ready.")
		if err != nil {
			t.Fatalf("Converse() error = %v", err)
		}
		if !started {
			t.Fatal("Converse() = false, want true")
		}
	})
}

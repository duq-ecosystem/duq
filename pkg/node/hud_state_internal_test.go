package node

import (
	"testing"
	"time"

	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
)

func TestHudStateInternalPrimitives(t *testing.T) {
	t.Parallel()

	if got := isqrt(0); got != 0 {
		t.Fatalf("isqrt(0) = %d, want 0", got)
	}
	for _, tc := range []struct {
		in   uint64
		want uint64
	}{
		{1, 1},
		{3, 1},
		{4, 2},
		{15, 3},
		{16, 4},
		{1073741824, 32768},
	} {
		if got := isqrt(tc.in); got != tc.want {
			t.Fatalf("isqrt(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}

	if got := pcmRMS(nil); got != 0 {
		t.Fatalf("pcmRMS(nil) = %v, want 0", got)
	}
	if got := pcmRMS([]byte{0x10}); got != 0 {
		t.Fatalf("pcmRMS(1 byte) = %v, want 0", got)
	}
	// -32768 (0x8000 LE) -> RMS 32768 / 32768 == 1.0
	if got := pcmRMS([]byte{0x00, 0x80, 0x00, 0x80}); got != 1.0 {
		t.Fatalf("pcmRMS(-32768) = %v, want 1.0", got)
	}
	// +16384 (0x4000 LE) -> RMS 16384 / 32768 == 0.5
	if got := pcmRMS([]byte{0x00, 0x40, 0x00, 0x40}); got != 0.5 {
		t.Fatalf("pcmRMS(16384) = %v, want 0.5", got)
	}

	var emitted []HudSnapshot
	h := newHudState("laptop", "Ноутбук", false, func(s HudSnapshot) {
		emitted = append(emitted, s)
	})
	t0 := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	h.updateMicLevel(t0, 0.4)
	h.updateMicLevel(t0.Add(rmsThrottle/2), 0.9)
	if h.snap.MicLevel != 0.4 {
		t.Fatalf("throttled MicLevel = %v, want 0.4", h.snap.MicLevel)
	}
	h.updateMicLevel(t0.Add(rmsThrottle), 0.9)
	if h.snap.MicLevel != 0.9 {
		t.Fatalf("unthrottled MicLevel = %v, want 0.9", h.snap.MicLevel)
	}

	h.applyProto(nil)
	h.applyProto(&voicev1.HudState{
		Phase:         voicev1.HudPhase_HUD_PHASE_SPEAKING,
		AssistantText: "Привет",
	})
	if h.snap.Phase != HudSpeaking || h.snap.AssistantText != "Привет" {
		t.Fatalf("applyProto speaking snap = %+v", h.snap)
	}
	h.applyProto(&voicev1.HudState{
		Phase: voicev1.HudPhase_HUD_PHASE_IDLE,
	})
	if h.snap.Phase != HudIdle || h.snap.MicLevel != 0 {
		t.Fatalf("applyProto idle snap = %+v, want idle and MicLevel=0", h.snap)
	}
	if len(emitted) < 4 {
		t.Fatalf("expected >= 4 emissions, got %d", len(emitted))
	}
}

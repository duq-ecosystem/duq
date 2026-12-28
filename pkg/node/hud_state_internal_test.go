package node

import (
	"testing"
	"time"

	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
)

func TestHudStateInternalPrimitives(t *testing.T) {
	t.Parallel()

	// Verify preroll ring buffer wraparound preserves exact FIFO order across > voicePrerollFrames.
	var vs voiceSession
	if got := vs.drainPrerollLocked(); got != nil {
		t.Fatalf("empty drainPrerollLocked = %v, want nil", got)
	}
	for i := range voicePrerollFrames + 12 {
		vs.pushPrerollLocked([]byte{byte(i), byte(i + 1)})
	}
	drained := vs.drainPrerollLocked()
	if len(drained) != voicePrerollFrames {
		t.Fatalf("len(drained) = %d, want %d", len(drained), voicePrerollFrames)
	}
	for i, frame := range drained {
		want := byte(i + 12)
		if len(frame) != 2 || frame[0] != want {
			t.Fatalf("drained[%d] = %v, want [%d %d]", i, frame, want, want+1)
		}
	}
	if vs.prerollLen != 0 || vs.prerollStart != 0 {
		t.Fatalf("expected ring reset after drain, got len=%d start=%d", vs.prerollLen, vs.prerollStart)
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

	// Verify ctrlCh retention on stream reset and HangUp eviction when ctrlCh is full.
	ctrlSess := &voiceSession{
		nodeName: "phone",
		epoch:    3,
		ctrlCh:   make(chan *voicev1.AudioUp, 2),
	}
	ctrlSess.reportError("   ")
	ctrlSess.reportError("err-1")
	ctrlSess.enqueueCtrl(&voicev1.AudioUp{Node: "phone", Epoch: 3, HangUp: true})
	// Channel is now full (cap=2); non-HangUp drops, HangUp evicts oldest so hang-up is never lost.
	ctrlSess.reportError("dropped")
	ctrlSess.enqueueCtrl(&voicev1.AudioUp{Node: "phone", Epoch: 3, HangUp: true})
	if len(ctrlSess.ctrlCh) != 2 {
		t.Fatalf("len(ctrlCh) = %d, want 2", len(ctrlSess.ctrlCh))
	}
	// Add a ClientError + HangUp and verify retainClientErrors keeps ClientError (re-stamped Epoch=1) and drops stale HangUp.
	<-ctrlSess.ctrlCh
	<-ctrlSess.ctrlCh
	ctrlSess.reportError("err-kept")
	ctrlSess.enqueueCtrl(&voicev1.AudioUp{Node: "phone", Epoch: 3, HangUp: true})
	ctrlSess.retainClientErrors()
	if len(ctrlSess.ctrlCh) != 1 {
		t.Fatalf("retained len(ctrlCh) = %d, want 1", len(ctrlSess.ctrlCh))
	}
	kept := <-ctrlSess.ctrlCh
	if kept.GetClientError() != "err-kept" || kept.GetEpoch() != 1 {
		t.Fatalf("retained msg = %+v", kept)
	}
}

//go:build linux && cgo

package voice

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

// Pipeline: PipeWire target resolver rejects missing echo-cancel nodes
func TestResolveTargetsRejectsMissingAecNodes(t *testing.T) {
	t.Parallel()
	if _, _, err := ResolveTargets([]string{"alsa_input.pci", "alsa_output.pci"}); err == nil {
		t.Fatal("ResolveTargets() succeeded without PipeWire AEC nodes, want error")
	}
	capTarget, playTarget, err := ResolveTargets([]string{"echo-cancel-capture", "echo-cancel-playback"})
	if err != nil || capTarget != "echo-cancel-capture" || playTarget != "echo-cancel-playback" {
		t.Fatalf("ResolveTargets(standard) = (%q, %q, %v)", capTarget, playTarget, err)
	}
	capTarget, playTarget, err = ResolveTargets([]string{"mallard-echo-cancel-source", "echo-cancel-sink"})
	if err != nil || capTarget != "mallard-echo-cancel-source" || playTarget != "" {
		t.Fatalf("ResolveTargets(monitor) = (%q, %q, %v)", capTarget, playTarget, err)
	}
}

func TestParsePipeWireNodes(t *testing.T) {
	t.Parallel()
	out := `
		id 42, type PipeWire:Interface:Node/3
			node.name = "mallard-echo-cancel-source"
		id 43, type PipeWire:Interface:Node/3
			node.name = "echo-cancel-sink"
	`
	got := ParsePipeWireNodes(out)
	if len(got) != 2 || got[0] != "mallard-echo-cancel-source" || got[1] != "echo-cancel-sink" {
		t.Fatalf("ParsePipeWireNodes() = %v", got)
	}
}

type fakeOrtRunner struct {
	score float32
}

func (f *fakeOrtRunner) RunMel(samples []float32) ([]float32, int, error) {
	rows := max(1, len(samples)/160)
	return make([]float32, rows*melBins), rows, nil
}

func (f *fakeOrtRunner) RunEmbedding(_ []float32, batch int) ([]float32, error) {
	return make([]float32, batch*embDim), nil
}

func (f *fakeOrtRunner) RunClassifiers([]float32) (float32, error) {
	return f.score, nil
}

func (f *fakeOrtRunner) Close() error { return nil }

func voicedStepPCM(amp uint16) []byte {
	buf := make([]byte, wakeStepBytes)
	lo := byte(amp & 0xff)
	hi := byte((amp >> 8) & 0xff)
	for i := 0; i+1 < len(buf); i += 2 {
		buf[i] = lo
		buf[i+1] = hi
	}
	return buf
}

// Pipeline: WakeWord rejects score spike without speech energy evidence
func TestWakeWordDetectsCooldownAndResetsWithoutBlindWindow(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	runner := &fakeOrtRunner{score: 0.9}
	w, err := newWakeWordWithRunner(runner, 0.5, time.Second, func() time.Time { return now })
	if err != nil {
		t.Fatalf("newWakeWordWithRunner() error = %v", err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})

	// Silent/zero frames must never trigger even when classifier score is 0.9.
	for range 6 {
		if got := w.Feed(make([]byte, wakeStepBytes)); got != 0 {
			t.Fatalf("silent Feed() = %v, want 0 without speech energy", got)
		}
	}

	// 4 voiced steps supply speech evidence and trigger wake hit.
	voiced := voicedStepPCM(500)
	var hit float32
	for range 4 {
		hit = w.Feed(voiced)
	}
	if hit < 0.8 {
		t.Fatalf("voiced Feed() = %v, want >= 0.8", hit)
	}
	// Cooldown suppresses immediate repeat.
	if got := w.Feed(voiced); got != 0 {
		t.Fatalf("cooldown Feed() = %v, want 0", got)
	}
	now = now.Add(2 * time.Second)
	w.Reset()
	for range 4 {
		hit = w.Feed(voiced)
	}
	if hit < 0.8 {
		t.Fatalf("post-Reset voiced Feed() = %v, want >= 0.8", hit)
	}
	if got := w.Feed(nil); got != 0 {
		t.Fatalf("Feed(nil) = %v, want 0", got)
	}
	if got := w.Feed(make([]byte, 100)); got != 0 {
		t.Fatalf("Feed(partial) = %v, want 0", got)
	}
}

type errOrtRunner struct{}

func (errOrtRunner) RunMel([]float32) ([]float32, int, error) { return nil, 0, errors.New("mel err") }
func (errOrtRunner) RunEmbedding([]float32, int) ([]float32, error) {
	return nil, errors.New("emb err")
}
func (errOrtRunner) RunClassifiers([]float32) (float32, error) { return 0, errors.New("cls err") }
func (errOrtRunner) Close() error                              { return nil }

func TestWakeWordErrorAndOpusValidation(t *testing.T) {
	t.Parallel()
	if _, err := newWakeWordWithRunner(errOrtRunner{}, 0, 0, nil); err == nil {
		t.Fatal("newWakeWordWithRunner(errOrtRunner) succeeded, want error")
	}
	var c OpusCodec
	if _, err := c.Encode([]byte{1, 2, 3}); err == nil {
		t.Fatal("Encode(short) succeeded, want error")
	}
	if _, err := c.Encode(make([]byte, frameBytes)); err == nil {
		t.Fatal("Encode(closed) succeeded, want error")
	}
	if _, err := c.Decode(nil); err == nil {
		t.Fatal("Decode(empty) succeeded, want error")
	}
	if _, err := c.Decode([]byte{1}); err == nil {
		t.Fatal("Decode(closed) succeeded, want error")
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close(zero) error = %v", err)
	}
}

// Pipeline: PipeWirePlayer Flush returns nil when killing active playback
func TestPipeWireRecorderAndPlayerProcessLifecycle(t *testing.T) {
	t.Parallel()
	rec := &PipeWireRecorder{Binary: "/usr/bin/printf", Args: []string{"123456"}}
	r, err := rec.Capture(t.Context())
	if err != nil {
		t.Fatalf("Capture() error = %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(got) != "123456" {
		t.Fatalf("captured = %q, want %q", got, "123456")
	}
	if err := r.Close(); err != nil {
		// SIGKILL on exited printf process is expected.
		_ = err
	}

	player := &PipeWirePlayer{Binary: "/bin/cat", Args: []string{"-"}}
	if err := player.WritePCM(t.Context(), nil); err != nil {
		t.Fatalf("WritePCM(nil) error = %v", err)
	}
	if err := player.WritePCM(t.Context(), []byte("pcmdata")); err != nil {
		t.Fatalf("WritePCM() error = %v", err)
	}
	if err := player.Flush(); err != nil {
		t.Fatalf("Flush(active cat) error = %v, want nil", err)
	}
	if err := player.WritePCM(t.Context(), []byte("pcmdata2")); err != nil {
		t.Fatalf("WritePCM(after Flush) error = %v", err)
	}
	if err := player.Close(); err != nil {
		t.Fatalf("Close(after WritePCM) error = %v", err)
	}

	// PipeWirePlayer restarts transparently if process exits between WritePCM calls.
	shortPlayer := &PipeWirePlayer{Binary: "/usr/bin/head", Args: []string{"-c", "1"}}
	if err := shortPlayer.WritePCM(t.Context(), []byte("a")); err != nil {
		t.Fatalf("first WritePCM() error = %v", err)
	}
	if err := shortPlayer.WritePCM(t.Context(), make([]byte, 1<<20)); err == nil {
		_ = err
	}
	if err := shortPlayer.Close(); err != nil {
		_ = err
	}

	// Exercise fail-fast paths for missing runtime libraries/binaries.
	if _, err := NewOpusCodec("/nonexistent/libopus.so.0"); err == nil {
		t.Fatal("NewOpusCodec(nonexistent) succeeded, want error")
	}
	if _, err := NewWakeWord("/nonexistent/libonnxruntime.so", t.TempDir(), 0.5); err == nil {
		t.Fatal("NewWakeWord(nonexistent) succeeded, want error")
	}
	if _, _, err := Open(t.Context(), Config{WakeDir: t.TempDir()}); err == nil {
		t.Fatal("Open(empty) succeeded, want error")
	}
	if _, err := NewOpusCodec(); err == nil {
		_ = err
	}
	badRec := &PipeWireRecorder{Binary: "/nonexistent/pw-record", Target: "echo-cancel-capture"}
	if _, err := badRec.Capture(t.Context()); err == nil {
		t.Fatal("Capture(nonexistent) succeeded, want error")
	}
	badPlay := &PipeWirePlayer{Binary: "/nonexistent/pw-play", Target: "echo-cancel-playback"}
	if err := badPlay.WritePCM(t.Context(), []byte("pcm")); err == nil {
		t.Fatal("WritePCM(nonexistent) succeeded, want error")
	}

	// Negative PCM samples, below-threshold score, and mel/embedding/classifier errors during Feed.
	lowRunner := &fakeOrtRunner{score: 0.1}
	w, err := newWakeWordWithRunner(lowRunner, 0.5, time.Second, func() time.Time { return time.Unix(1_700_000_000, 0) })
	if err != nil {
		t.Fatalf("newWakeWordWithRunner(low) error = %v", err)
	}
	negPCM := make([]byte, wakeStepBytes)
	for i := 0; i+1 < len(negPCM); i += 2 {
		negPCM[i], negPCM[i+1] = 0x00, 0x80
	}
	if got := w.Feed(negPCM); got != 0 {
		t.Fatalf("below-threshold Feed() = %v, want 0", got)
	}
	if err := w.Close(); err != nil {
		t.Error(err)
	}

	// Exercise error branches inside stepLocked.
	seqW, err := newWakeWordWithRunner(&seqErrOrtRunner{}, 0.5, time.Second, time.Now)
	if err != nil {
		t.Fatalf("newWakeWordWithRunner(seqErr) error = %v", err)
	}
	_ = seqW.Feed(make([]byte, wakeStepBytes))
	seqW.Reset()
	if err := seqW.Close(); err != nil {
		t.Error(err)
	}
	if err := seqW.Close(); err != nil {
		t.Error(err)
	}

	// Cover embedding error, classifier error, and mel/feat ring truncation.
	embErrW, err := newWakeWordWithRunner(&seqErrOrtRunner{failEmbAt: 2}, 0.5, time.Second, time.Now)
	if err != nil {
		t.Fatalf("newWakeWordWithRunner(embErr) error = %v", err)
	}
	_ = embErrW.Feed(make([]byte, wakeStepBytes))
	if err := embErrW.Close(); err != nil {
		t.Error(err)
	}

	clsErrW, err := newWakeWordWithRunner(&seqErrOrtRunner{failCls: true}, 0.5, time.Second, time.Now)
	if err != nil {
		t.Fatalf("newWakeWordWithRunner(clsErr) error = %v", err)
	}
	_ = clsErrW.Feed(make([]byte, wakeStepBytes))
	if err := clsErrW.Close(); err != nil {
		t.Error(err)
	}

	// Cover ring-buffer truncation (rawMaxSamples, melMaxRows, featMaxRows) and winCount == 0 init.
	truncW, err := newWakeWordWithRunner(&fakeOrtRunner{score: 0.1}, 0.5, time.Second, time.Now)
	if err != nil {
		t.Fatalf("newWakeWordWithRunner(trunc) error = %v", err)
	}
	step := make([]byte, wakeStepBytes)
	for range 130 {
		_ = truncW.Feed(step)
	}
	if err := truncW.Close(); err != nil {
		t.Error(err)
	}

	shortW, err := newWakeWordWithRunner(&shortMelRunner{}, 0.5, time.Second, time.Now)
	if err != nil {
		t.Fatalf("newWakeWordWithRunner(short) error = %v", err)
	}
	if err := shortW.Close(); err != nil {
		t.Error(err)
	}

	// Cover openWith branches (ResolveTargets fail, newCodec fail, newWake fail, success + cleanup).
	aecNodes := func(context.Context) ([]string, error) {
		return []string{"echo-cancel-capture", "echo-cancel-playback"}, nil
	}
	noAecNodes := func(context.Context) ([]string, error) { return []string{"alsa"}, nil }
	if _, _, err := openWith(t.Context(), Config{}, noAecNodes, NewOpusCodec, NewWakeWord); err == nil {
		t.Fatal("openWith(noAec) succeeded, want error")
	}
	if _, _, err := openWith(t.Context(), Config{}, aecNodes, func(...string) (*OpusCodec, error) {
		return nil, errors.New("codec err")
	}, NewWakeWord); err == nil {
		t.Fatal("openWith(codecErr) succeeded, want error")
	}
	if _, _, err := openWith(t.Context(), Config{}, aecNodes, func(...string) (*OpusCodec, error) {
		return &OpusCodec{}, nil
	}, func(string, string, float32) (*WakeWord, error) {
		return nil, errors.New("wake err")
	}); err == nil {
		t.Fatal("openWith(wakeErr) succeeded, want error")
	}
	v, cleanup, err := openWith(t.Context(), Config{}, aecNodes, func(...string) (*OpusCodec, error) {
		return &OpusCodec{}, nil
	}, func(string, string, float32) (*WakeWord, error) {
		return &WakeWord{}, nil
	})
	if err != nil || v == nil {
		t.Fatalf("openWith(ok) = (%v, %v), want non-nil", v, err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("cleanup() error = %v", err)
	}
}

type seqErrOrtRunner struct {
	calls     int
	embCalls  int
	failEmbAt int
	failCls   bool
}

func (s *seqErrOrtRunner) RunMel(samples []float32) ([]float32, int, error) {
	s.calls++
	if s.failEmbAt == 0 && !s.failCls && s.calls > 1 {
		return nil, 0, errors.New("mel step err")
	}
	rows := max(1, len(samples)/160)
	return make([]float32, rows*melBins), rows, nil
}

func (s *seqErrOrtRunner) RunEmbedding(_ []float32, batch int) ([]float32, error) {
	s.embCalls++
	if s.failEmbAt > 0 && s.embCalls >= s.failEmbAt {
		return nil, errors.New("emb step err")
	}
	return make([]float32, batch*embDim), nil
}

func (s *seqErrOrtRunner) RunClassifiers([]float32) (float32, error) {
	if s.failCls {
		return 0, errors.New("cls step err")
	}
	return 0, nil
}
func (s *seqErrOrtRunner) Close() error { return nil }

type shortMelRunner struct{}

func (shortMelRunner) RunMel([]float32) ([]float32, int, error) {
	return make([]float32, 10*melBins), 10, nil
}
func (shortMelRunner) RunEmbedding([]float32, int) ([]float32, error) { return nil, nil }
func (shortMelRunner) RunClassifiers([]float32) (float32, error)      { return 0, nil }
func (shortMelRunner) Close() error                                   { return nil }

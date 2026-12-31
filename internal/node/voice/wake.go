//go:build (linux && cgo) || (windows && amd64)

package voice

import (
	"errors"
	"sync"
	"time"
)

const (
	wakeStepSamples    = 1280 // 80 ms @ 16 kHz mono
	wakeStepBytes      = wakeStepSamples * 2
	melBins            = 32
	melWindowRows      = 76
	embDim             = 96
	featWindowRows     = 16
	rawMaxSamples      = 160000
	melMaxRows         = 970
	featMaxRows        = 120
	initSilenceSamp    = 32000
	wakeEvidenceWindow = 16
	wakeMinSpeechSteps = 4
	wakeSpeechRMSFloor = 200.0
)

func defaultWakeFiles() []string {
	return []string{"hey_duq.onnx", "ey_duq.onnx", "utka_zdes.onnx"}
}

type ortRunner interface {
	RunMel(samples []float32) ([]float32, int, error)
	RunEmbedding(windows []float32, batch int) ([]float32, error)
	RunClassifiers(features []float32) (float32, error)
	Close() error
}

// WakeWord detects wake words from streaming 16 kHz mono s16le PCM.
type WakeWord struct {
	mu         sync.Mutex
	runner     ortRunner
	threshold  float32
	cooldown   time.Duration
	now        func() time.Time
	lastHit    time.Time
	pending    []byte
	rawBuf     []float32
	melBuf     []float32
	melRows    int
	featBuf    []float32
	featRows   int
	warmup     int
	speechRing [wakeEvidenceWindow]bool
	speechPos  int
}

// NewWakeWord loads ONNX openWakeWord models from wakeDir using the platform ONNX Runtime.
func NewWakeWord(onnxLib, wakeDir string, threshold float32) (*WakeWord, error) {
	runner, err := newPlatformOrtRunner(onnxLib, wakeDir)
	if err != nil {
		return nil, err
	}
	w, err := newWakeWordWithRunner(runner, threshold, time.Second, time.Now)
	if err != nil {
		return nil, errors.Join(err, runner.Close())
	}
	return w, nil
}

func newWakeWordWithRunner(runner ortRunner, threshold float32, cooldown time.Duration, now func() time.Time) (*WakeWord, error) {
	if threshold <= 0 {
		threshold = 0.5
	}
	if now == nil {
		now = time.Now
	}
	w := &WakeWord{
		runner:    runner,
		threshold: threshold,
		cooldown:  cooldown,
		now:       now,
	}
	if err := w.resetLocked(); err != nil {
		return nil, err
	}
	return w, nil
}

// Reset clears audio buffers and pre-initializes features so detection has no blind window.
func (w *WakeWord) Reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.resetLocked(); err != nil {
		w.featRows = 0
	}
}

func (w *WakeWord) resetLocked() error {
	if w.runner == nil {
		return nil
	}
	w.pending = w.pending[:0]
	w.rawBuf = make([]float32, 16000)
	w.melBuf = make([]float32, melWindowRows*melBins)
	for i := range w.melBuf {
		w.melBuf[i] = 1
	}
	w.melRows = melWindowRows
	w.warmup = 5
	w.speechRing = [wakeEvidenceWindow]bool{}
	w.speechPos = 0

	zeros := make([]float32, initSilenceSamp)
	spec, rows, err := w.runner.RunMel(zeros)
	if err != nil {
		return err
	}
	for i := range spec {
		spec[i] = spec[i]/10.0 + 2.0
	}
	var windows []float32
	winCount := 0
	for start := 0; start <= rows-melWindowRows; start += 8 {
		windows = append(windows, spec[start*melBins:(start+melWindowRows)*melBins]...)
		winCount++
	}
	if winCount == 0 {
		w.featBuf = make([]float32, featWindowRows*embDim)
		w.featRows = featWindowRows
		return nil
	}
	emb, err := w.runner.RunEmbedding(windows, winCount)
	if err != nil {
		return err
	}
	w.featBuf = emb
	w.featRows = winCount
	return nil
}

// Feed consumes 16 kHz mono s16le PCM and returns the max score >= threshold on a wake hit, else 0.
func (w *WakeWord) Feed(pcm []byte) float32 {
	if len(pcm) == 0 {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = append(w.pending, pcm...)
	var best float32
	for len(w.pending) >= wakeStepBytes {
		score := w.stepLocked(w.pending[:wakeStepBytes])
		w.pending = w.pending[wakeStepBytes:]
		if score > best {
			best = score
		}
	}
	return best
}

func (w *WakeWord) stepLocked(chunk []byte) float32 {
	w.speechRing[w.speechPos] = chunkHasSpeech(chunk)
	w.speechPos = (w.speechPos + 1) % wakeEvidenceWindow
	w.appendSamplesLocked(chunk)
	if !w.updateFeaturesLocked() {
		return 0
	}
	w.warmup++
	if w.warmup <= 5 || w.featRows < featWindowRows || w.voicedStepsLocked() < wakeMinSpeechSteps {
		return 0
	}
	now := w.now()
	if !w.lastHit.IsZero() && now.Sub(w.lastHit) < w.cooldown {
		return 0
	}
	feat := w.featBuf[(w.featRows-featWindowRows)*embDim:]
	score, err := w.runner.RunClassifiers(feat)
	if err != nil || score < w.threshold {
		return 0
	}
	w.lastHit = now
	w.speechRing = [wakeEvidenceWindow]bool{}
	w.speechPos = 0
	return score
}

func (w *WakeWord) voicedStepsLocked() int {
	n := 0
	for _, voiced := range w.speechRing {
		if voiced {
			n++
		}
	}
	return n
}

func chunkHasSpeech(chunk []byte) bool {
	samples := len(chunk) / 2
	if samples == 0 {
		return false
	}
	var sumSq float64
	for i := 0; i+1 < len(chunk); i += 2 {
		s := int16(chunk[i+1])<<8 | int16(chunk[i])
		v := float64(s)
		sumSq += v * v
	}
	return sumSq/float64(samples) >= wakeSpeechRMSFloor*wakeSpeechRMSFloor
}

func (w *WakeWord) appendSamplesLocked(chunk []byte) {
	for i := 0; i+1 < len(chunk); i += 2 {
		s := int(chunk[i+1])<<8 | int(chunk[i])
		if s >= 32768 {
			s -= 65536
		}
		w.rawBuf = append(w.rawBuf, float32(s))
	}
	if len(w.rawBuf) > rawMaxSamples {
		w.rawBuf = w.rawBuf[len(w.rawBuf)-rawMaxSamples:]
	}
}

func (w *WakeWord) updateFeaturesLocked() bool {
	tailStart := max(0, len(w.rawBuf)-(wakeStepSamples+480))
	spec, rows, err := w.runner.RunMel(w.rawBuf[tailStart:])
	if err != nil || rows == 0 {
		return false
	}
	for i := range spec {
		spec[i] = spec[i]/10.0 + 2.0
	}
	w.melBuf = append(w.melBuf, spec...)
	w.melRows += rows
	if w.melRows > melMaxRows {
		drop := (w.melRows - melMaxRows) * melBins
		w.melBuf = w.melBuf[drop:]
		w.melRows = melMaxRows
	}
	win := w.melBuf[(w.melRows-melWindowRows)*melBins:]
	emb, err := w.runner.RunEmbedding(win, 1)
	if err != nil {
		return false
	}
	w.featBuf = append(w.featBuf, emb...)
	w.featRows++
	if w.featRows > featMaxRows {
		drop := (w.featRows - featMaxRows) * embDim
		w.featBuf = w.featBuf[drop:]
		w.featRows = featMaxRows
	}
	return true
}

// Close releases ONNX sessions.
func (w *WakeWord) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.runner == nil {
		return nil
	}
	err := w.runner.Close()
	w.runner = nil
	return err
}

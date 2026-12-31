package node

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v5"
	"google.golang.org/grpc"
	grpcbackoff "google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
)

const (
	voiceFrameBytes       = 640
	voicePrerollFrames    = 65
	voiceIdleWindow       = 15 * time.Second
	voiceThinkingWindow   = 60 * time.Second
	voiceCallSafetyWindow = 5 * time.Minute
)

// Recorder captures 16 kHz mono s16le PCM audio.
type Recorder interface {
	Capture(ctx context.Context) (io.ReadCloser, error)
}

// Player plays 16 kHz mono s16le PCM audio and supports immediate flush on barge-in.
type Player interface {
	WritePCM(ctx context.Context, pcm []byte) error
	Flush() error
	Close() error
}

// Codec encodes and decodes 20 ms 16 kHz mono Opus frames.
type Codec interface {
	Encode(pcm []byte) ([]byte, error)
	Decode(opus []byte) ([]byte, error)
}

// WakeDetector detects wake words from 16 kHz mono s16le PCM frames.
type WakeDetector interface {
	Feed(pcm []byte) float32
	Reset()
}

// Voice configures native full-duplex device audio on a node.
type Voice struct {
	Recorder Recorder
	Player   Player
	Codec    Codec
	Wake     WakeDetector
	Now      func() time.Time
	// OnActive is invoked when an on-demand voice call (Wake == nil) starts or ends.
	OnActive func(active bool)
	// RingChimeInterval overrides the pause between incoming desktop ringtone chimes (defaults to 2.6s when <= 0).
	RingChimeInterval time.Duration
	// DisableRingtone disables the synthesized desktop incoming call chime when true.
	DisableRingtone bool
}

type downFrame struct {
	epoch uint64
	seq   uint64
	opus  []byte
}

type voiceSession struct {
	nodeName          string
	voice             *Voice
	ctrl              *VoiceController
	hud               *hudState
	now               func() time.Time
	ringChime         func() [][]byte
	mu                sync.Mutex
	epoch             uint64
	hungUpEpoch       uint64
	seq               uint64
	ackDownSeq        uint64
	held              bool
	streaming         bool
	callConfirmed     bool
	ringing           bool
	ringFrameIdx      int
	nextRingAt        time.Time
	listeningExtended bool
	activeUntil       time.Time
	callActive        bool
	callID            uint64
	callCancel        context.CancelFunc
	prerollRing       [voicePrerollFrames][]byte
	prerollStart      int
	prerollLen        int
	queue             []downFrame
	ctrlCh            chan *voicev1.AudioUp
	notifyPlay        chan struct{}
	notifyCapture     chan struct{}
	sendMu            sync.Mutex
}

func newVoiceSession(nodeName string, v *Voice, ctrl *VoiceController, hud *hudState) *voiceSession {
	now := v.Now
	if now == nil {
		now = time.Now
	}
	return &voiceSession{
		nodeName:      nodeName,
		voice:         v,
		ctrl:          ctrl,
		hud:           hud,
		now:           now,
		ringChime:     sync.OnceValue(ringChimeFrames),
		epoch:         1,
		ctrlCh:        make(chan *voicev1.AudioUp, 8),
		notifyPlay:    make(chan struct{}, 1),
		notifyCapture: make(chan struct{}, 1),
	}
}

func (s *voiceSession) run(ctx context.Context, conn grpc.ClientConnInterface) error {
	client := nodev1.NewNodeVoiceServiceClient(conn)
	cfg := grpcbackoff.DefaultConfig
	pauses := &backoff.ExponentialBackOff{
		InitialInterval:     cfg.BaseDelay,
		RandomizationFactor: cfg.Jitter,
		Multiplier:          cfg.Multiplier,
		MaxInterval:         cfg.MaxDelay,
	}
	_, err := backoff.Retry(ctx, func() (struct{}, error) {
		ran, err := s.runOnce(ctx, client)
		if status.Code(err) == codes.Unauthenticated {
			return struct{}{}, backoff.Permanent(ErrRefused)
		}
		if ran {
			pauses.Reset()
		}
		if err == nil {
			return struct{}{}, errClosed
		}
		return struct{}{}, err
	}, backoff.WithBackOff(pauses), backoff.WithMaxElapsedTime(0))
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return nil //nolint:nilerr // graceful cancellation ends the voice loop without error.
	}
	return err
}

func (s *voiceSession) runOnce(ctx context.Context, client nodev1.NodeVoiceServiceClient) (bool, error) {
	s.resetStreamState()

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.Stream(streamCtx, grpc.WaitForReady(true))
	if err != nil {
		return false, err
	}
	if err := s.send(stream, &voicev1.AudioUp{Node: s.nodeName, Epoch: 1, Seq: 0}); err != nil {
		return false, err
	}

	var capReader io.ReadCloser
	if s.voice.Wake != nil {
		capReader, err = s.voice.Recorder.Capture(streamCtx)
		if err != nil {
			if streamCtx.Err() == nil {
				s.reportAudioError("recorder capture", err)
			}
			return false, err
		}
	}

	errCh := make(chan error, 3)
	go func() { errCh <- s.recvLoop(stream) }()
	go func() { errCh <- s.playLoop(streamCtx, stream) }()
	if s.voice.Wake != nil {
		go func() { errCh <- s.captureLoop(stream, capReader) }()
	} else {
		go func() { errCh <- s.onDemandCaptureLoop(streamCtx, stream) }()
	}

	select {
	case err = <-errCh:
	case <-streamCtx.Done():
		err = streamCtx.Err()
	}
	cancel()
	if capReader != nil {
		err = errors.Join(err, capReader.Close())
	}
	err = errors.Join(err, s.voice.Player.Close(), <-errCh, <-errCh)
	s.endCall()
	return true, err
}

func (s *voiceSession) resetStreamState() {
	s.mu.Lock()
	s.epoch = 1
	s.hungUpEpoch = 0
	s.seq = 0
	s.ackDownSeq = 0
	s.held = false
	s.streaming = false
	s.callConfirmed = false
	s.ringing = false
	s.ringFrameIdx = 0
	s.nextRingAt = time.Time{}
	s.listeningExtended = false
	s.queue = nil
	s.clearPrerollLocked()
	s.activeUntil = time.Time{}
	s.callActive = false
	s.callID = 0
	if s.callCancel != nil {
		s.callCancel()
		s.callCancel = nil
	}
	s.mu.Unlock()
	s.retainClientErrors()
	if s.hud != nil {
		s.hud.clearCallAndIdle()
	}
}

func (s *voiceSession) retainClientErrors() {
	var kept []*voicev1.AudioUp
	for len(s.ctrlCh) > 0 {
		msg := <-s.ctrlCh
		if msg.GetClientError() != "" {
			msg.Epoch = 1
			kept = append(kept, msg)
		}
	}
	for _, msg := range kept {
		s.enqueueCtrl(msg)
	}
}

func (s *voiceSession) send(stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown], msg *voicev1.AudioUp) error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	return stream.Send(msg)
}

func (s *voiceSession) recvLoop(stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown]) error {
	for {
		down, err := stream.Recv()
		if err != nil {
			return err
		}
		if s.handleDown(down) {
			if err := s.voice.Player.Flush(); err != nil {
				s.reportAudioError("player flush", err)
				return err
			}
		}
		select {
		case s.notifyPlay <- struct{}{}:
		default:
		}
	}
}

func (s *voiceSession) handleDown(down *voicev1.AudioDown) bool {
	s.mu.Lock()
	if down.GetEpoch() > 0 && down.GetEpoch() < s.epoch {
		s.mu.Unlock()
		return false
	}
	if s.isStaleHungUpDownLocked(down) {
		s.ackDownSeq = max(s.ackDownSeq, down.GetSeq())
		s.mu.Unlock()
		return false
	}
	wasRinging := s.ringing
	flushed, notifyActive := s.applyDownLocked(down)
	s.mu.Unlock()
	if s.hud != nil {
		if down.GetControl() == voicev1.Control_CONTROL_RING && down.GetHud().GetPhase() != voicev1.HudPhase_HUD_PHASE_RINGING {
			s.hud.setPhase(HudRinging)
		} else if down.GetControl() == voicev1.Control_CONTROL_STOP_MIC && wasRinging && down.GetHud() == nil {
			s.hud.setPhase(HudIdle)
		}
		s.hud.applyProto(down.GetHud())
	}
	s.notifyCallState(notifyActive)
	return flushed
}

func (s *voiceSession) isStaleHungUpDownLocked(down *voicev1.AudioDown) bool {
	if s.hungUpEpoch == 0 {
		return false
	}
	if down.GetEpoch() > s.hungUpEpoch {
		s.hungUpEpoch = 0
		return false
	}
	switch down.GetControl() {
	case voicev1.Control_CONTROL_STOP_MIC, voicev1.Control_CONTROL_CLEAR, voicev1.Control_CONTROL_RING:
		return false
	case voicev1.Control_CONTROL_UNSPECIFIED,
		voicev1.Control_CONTROL_START_MIC,
		voicev1.Control_CONTROL_HOLD,
		voicev1.Control_CONTROL_RESUME:
	}
	return true
}

func (s *voiceSession) applyDownLocked(down *voicev1.AudioDown) (bool, *bool) {
	flushed, notifyActive := s.applyDownControlLocked(down)
	s.applyHudPhaseLocked(down.GetHud())
	if len(down.GetOpusFrame()) > 0 && down.GetControl() != voicev1.Control_CONTROL_CLEAR && down.GetControl() != voicev1.Control_CONTROL_RING {
		if down.GetEpoch() > s.epoch {
			s.epoch = down.GetEpoch()
		}
		s.callConfirmed = true
		if act := s.activateLocked(); act != nil {
			notifyActive = act
		}
		s.queue = append(s.queue, downFrame{
			epoch: down.GetEpoch(),
			seq:   down.GetSeq(),
			opus:  bytes.Clone(down.GetOpusFrame()),
		})
	}
	return flushed, notifyActive
}

func (s *voiceSession) applyHudPhaseLocked(hud *voicev1.HudState) {
	if !s.streaming {
		return
	}
	switch hud.GetPhase() {
	case voicev1.HudPhase_HUD_PHASE_THINKING, voicev1.HudPhase_HUD_PHASE_SPEAKING:
		s.callConfirmed = true
		s.listeningExtended = false
		s.extendWindowLocked(max(s.baseWindowLocked(), voiceThinkingWindow))
	case voicev1.HudPhase_HUD_PHASE_LISTENING:
		if !s.listeningExtended {
			s.listeningExtended = true
			s.extendWindowLocked(s.baseWindowLocked())
		}
	case voicev1.HudPhase_HUD_PHASE_IDLE:
		if hud.GetAssistantText() != "" {
			s.listeningExtended = false
			s.extendWindowLocked(s.baseWindowLocked())
		}
	case voicev1.HudPhase_HUD_PHASE_RINGING, voicev1.HudPhase_HUD_PHASE_UNSPECIFIED:
	}
}

func (s *voiceSession) applyDownControlLocked(down *voicev1.AudioDown) (bool, *bool) {
	switch down.GetControl() {
	case voicev1.Control_CONTROL_UNSPECIFIED:
	case voicev1.Control_CONTROL_START_MIC:
		return false, s.activateLocked()
	case voicev1.Control_CONTROL_STOP_MIC:
		wasRinging := s.ringing
		return wasRinging, s.deactivateLocked()
	case voicev1.Control_CONTROL_RING:
		if down.GetEpoch() > s.epoch {
			s.epoch = down.GetEpoch()
		}
		s.hungUpEpoch = 0
		s.ringing = true
		s.streaming = false
		s.callConfirmed = false
		s.listeningExtended = false
		s.activeUntil = time.Time{}
		s.ringFrameIdx = 0
		s.nextRingAt = time.Time{}
		return false, nil
	case voicev1.Control_CONTROL_HOLD:
		s.held = true
	case voicev1.Control_CONTROL_RESUME:
		s.held = false
	case voicev1.Control_CONTROL_CLEAR:
		s.clearQueueLocked(down)
		return true, nil
	}
	return false, nil
}

func (s *voiceSession) clearQueueLocked(down *voicev1.AudioDown) {
	for _, qf := range s.queue {
		s.ackDownSeq = max(s.ackDownSeq, qf.seq)
	}
	s.ackDownSeq = max(s.ackDownSeq, down.GetSeq())
	s.queue = nil
	s.held = false
	s.epoch = max(s.epoch, down.GetEpoch())
	if s.streaming {
		s.extendWindowLocked(s.baseWindowLocked())
	}
}

func (s *voiceSession) baseWindowLocked() time.Duration {
	if s.voice.Wake == nil || s.callConfirmed {
		return voiceCallSafetyWindow
	}
	return voiceIdleWindow
}

func (s *voiceSession) setWindowLocked(d time.Duration) {
	s.streaming = true
	s.activeUntil = s.now().Add(d)
}

func (s *voiceSession) extendWindowLocked(d time.Duration) {
	s.streaming = true
	if until := s.now().Add(d); until.After(s.activeUntil) {
		s.activeUntil = until
	}
}

func (s *voiceSession) extendActiveWindowLocked() {
	s.extendWindowLocked(s.baseWindowLocked())
}

func (s *voiceSession) activateLocked() *bool {
	wasStreaming := s.streaming
	s.ringing = false
	s.ringFrameIdx = 0
	s.nextRingAt = time.Time{}
	s.listeningExtended = false
	s.extendActiveWindowLocked()
	if s.voice.Wake != nil {
		if !wasStreaming {
			active := true
			return &active
		}
		return nil
	}
	if s.callActive {
		return nil
	}
	s.callActive = true
	s.callID++
	select {
	case s.notifyCapture <- struct{}{}:
	default:
	}
	active := true
	return &active
}

func (s *voiceSession) deactivateLocked() *bool {
	wasStreaming := s.streaming
	s.activeUntil = time.Time{}
	s.streaming = false
	s.callConfirmed = false
	s.ringing = false
	s.ringFrameIdx = 0
	s.nextRingAt = time.Time{}
	s.listeningExtended = false
	s.clearPrerollLocked()
	if s.voice.Wake != nil {
		s.voice.Wake.Reset()
		if wasStreaming {
			active := false
			return &active
		}
		return nil
	}
	if s.callCancel != nil {
		s.callCancel()
		s.callCancel = nil
	}
	if !s.callActive {
		return nil
	}
	s.callActive = false
	active := false
	return &active
}

func (s *voiceSession) notifyCallState(active *bool) {
	if active == nil {
		return
	}
	if s.hud != nil {
		if *active {
			s.hud.setCallActive(true)
		} else {
			s.hud.clearCallAndIdle()
		}
	}
	if s.voice.Wake == nil && s.voice.OnActive != nil {
		s.voice.OnActive(*active)
	}
}

func (s *voiceSession) isCallActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callActive
}

func (s *voiceSession) isRinging() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ringing
}

func (s *voiceSession) signalPlay() {
	select {
	case s.notifyPlay <- struct{}{}:
	default:
	}
}

func (s *voiceSession) endCall() {
	s.mu.Lock()
	notifyActive := s.deactivateLocked()
	s.mu.Unlock()
	s.notifyCallState(notifyActive)
}

func (s *voiceSession) endCallIfID(id uint64) {
	s.mu.Lock()
	var notifyActive *bool
	if s.callActive && s.callID == id {
		notifyActive = s.deactivateLocked()
	}
	s.mu.Unlock()
	s.notifyCallState(notifyActive)
}

func (s *voiceSession) popPlayFrame() (downFrame, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.held || len(s.queue) == 0 {
		return downFrame{}, false
	}
	f := s.queue[0]
	s.queue[0] = downFrame{}
	s.queue = s.queue[1:]
	if len(s.queue) == 0 {
		s.queue = nil
	}
	if f.seq > s.ackDownSeq {
		s.ackDownSeq = f.seq
	}
	return f, true
}

func (s *voiceSession) playLoop(ctx context.Context, stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown]) error {
	for {
		if err := s.flushCtrl(stream); err != nil {
			return err
		}
		if f, ok := s.popPlayFrame(); ok {
			if err := s.playOneFrame(ctx, stream, f); err != nil {
				return err
			}
			continue
		}
		pcm, wait, ringing := s.nextRingAction()
		if len(pcm) > 0 {
			if err := s.voice.Player.WritePCM(ctx, pcm); err != nil {
				if ctx.Err() == nil {
					s.reportAudioError("player write", err)
				}
				return err
			}
			continue
		}
		if err := s.waitPlayEvent(ctx, stream, wait, ringing); err != nil {
			return err
		}
	}
}

func (s *voiceSession) shouldPlayRingtoneLocked() bool {
	return s.ringing && s.voice.Wake != nil && !s.voice.DisableRingtone && !s.ctrl.Muted()
}

func (s *voiceSession) nextRingAction() ([]byte, time.Duration, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.shouldPlayRingtoneLocked() {
		return nil, 0, false
	}
	now := time.Now()
	if !s.nextRingAt.IsZero() && now.Before(s.nextRingAt) {
		return nil, s.nextRingAt.Sub(now), true
	}
	frames := s.ringChime()
	idx := s.ringFrameIdx
	if idx < 0 || idx >= len(frames) {
		idx = 0
	}
	pcm := frames[idx]
	if idx+1 < len(frames) {
		s.ringFrameIdx = idx + 1
		s.nextRingAt = now.Add(ringFrameInterval)
	} else {
		s.ringFrameIdx = 0
		interval := s.voice.RingChimeInterval
		if interval <= 0 {
			interval = defaultRingChimeInterval
		}
		s.nextRingAt = now.Add(interval)
	}
	return pcm, 0, true
}

func (s *voiceSession) waitPlayEvent(
	ctx context.Context,
	stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown],
	wait time.Duration,
	timed bool,
) error {
	var timerCh <-chan struct{}
	if timed {
		timerCtx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		timerCh = timerCtx.Done()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case msg := <-s.ctrlCh:
		return s.send(stream, msg)
	case <-s.notifyPlay:
		return nil
	case <-timerCh:
		return ctx.Err()
	}
}

func (s *voiceSession) playOneFrame(ctx context.Context, stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown], f downFrame) error {
	pcm, err := s.voice.Codec.Decode(f.opus)
	if err != nil {
		if ctx.Err() == nil {
			s.reportAudioError("codec decode", err)
		}
		return err
	}
	if err := s.voice.Player.WritePCM(ctx, pcm); err != nil {
		if ctx.Err() == nil {
			s.reportAudioError("player write", err)
		}
		return err
	}
	s.mu.Lock()
	if s.streaming {
		s.extendActiveWindowLocked()
	}
	ep, ack := s.epoch, s.ackDownSeq
	s.mu.Unlock()
	return s.send(stream, &voicev1.AudioUp{Node: s.nodeName, Epoch: ep, AckDownSeq: ack})
}

func (s *voiceSession) flushCtrl(stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown]) error {
	for {
		select {
		case msg := <-s.ctrlCh:
			if err := s.send(stream, msg); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

func (s *voiceSession) enqueueCtrl(msg *voicev1.AudioUp) {
	select {
	case s.ctrlCh <- msg:
		return
	default:
	}
	if msg.GetHangUp() {
		select {
		case <-s.ctrlCh:
		default:
		}
		select {
		case s.ctrlCh <- msg:
		default:
		}
	}
}

func (s *voiceSession) onDemandCaptureLoop(ctx context.Context, stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown]) error {
	for {
		if !s.waitCallActive(ctx) {
			return ctx.Err()
		}
		if err := s.runCallCapture(ctx, stream); err != nil {
			return err
		}
	}
}

func (s *voiceSession) waitCallActive(ctx context.Context) bool {
	for {
		if s.isCallActive() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-s.notifyCapture:
		}
	}
}

func (s *voiceSession) runCallCapture(ctx context.Context, stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown]) error {
	callCtx, callCancel := s.newCallContext(ctx)
	s.mu.Lock()
	if !s.callActive {
		s.mu.Unlock()
		callCancel()
		return nil
	}
	myCallID := s.callID
	s.callCancel = callCancel
	s.mu.Unlock()

	capReader, err := s.voice.Recorder.Capture(callCtx)
	if err != nil {
		callCancel()
		s.endCallIfID(myCallID)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if callCtx.Err() != nil {
			return nil //nolint:nilerr // call ended before capture started; return to idle standby.
		}
		s.reportAudioError("recorder capture", err)
		return err
	}

	readErr := s.readCallFrames(callCtx, myCallID, stream, capReader)
	callCancel()
	closeErr := errors.Join(capReader.Close(), s.voice.Player.Close())
	s.endCallIfID(myCallID)
	if ctx.Err() != nil {
		return errors.Join(readErr, closeErr)
	}
	if callCtx.Err() != nil || errors.Is(readErr, io.EOF) {
		return closeErr
	}
	s.reportAudioError("recorder read", readErr)
	return errors.Join(readErr, closeErr)
}

func (s *voiceSession) newCallContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(ctx)
}

func (s *voiceSession) readCallFrames(
	callCtx context.Context,
	callID uint64,
	stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown],
	r io.Reader,
) error {
	buf := make([]byte, voiceFrameBytes)
	for {
		if s.callExpired(callID) {
			return nil
		}
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		if s.callExpired(callID) {
			return nil
		}
		if s.ctrl.Muted() {
			continue
		}
		if s.hud != nil {
			s.hud.updateMicLevel(s.now(), pcmRMS(buf))
		}
		if err := s.sendFrame(stream, buf, 0); err != nil {
			if callCtx.Err() != nil {
				return nil //nolint:nilerr // call ended while sending uplink frame; return to idle standby.
			}
			return err
		}
	}
}

func (s *voiceSession) callExpired(id uint64) bool {
	var hudPhase HudPhase
	if s.hud != nil {
		hudPhase = s.hud.phase()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.callActive || s.callID != id {
		return true
	}
	if s.now().Before(s.activeUntil) || len(s.queue) > 0 {
		return false
	}
	if hudPhase == HudThinking || hudPhase == HudSpeaking {
		s.extendWindowLocked(max(s.baseWindowLocked(), voiceThinkingWindow))
		return false
	}
	return true
}

func (s *voiceSession) captureLoop(stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown], r io.Reader) error {
	buf := make([]byte, voiceFrameBytes)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		toSend, score := s.processCapturedFrame(buf)
		for i, frame := range toSend {
			frameScore := float32(0)
			if i == 0 {
				frameScore = score
			}
			if err := s.sendFrame(stream, frame, frameScore); err != nil {
				return err
			}
		}
	}
}

func (s *voiceSession) sendFrame(stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown], pcm []byte, score float32) error {
	opus, err := s.voice.Codec.Encode(pcm)
	if err != nil {
		s.reportAudioError("codec encode", err)
		return err
	}
	s.mu.Lock()
	s.seq++
	seq, ep, ack := s.seq, s.epoch, s.ackDownSeq
	s.mu.Unlock()
	msg := &voicev1.AudioUp{
		Node:       s.nodeName,
		Epoch:      ep,
		Seq:        seq,
		OpusFrame:  opus,
		AckDownSeq: ack,
	}
	if score > 0 {
		msg.WakeScore = score
	}
	return s.send(stream, msg)
}

func (s *voiceSession) triggerListen() {
	s.mu.Lock()
	wasRinging := s.ringing
	s.hungUpEpoch = 0
	notifyActive := s.activateLocked()
	s.setWindowLocked(s.baseWindowLocked())
	hadPlayback := len(s.queue) > 0 || s.held || wasRinging
	s.queue = nil
	s.held = false
	s.mu.Unlock()
	if hadPlayback {
		if err := s.voice.Player.Flush(); err != nil {
			s.reportAudioError("player flush", err)
			if s.hud != nil {
				s.hud.setPhase(HudIdle)
			}
		}
	}
	s.signalPlay()
	s.notifyCallState(notifyActive)
}

func (s *voiceSession) stopListen() {
	s.mu.Lock()
	wasActive := s.callActive || s.streaming || s.ringing || len(s.queue) > 0 || s.held
	for _, qf := range s.queue {
		s.ackDownSeq = max(s.ackDownSeq, qf.seq)
	}
	s.queue = nil
	s.held = false
	if wasActive {
		s.hungUpEpoch = s.epoch
	}
	ep, ack := s.epoch, s.ackDownSeq
	notifyActive := s.deactivateLocked()
	s.mu.Unlock()

	if wasActive {
		s.flushAndCloseOnHangUp()
		s.enqueueCtrl(&voicev1.AudioUp{
			Node:       s.nodeName,
			Epoch:      ep,
			AckDownSeq: ack,
			HangUp:     true,
		})
	}
	s.signalPlay()
	s.notifyCallState(notifyActive)
}

func (s *voiceSession) acceptCall() {
	s.mu.Lock()
	wasRinging := s.ringing
	s.hungUpEpoch = 0
	s.ringing = false
	s.callConfirmed = true
	ep := s.epoch
	notifyActive := s.activateLocked()
	s.extendWindowLocked(s.baseWindowLocked())
	s.mu.Unlock()
	if wasRinging {
		s.reportAudioError("player flush", s.voice.Player.Flush())
	}
	s.enqueueCtrl(&voicev1.AudioUp{
		Node:         s.nodeName,
		Epoch:        ep,
		CallAccepted: true,
	})
	s.signalPlay()
	s.notifyCallState(notifyActive)
}

func (s *voiceSession) declineCall() {
	s.mu.Lock()
	s.ringing = false
	for _, qf := range s.queue {
		s.ackDownSeq = max(s.ackDownSeq, qf.seq)
	}
	s.queue = nil
	s.held = false
	s.hungUpEpoch = s.epoch
	ep, ack := s.epoch, s.ackDownSeq
	notifyActive := s.deactivateLocked()
	s.mu.Unlock()
	s.flushAndCloseOnHangUp()
	s.enqueueCtrl(&voicev1.AudioUp{
		Node:         s.nodeName,
		Epoch:        ep,
		AckDownSeq:   ack,
		CallDeclined: true,
	})
	s.signalPlay()
	s.notifyCallState(notifyActive)
}

func (s *voiceSession) flushAndCloseOnHangUp() {
	s.reportAudioError("player flush", s.voice.Player.Flush())
	if s.voice.Wake == nil {
		s.reportAudioError("player close", s.voice.Player.Close())
	}
}

func (s *voiceSession) reportAudioError(prefix string, err error) {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) {
		return
	}
	s.reportError(prefix + ": " + err.Error())
}

func (s *voiceSession) reportError(msg string) {
	clean := cleanClientError(msg)
	if clean == "" {
		return
	}
	s.mu.Lock()
	ep := s.epoch
	s.mu.Unlock()
	s.enqueueCtrl(&voicev1.AudioUp{
		Node:        s.nodeName,
		Epoch:       ep,
		ClientError: clean,
	})
}

func (s *voiceSession) currentHudPhase() HudPhase {
	if s.hud == nil {
		return HudIdle
	}
	return s.hud.phase()
}

func (s *voiceSession) isActiveOrRenewLocked(hudPhase HudPhase) bool {
	if s.now().Before(s.activeUntil) || len(s.queue) > 0 {
		return true
	}
	if s.streaming && (hudPhase == HudThinking || hudPhase == HudSpeaking) {
		s.extendWindowLocked(max(s.baseWindowLocked(), voiceThinkingWindow))
		return true
	}
	return false
}

func (s *voiceSession) processCapturedFrame(pcm []byte) ([][]byte, float32) {
	if s.ctrl.Muted() {
		return nil, 0
	}
	hudPhase := s.currentHudPhase()
	s.mu.Lock()
	if s.ringing {
		s.pushPrerollLocked(pcm)
		s.mu.Unlock()
		return nil, 0
	}
	active := s.isActiveOrRenewLocked(hudPhase)
	now := s.now()
	if active {
		s.mu.Unlock()
		if s.hud != nil {
			s.hud.updateMicLevel(now, pcmRMS(pcm))
		}
		return [][]byte{bytes.Clone(pcm)}, 0
	}
	expired := s.streaming
	s.streaming = false
	s.callConfirmed = false
	s.pushPrerollLocked(pcm)
	score := s.voice.Wake.Feed(pcm)
	if score <= 0 {
		s.mu.Unlock()
		if expired && s.hud != nil {
			s.hud.clearCallAndIdle()
		}
		return nil, 0
	}
	notifyActive := s.activateLocked()
	s.voice.Wake.Reset()
	out := s.drainPrerollLocked()
	s.mu.Unlock()
	s.notifyCallState(notifyActive)
	if s.hud != nil {
		s.hud.setPhase(HudListening)
	}
	return out, score
}

func (s *voiceSession) clearPrerollLocked() {
	s.prerollStart = 0
	s.prerollLen = 0
}

func (s *voiceSession) pushPrerollLocked(pcm []byte) {
	if s.prerollLen < voicePrerollFrames {
		idx := (s.prerollStart + s.prerollLen) % voicePrerollFrames
		s.prerollRing[idx] = append(s.prerollRing[idx][:0], pcm...)
		s.prerollLen++
		return
	}
	idx := s.prerollStart
	s.prerollRing[idx] = append(s.prerollRing[idx][:0], pcm...)
	s.prerollStart = (s.prerollStart + 1) % voicePrerollFrames
}

func (s *voiceSession) drainPrerollLocked() [][]byte {
	if s.prerollLen == 0 {
		return nil
	}
	out := make([][]byte, s.prerollLen)
	for i := range s.prerollLen {
		idx := (s.prerollStart + i) % voicePrerollFrames
		out[i] = bytes.Clone(s.prerollRing[idx])
	}
	s.clearPrerollLocked()
	return out
}

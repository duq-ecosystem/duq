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
	voiceFrameBytes     = 640
	voicePrerollFrames  = 30
	voiceIdleWindow     = 15 * time.Second
	voiceThinkingWindow = 60 * time.Second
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
}

type downFrame struct {
	epoch uint64
	seq   uint64
	opus  []byte
}

type voiceSession struct {
	nodeName       string
	voice          *Voice
	ctrl           *VoiceController
	hud            *hudState
	now            func() time.Time
	mu             sync.Mutex
	epoch          uint64
	seq            uint64
	ackDownSeq     uint64
	held           bool
	streaming      bool
	serverPhase    voicev1.HudPhase
	activeUntil    time.Time
	thinkingUntil  time.Time
	callActive     bool
	callID         uint64
	callCancel     context.CancelFunc
	preroll        [][]byte
	queue          []downFrame
	notifyPlay     chan struct{}
	notifyCapture  chan struct{}
	notifyDeadline chan struct{}
	sendMu         sync.Mutex
}

func newVoiceSession(nodeName string, v *Voice, ctrl *VoiceController, hud *hudState) *voiceSession {
	now := v.Now
	if now == nil {
		now = time.Now
	}
	return &voiceSession{
		nodeName:       nodeName,
		voice:          v,
		ctrl:           ctrl,
		hud:            hud,
		now:            now,
		epoch:          1,
		notifyPlay:     make(chan struct{}, 1),
		notifyCapture:  make(chan struct{}, 1),
		notifyDeadline: make(chan struct{}, 1),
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
	s.seq = 0
	s.ackDownSeq = 0
	s.held = false
	s.streaming = false
	s.serverPhase = voicev1.HudPhase_HUD_PHASE_UNSPECIFIED
	s.queue = nil
	s.preroll = nil
	s.activeUntil = time.Time{}
	s.thinkingUntil = time.Time{}
	s.callActive = false
	s.callID = 0
	if s.callCancel != nil {
		s.callCancel()
		s.callCancel = nil
	}
	s.mu.Unlock()
	if s.hud != nil {
		s.hud.setPhase(HudIdle)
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
	if s.hud != nil && down.GetHud() != nil {
		s.hud.applyProto(down.GetHud())
	}
	s.mu.Lock()
	if down.GetEpoch() > 0 && down.GetEpoch() < s.epoch {
		s.mu.Unlock()
		return false
	}
	flushed, notifyActive := s.applyDownLocked(down)
	s.mu.Unlock()
	s.notifyCallState(notifyActive)
	return flushed
}

func (s *voiceSession) applyDownLocked(down *voicev1.AudioDown) (bool, *bool) {
	flushed, notifyActive := s.applyDownControlLocked(down)
	s.applyHudPhaseLocked(down.GetHud())
	if len(down.GetOpusFrame()) > 0 && down.GetControl() != voicev1.Control_CONTROL_CLEAR {
		if down.GetEpoch() > s.epoch {
			s.epoch = down.GetEpoch()
		}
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

func (s *voiceSession) isWaitingServerLocked() bool {
	return s.serverPhase == voicev1.HudPhase_HUD_PHASE_THINKING ||
		s.serverPhase == voicev1.HudPhase_HUD_PHASE_SPEAKING
}

func (s *voiceSession) applyHudPhaseLocked(hud *voicev1.HudState) {
	if hud == nil || hud.GetPhase() == voicev1.HudPhase_HUD_PHASE_UNSPECIFIED {
		return
	}
	wasWaiting := s.isWaitingServerLocked()
	s.serverPhase = hud.GetPhase()
	if s.isWaitingServerLocked() {
		s.thinkingUntil = s.now().Add(voiceThinkingWindow)
	} else {
		s.thinkingUntil = time.Time{}
	}
	if s.isConversationActiveLocked() || (s.serverPhase == voicev1.HudPhase_HUD_PHASE_IDLE && wasWaiting && (s.callActive || s.streaming)) {
		s.extendActiveWindowLocked()
	}
	select {
	case s.notifyDeadline <- struct{}{}:
	default:
	}
}

func (s *voiceSession) applyDownControlLocked(down *voicev1.AudioDown) (bool, *bool) {
	switch down.GetControl() {
	case voicev1.Control_CONTROL_UNSPECIFIED:
	case voicev1.Control_CONTROL_START_MIC:
		return false, s.activateLocked()
	case voicev1.Control_CONTROL_STOP_MIC:
		return false, s.deactivateLocked()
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
		if qf.seq > s.ackDownSeq {
			s.ackDownSeq = qf.seq
		}
	}
	if down.GetSeq() > s.ackDownSeq {
		s.ackDownSeq = down.GetSeq()
	}
	s.queue = nil
	s.held = false
	s.thinkingUntil = time.Time{}
	if down.GetEpoch() > s.epoch {
		s.epoch = down.GetEpoch()
	}
	if s.callActive || s.streaming {
		s.extendActiveWindowLocked()
	}
}

func (s *voiceSession) extendActiveWindowLocked() {
	s.streaming = true
	until := s.now().Add(voiceIdleWindow)
	if until.After(s.activeUntil) {
		s.activeUntil = until
		select {
		case s.notifyDeadline <- struct{}{}:
		default:
		}
	}
}

func (s *voiceSession) isConversationActiveLocked() bool {
	if s.voice.Wake == nil && !s.callActive {
		return false
	}
	now := s.now()
	if now.Before(s.activeUntil) || len(s.queue) > 0 {
		return true
	}
	return s.isWaitingServerLocked() && now.Before(s.thinkingUntil)
}

func (s *voiceSession) activateLocked() *bool {
	s.extendActiveWindowLocked()
	if s.voice.Wake != nil || s.callActive {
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
	s.activeUntil = time.Time{}
	s.thinkingUntil = time.Time{}
	s.streaming = false
	s.serverPhase = voicev1.HudPhase_HUD_PHASE_IDLE
	s.preroll = nil
	if s.voice.Wake != nil {
		s.voice.Wake.Reset()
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
		s.hud.setCallActive(*active)
		if !*active {
			s.hud.setPhase(HudIdle)
		}
	}
	if s.voice.OnActive != nil {
		s.voice.OnActive(*active)
	}
}

func (s *voiceSession) isCallActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callActive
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
	s.queue = s.queue[1:]
	if f.seq > s.ackDownSeq {
		s.ackDownSeq = f.seq
	}
	return f, true
}

func (s *voiceSession) playLoop(ctx context.Context, stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown]) error {
	for {
		f, ok := s.popPlayFrame()
		if !ok {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-s.notifyPlay:
				continue
			}
		}
		pcm, err := s.voice.Codec.Decode(f.opus)
		if err != nil {
			return err
		}
		if err := s.voice.Player.WritePCM(ctx, pcm); err != nil {
			return err
		}
		s.mu.Lock()
		if s.callActive || s.streaming {
			s.extendActiveWindowLocked()
		}
		ep, ack := s.epoch, s.ackDownSeq
		s.mu.Unlock()
		if err := s.send(stream, &voicev1.AudioUp{Node: s.nodeName, Epoch: ep, AckDownSeq: ack}); err != nil {
			return err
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
		return err
	}

	if s.voice.Now == nil {
		go s.watchCallExpiry(callCtx, callCancel, myCallID)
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
	return errors.Join(readErr, closeErr)
}

func (s *voiceSession) newCallContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(ctx)
}

func (s *voiceSession) callExpiryDeadline(id uint64) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.callActive || s.callID != id {
		return time.Time{}
	}
	deadline := s.activeUntil
	if s.isWaitingServerLocked() && s.thinkingUntil.After(deadline) {
		deadline = s.thinkingUntil
	}
	if len(s.queue) > 0 {
		qDeadline := s.now().Add(voiceIdleWindow)
		if qDeadline.After(deadline) {
			deadline = qDeadline
		}
	}
	return deadline
}

func (s *voiceSession) watchCallExpiry(callCtx context.Context, callCancel context.CancelFunc, id uint64) {
	for {
		deadline := s.callExpiryDeadline(id)
		if deadline.IsZero() {
			callCancel()
			return
		}
		waitCtx, waitCancel := context.WithDeadline(callCtx, deadline)
		select {
		case <-callCtx.Done():
			waitCancel()
			return
		case <-s.notifyDeadline:
			waitCancel()
		case <-waitCtx.Done():
			waitCancel()
			if s.callExpired(id) {
				callCancel()
				return
			}
		}
	}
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
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.callActive || s.callID != id || !s.isConversationActiveLocked()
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
	notifyActive := s.activateLocked()
	s.mu.Unlock()
	s.notifyCallState(notifyActive)
}

func (s *voiceSession) stopListen() {
	s.endCall()
}

func (s *voiceSession) processCapturedFrame(pcm []byte) ([][]byte, float32) {
	if s.ctrl.Muted() {
		return nil, 0
	}
	s.mu.Lock()
	active := s.isConversationActiveLocked()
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
	s.preroll = append(s.preroll, bytes.Clone(pcm))
	if len(s.preroll) > voicePrerollFrames {
		s.preroll = s.preroll[len(s.preroll)-voicePrerollFrames:]
	}
	score := s.voice.Wake.Feed(pcm)
	if score <= 0 {
		s.mu.Unlock()
		if expired && s.hud != nil {
			s.hud.setPhase(HudIdle)
		}
		return nil, 0
	}
	s.activateLocked()
	s.voice.Wake.Reset()
	out := s.preroll
	s.preroll = nil
	s.mu.Unlock()
	if s.hud != nil {
		s.hud.setPhase(HudListening)
	}
	return out, score
}

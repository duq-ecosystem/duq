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
	voiceFrameBytes    = 640
	voicePrerollFrames = 30
	voiceIdleWindow    = 15 * time.Second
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
}

type downFrame struct {
	epoch uint64
	seq   uint64
	opus  []byte
}

type voiceSession struct {
	nodeName    string
	voice       *Voice
	ctrl        *VoiceController
	hud         *hudState
	now         func() time.Time
	mu          sync.Mutex
	epoch       uint64
	seq         uint64
	ackDownSeq  uint64
	held        bool
	activeUntil time.Time
	preroll     [][]byte
	queue       []downFrame
	notifyPlay  chan struct{}
	sendMu      sync.Mutex
}

func newVoiceSession(nodeName string, v *Voice, ctrl *VoiceController, hud *hudState) *voiceSession {
	now := v.Now
	if now == nil {
		now = time.Now
	}
	return &voiceSession{
		nodeName:   nodeName,
		voice:      v,
		ctrl:       ctrl,
		hud:        hud,
		now:        now,
		epoch:      1,
		notifyPlay: make(chan struct{}, 1),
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
	s.mu.Lock()
	s.epoch = 1
	s.seq = 0
	s.ackDownSeq = 0
	s.held = false
	s.queue = nil
	s.preroll = nil
	s.mu.Unlock()

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.Stream(streamCtx, grpc.WaitForReady(true))
	if err != nil {
		return false, err
	}
	if err := s.send(stream, &voicev1.AudioUp{Node: s.nodeName, Epoch: 1, Seq: 0}); err != nil {
		return false, err
	}
	capReader, err := s.voice.Recorder.Capture(streamCtx)
	if err != nil {
		return false, err
	}

	errCh := make(chan error, 3)
	go func() { errCh <- s.recvLoop(stream) }()
	go func() { errCh <- s.playLoop(streamCtx, stream) }()
	go func() { errCh <- s.captureLoop(stream, capReader) }()

	select {
	case err = <-errCh:
	case <-streamCtx.Done():
		err = streamCtx.Err()
	}
	cancel()
	err = errors.Join(err, capReader.Close(), s.voice.Player.Close(), <-errCh, <-errCh)
	return true, err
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
	defer s.mu.Unlock()
	if down.GetEpoch() > 0 && down.GetEpoch() < s.epoch {
		return false
	}
	flushed := s.applyDownControlLocked(down)
	if len(down.GetOpusFrame()) > 0 && down.GetControl() != voicev1.Control_CONTROL_CLEAR {
		if down.GetEpoch() > s.epoch {
			s.epoch = down.GetEpoch()
		}
		s.activateLocked()
		s.queue = append(s.queue, downFrame{
			epoch: down.GetEpoch(),
			seq:   down.GetSeq(),
			opus:  bytes.Clone(down.GetOpusFrame()),
		})
	}
	return flushed
}

func (s *voiceSession) applyDownControlLocked(down *voicev1.AudioDown) bool {
	switch down.GetControl() {
	case voicev1.Control_CONTROL_UNSPECIFIED:
	case voicev1.Control_CONTROL_START_MIC:
		s.activateLocked()
	case voicev1.Control_CONTROL_STOP_MIC:
		s.activeUntil = time.Time{}
		s.preroll = nil
		if s.voice.Wake != nil {
			s.voice.Wake.Reset()
		}
	case voicev1.Control_CONTROL_HOLD:
		s.held = true
	case voicev1.Control_CONTROL_RESUME:
		s.held = false
	case voicev1.Control_CONTROL_CLEAR:
		s.queue = nil
		s.held = false
		s.epoch = max(s.epoch+1, down.GetEpoch())
		return true
	}
	return false
}

func (s *voiceSession) activateLocked() {
	until := s.now().Add(voiceIdleWindow)
	if until.After(s.activeUntil) {
		s.activeUntil = until
	}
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
		ep, ack := s.epoch, s.ackDownSeq
		s.mu.Unlock()
		if err := s.send(stream, &voicev1.AudioUp{Node: s.nodeName, Epoch: ep, AckDownSeq: ack}); err != nil {
			return err
		}
	}
}

func (s *voiceSession) captureLoop(stream grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown], r io.Reader) error {
	buf := make([]byte, voiceFrameBytes)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			return err
		}
		toSend, score := s.processCapturedFrame(buf)
		for i, frame := range toSend {
			opus, err := s.voice.Codec.Encode(frame)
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
			if i == 0 && score > 0 {
				msg.WakeScore = score
			}
			if err := s.send(stream, msg); err != nil {
				return err
			}
		}
	}
}

func (s *voiceSession) triggerListen() {
	s.mu.Lock()
	s.activateLocked()
	s.mu.Unlock()
}

func (s *voiceSession) stopListen() {
	s.mu.Lock()
	s.activeUntil = time.Time{}
	s.preroll = nil
	if s.voice.Wake != nil {
		s.voice.Wake.Reset()
	}
	s.mu.Unlock()
}

func (s *voiceSession) processCapturedFrame(pcm []byte) ([][]byte, float32) {
	if s.ctrl.Muted() {
		return nil, 0
	}
	s.mu.Lock()
	active := s.voice.Wake == nil || s.now().Before(s.activeUntil) || len(s.queue) > 0
	now := s.now()
	if active {
		s.mu.Unlock()
		if s.hud != nil {
			s.hud.updateMicLevel(now, pcmRMS(pcm))
		}
		return [][]byte{bytes.Clone(pcm)}, 0
	}
	defer s.mu.Unlock()
	s.preroll = append(s.preroll, bytes.Clone(pcm))
	if len(s.preroll) > voicePrerollFrames {
		s.preroll = s.preroll[len(s.preroll)-voicePrerollFrames:]
	}
	score := s.voice.Wake.Feed(pcm)
	if score <= 0 {
		return nil, 0
	}
	s.activateLocked()
	s.voice.Wake.Reset()
	out := s.preroll
	s.preroll = nil
	if s.hud != nil {
		s.hud.setPhase(HudListening)
	}
	return out, score
}

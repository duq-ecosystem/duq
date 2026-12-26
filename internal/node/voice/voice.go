//go:build linux && cgo

// Package voice provides native PipeWire echo-cancel audio, CGO libopus framing, and ONNX openWakeWord detection for duq-node.
package voice

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/node"
)

// Config configures native Linux voice capture, playback, Opus codec, and wake-word detection.
type Config struct {
	WakeDir       string
	WakeThreshold float32
	OnnxLib       string
}

// Open verifies PipeWire echo-cancel nodes, loads libopus.so.0 and ONNX wake-word models, and returns a node.Voice.
func Open(ctx context.Context, cfg Config) (*node.Voice, func() error, error) {
	return openWith(ctx, cfg, ListPipeWireNodes, NewOpusCodec, NewWakeWord)
}

func openWith(
	ctx context.Context,
	cfg Config,
	listNodes func(context.Context) ([]string, error),
	newCodec func(...string) (*OpusCodec, error),
	newWake func(string, string, float32) (*WakeWord, error),
) (*node.Voice, func() error, error) {
	nodes, err := listNodes(ctx)
	if err != nil {
		return nil, nil, err
	}
	capture, playback, err := ResolveTargets(nodes)
	if err != nil {
		return nil, nil, err
	}
	codec, err := newCodec()
	if err != nil {
		return nil, nil, err
	}
	wake, err := newWake(cfg.OnnxLib, cfg.WakeDir, cfg.WakeThreshold)
	if err != nil {
		return nil, nil, errors.Join(err, codec.Close())
	}
	player := &PipeWirePlayer{Target: playback}
	v := &node.Voice{
		Recorder: &PipeWireRecorder{Target: capture},
		Player:   player,
		Codec:    codec,
		Wake:     wake,
	}
	cleanup := func() error {
		return errors.Join(player.Close(), wake.Close(), codec.Close())
	}
	return v, cleanup, nil
}

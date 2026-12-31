//go:build linux && cgo

package voice

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/pkg/node"
)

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

//go:build windows && amd64

package voice

import (
	"context"
	"errors"
	"os"

	"github.com/duq-ecosystem/duq/pkg/node"
)

// Open loads opus.dll and onnxruntime.dll wake-word models and wires WASAPI communications capture and playback.
func Open(ctx context.Context, cfg Config) (*node.Voice, func() error, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}
	return openWindowsWith(ctx, cfg, exe, NewOpusCodec, NewWakeWord, NewWasapiRecorder, NewWasapiPlayer)
}

func openWindowsWith(
	_ context.Context,
	cfg Config,
	exePath string,
	newCodec func(...string) (*OpusCodec, error),
	newWake func(string, string, float32) (*WakeWord, error),
	newRecorder func() *WasapiRecorder,
	newPlayer func() *WasapiPlayer,
) (*node.Voice, func() error, error) {
	codec, err := newCodec(ResolveWindowsOpusPaths(cfg.OnnxLib, exePath)...)
	if err != nil {
		return nil, nil, err
	}
	wake, err := newWake(cfg.OnnxLib, cfg.WakeDir, cfg.WakeThreshold)
	if err != nil {
		return nil, nil, errors.Join(err, codec.Close())
	}
	player := newPlayer()
	v := &node.Voice{
		Recorder: newRecorder(),
		Player:   player,
		Codec:    codec,
		Wake:     wake,
	}
	cleanup := func() error {
		return errors.Join(player.Close(), wake.Close(), codec.Close())
	}
	return v, cleanup, nil
}

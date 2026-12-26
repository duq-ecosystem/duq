//go:build !linux || !cgo

// Package voice provides native voice capture, playback, Opus codec, and wake-word detection for duq-node.
package voice

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/node"
)

// Config configures native voice capture, playback, Opus codec, and wake-word detection.
type Config struct {
	WakeDir       string
	WakeThreshold float32
	OnnxLib       string
}

// Open reports that native PipeWire voice audio is not available on non-Linux or non-CGO targets.
func Open(context.Context, Config) (*node.Voice, func() error, error) {
	return nil, nil, errors.New("voice: native audio requires linux and cgo")
}

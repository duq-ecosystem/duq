//go:build windows && amd64

package voice

import (
	"errors"
	"testing"
)

func TestOpenWindowsWithAndMissingDLLs(t *testing.T) {
	t.Parallel()

	if _, err := NewOpusCodec(`C:\nonexistent\opus.dll`); err == nil {
		t.Fatal("NewOpusCodec(nonexistent) succeeded, want error")
	}
	if _, err := NewWakeWord(`C:\nonexistent\onnxruntime.dll`, t.TempDir(), 0.5); err == nil {
		t.Fatal("NewWakeWord(nonexistent) succeeded, want error")
	}

	if _, _, err := openWindowsWith(
		t.Context(),
		Config{},
		`C:\bin\duq-node.exe`,
		func(...string) (*OpusCodec, error) { return nil, errors.New("codec err") },
		NewWakeWord,
		NewWasapiRecorder,
		NewWasapiPlayer,
	); err == nil {
		t.Fatal("openWindowsWith(codecErr) succeeded, want error")
	}

	if _, _, err := openWindowsWith(
		t.Context(),
		Config{},
		`C:\bin\duq-node.exe`,
		func(...string) (*OpusCodec, error) { return &OpusCodec{}, nil },
		func(string, string, float32) (*WakeWord, error) { return nil, errors.New("wake err") },
		NewWasapiRecorder,
		NewWasapiPlayer,
	); err == nil {
		t.Fatal("openWindowsWith(wakeErr) succeeded, want error")
	}

	v, cleanup, err := openWindowsWith(
		t.Context(),
		Config{OnnxLib: `C:\voice\lib\onnxruntime.dll`, WakeDir: `C:\voice\wake`, WakeThreshold: 0.5},
		`C:\bin\duq-node.exe`,
		func(paths ...string) (*OpusCodec, error) {
			if len(paths) == 0 {
				return nil, errors.New("empty opus search paths")
			}
			return &OpusCodec{}, nil
		},
		func(string, string, float32) (*WakeWord, error) { return &WakeWord{}, nil },
		NewWasapiRecorder,
		NewWasapiPlayer,
	)
	if err != nil || v == nil || cleanup == nil {
		t.Fatalf("openWindowsWith(ok) = (%v, %v, %v)", v, cleanup != nil, err)
	}
	if err := cleanup(); err != nil {
		t.Fatalf("cleanup() error = %v", err)
	}
}

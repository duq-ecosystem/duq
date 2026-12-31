//go:build (linux && cgo) || (windows && amd64)

package voice

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// OpusBinding holds dynamically resolved libopus C entry points and call dispatcher without CGO.
type OpusBinding struct {
	Call           NativeCallFunc
	CloseLib       func() error
	EncoderCreate  uintptr
	Encode         uintptr
	EncoderDestroy uintptr
	DecoderCreate  uintptr
	Decode         uintptr
	DecoderDestroy uintptr
}

// ResolveWindowsOpusPaths returns ordered candidate paths for opus.dll on Windows.
func ResolveWindowsOpusPaths(onnxLib, exePath string, explicit ...string) []string {
	if len(explicit) > 0 {
		return explicit
	}
	var out []string
	add := func(p string) {
		if p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	if lib := strings.TrimSpace(onnxLib); lib != "" {
		add(filepath.Join(filepath.Dir(lib), "opus.dll"))
	}
	if exe := strings.TrimSpace(exePath); exe != "" {
		add(filepath.Join(filepath.Dir(exe), "opus.dll"))
	}
	add("opus.dll")
	return out
}

// OpusDLLCodec encodes and decodes 20 ms 16 kHz mono Opus frames via dynamic function pointers without CGO.
type OpusDLLCodec struct {
	mu   sync.Mutex
	bind OpusBinding
	enc  uintptr
	dec  uintptr
}

// NewOpusDLLCodec initializes VOIP encoder and decoder instances over an OpusBinding.
func NewOpusDLLCodec(bind OpusBinding) (*OpusDLLCodec, error) {
	if !bind.valid() {
		return nil, closeBindOnErr(bind.CloseLib, errors.New("opus: incomplete symbol binding"))
	}
	var encErr int32
	enc := bind.Call(bind.EncoderCreate, valArg(sampleRate), valArg(1), valArg(opusAppVOIP), ptrArg(&encErr))
	if enc == 0 || encErr != 0 {
		return nil, closeBindOnErr(bind.CloseLib, fmt.Errorf("opus_encoder_create failed: %d", encErr))
	}
	var decErr int32
	dec := bind.Call(bind.DecoderCreate, valArg(sampleRate), valArg(1), ptrArg(&decErr))
	if dec == 0 || decErr != 0 {
		bind.Call(bind.EncoderDestroy, valArg(enc))
		return nil, closeBindOnErr(bind.CloseLib, fmt.Errorf("opus_decoder_create failed: %d", decErr))
	}
	return &OpusDLLCodec{bind: bind, enc: enc, dec: dec}, nil
}

func (b OpusBinding) valid() bool {
	return b.Call != nil &&
		b.EncoderCreate != 0 && b.Encode != 0 && b.EncoderDestroy != 0 &&
		b.DecoderCreate != 0 && b.Decode != 0 && b.DecoderDestroy != 0
}

// Encode encodes one 640-byte (20 ms, 16 kHz mono s16le) PCM frame into Opus.
func (c *OpusDLLCodec) Encode(pcm []byte) ([]byte, error) {
	if len(pcm) != frameBytes {
		return nil, fmt.Errorf("opus encode: got %d bytes, want %d", len(pcm), frameBytes)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.enc == 0 {
		return nil, errors.New("opus encoder closed")
	}
	out := make([]byte, maxOpusBytes)
	r := c.bind.Call(
		c.bind.Encode,
		valArg(c.enc),
		ptrArg(&pcm[0]),
		valArg(frameSamples),
		ptrArg(&out[0]),
		valArg(maxOpusBytes),
	)
	n := int32(r) //nolint:gosec // C opus_int32 signed return value in low 32 bits.
	if n < 0 || int(n) > len(out) {
		return nil, fmt.Errorf("opus_encode failed: %d", n)
	}
	return out[:n], nil
}

// Decode decodes one Opus packet into 640 bytes (20 ms, 16 kHz mono s16le) PCM.
func (c *OpusDLLCodec) Decode(opus []byte) ([]byte, error) {
	if len(opus) == 0 {
		return nil, errors.New("opus decode: empty packet")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dec == 0 {
		return nil, errors.New("opus decoder closed")
	}
	pcm := make([]byte, frameBytes)
	r := c.bind.Call(
		c.bind.Decode,
		valArg(c.dec),
		ptrArg(&opus[0]),
		valArg(uintptr(len(opus))),
		ptrArg(&pcm[0]),
		valArg(frameSamples),
		valArg(0),
	)
	n := int32(r) //nolint:gosec // C int signed return value in low 32 bits.
	if n < 0 || int(n) > frameSamples {
		return nil, fmt.Errorf("opus_decode failed: %d", n)
	}
	return pcm[:int(n)*2], nil
}

// Close releases encoder, decoder, and underlying DLL handle.
func (c *OpusDLLCodec) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.enc != 0 {
		c.bind.Call(c.bind.EncoderDestroy, valArg(c.enc))
		c.enc = 0
	}
	if c.dec != 0 {
		c.bind.Call(c.bind.DecoderDestroy, valArg(c.dec))
		c.dec = 0
	}
	if c.bind.CloseLib != nil {
		closeFn := c.bind.CloseLib
		c.bind.CloseLib = nil
		return closeFn()
	}
	return nil
}

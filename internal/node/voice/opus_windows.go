//go:build windows && amd64

package voice

import (
	"errors"
	"fmt"
	"os"
)

// OpusCodec encodes and decodes 20 ms 16 kHz mono Opus frames via opus.dll without CGO.
type OpusCodec = OpusDLLCodec

// NewOpusCodec loads opus.dll from explicit or default Windows candidate paths and initializes VOIP state.
func NewOpusCodec(paths ...string) (*OpusCodec, error) {
	if len(paths) == 0 {
		exe, err := os.Executable()
		if err != nil {
			exe = ""
		}
		paths = ResolveWindowsOpusPaths("", exe)
	}
	var lastErr error
	for _, p := range paths {
		bind, err := loadOpusWinDLL(p)
		if err == nil {
			return NewOpusDLLCodec(bind)
		}
		lastErr = err
	}
	return nil, fmt.Errorf("load opus.dll: %w", lastErr)
}

func loadOpusWinDLL(path string) (OpusBinding, error) {
	dll, err := loadWinDLL(path)
	if err != nil {
		return OpusBinding{}, err
	}
	encCreate, err1 := dll.proc("opus_encoder_create")
	encEncode, err2 := dll.proc("opus_encode")
	encDestroy, err3 := dll.proc("opus_encoder_destroy")
	decCreate, err4 := dll.proc("opus_decoder_create")
	decDecode, err5 := dll.proc("opus_decode")
	decDestroy, err6 := dll.proc("opus_decoder_destroy")
	if symErr := errors.Join(err1, err2, err3, err4, err5, err6); symErr != nil {
		return OpusBinding{}, errors.Join(symErr, dll.close())
	}
	return OpusBinding{
		Call:           winSyscallN,
		CloseLib:       dll.close,
		EncoderCreate:  encCreate,
		Encode:         encEncode,
		EncoderDestroy: encDestroy,
		DecoderCreate:  decCreate,
		Decode:         decDecode,
		DecoderDestroy: decDestroy,
	}, nil
}

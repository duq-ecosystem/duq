//go:build linux && cgo

package voice

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

typedef struct OpusEncoder OpusEncoder;
typedef struct OpusDecoder OpusDecoder;

typedef OpusEncoder* (*opus_encoder_create_fn)(int32_t Fs, int channels, int application, int *error);
typedef int32_t (*opus_encode_fn)(OpusEncoder *st, const int16_t *pcm, int frame_size, unsigned char *data, int32_t max_data_bytes);
typedef void (*opus_encoder_destroy_fn)(OpusEncoder *st);

typedef OpusDecoder* (*opus_decoder_create_fn)(int32_t Fs, int channels, int *error);
typedef int (*opus_decode_fn)(OpusDecoder *st, const unsigned char *data, int32_t len, int16_t *pcm, int frame_size, int decode_fec);
typedef void (*opus_decoder_destroy_fn)(OpusDecoder *st);

typedef struct {
	void *lib;
	opus_encoder_create_fn enc_create;
	opus_encode_fn enc_encode;
	opus_encoder_destroy_fn enc_destroy;
	opus_decoder_create_fn dec_create;
	opus_decode_fn dec_decode;
	opus_decoder_destroy_fn dec_destroy;
} duq_opus_api;

static int duq_opus_load_path(duq_opus_api *api, const char *path, const char **err_msg) {
	void *lib = dlopen(path, RTLD_LAZY | RTLD_LOCAL);
	if (lib == NULL) {
		*err_msg = dlerror();
		return -1;
	}
	api->lib = lib;
	api->enc_create = (opus_encoder_create_fn)dlsym(lib, "opus_encoder_create");
	api->enc_encode = (opus_encode_fn)dlsym(lib, "opus_encode");
	api->enc_destroy = (opus_encoder_destroy_fn)dlsym(lib, "opus_encoder_destroy");
	api->dec_create = (opus_decoder_create_fn)dlsym(lib, "opus_decoder_create");
	api->dec_decode = (opus_decode_fn)dlsym(lib, "opus_decode");
	api->dec_destroy = (opus_decoder_destroy_fn)dlsym(lib, "opus_decoder_destroy");
	if (!api->enc_create || !api->enc_encode || !api->enc_destroy ||
	    !api->dec_create || !api->dec_decode || !api->dec_destroy) {
		*err_msg = "missing libopus symbols";
		dlclose(lib);
		api->lib = NULL;
		return -1;
	}
	return 0;
}

static OpusEncoder* duq_opus_enc_new(duq_opus_api *api, int32_t rate, int ch, int app, int *err) {
	return api->enc_create(rate, ch, app, err);
}

static int32_t duq_opus_enc(duq_opus_api *api, OpusEncoder *st, const void *pcm, int frame_size, void *out, int32_t max_out) {
	return api->enc_encode(st, (const int16_t*)pcm, frame_size, (unsigned char*)out, max_out);
}

static void duq_opus_enc_free(duq_opus_api *api, OpusEncoder *st) {
	if (st) api->enc_destroy(st);
}

static OpusDecoder* duq_opus_dec_new(duq_opus_api *api, int32_t rate, int ch, int *err) {
	return api->dec_create(rate, ch, err);
}

static int duq_opus_dec(duq_opus_api *api, OpusDecoder *st, const void *in, int32_t in_len, void *pcm, int frame_size) {
	return api->dec_decode(st, (const unsigned char*)in, in_len, (int16_t*)pcm, frame_size, 0);
}

static void duq_opus_dec_free(duq_opus_api *api, OpusDecoder *st) {
	if (st) api->dec_destroy(st);
}

static void duq_opus_unload(duq_opus_api *api) {
	if (api->lib) {
		dlclose(api->lib);
		api->lib = NULL;
	}
}
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

const (
	sampleRate   = 16000
	frameSamples = 320 // 20 ms @ 16 kHz mono
	frameBytes   = frameSamples * 2
	opusAppVOIP  = 2048
	maxOpusBytes = 4000
)

// OpusCodec encodes and decodes 20 ms 16 kHz mono Opus frames via libopus.so.0.
type OpusCodec struct {
	mu  sync.Mutex
	api C.duq_opus_api
	enc *C.OpusEncoder
	dec *C.OpusDecoder
}

// NewOpusCodec dynamically loads libopus.so.0 (or explicit paths) and initializes VOIP encoder/decoder state.
func NewOpusCodec(paths ...string) (*OpusCodec, error) {
	if len(paths) == 0 {
		paths = []string{"libopus.so.0", "libopus.so"}
	}
	c := &OpusCodec{}
	api := &c.api
	var lastErr string
	loaded := false
	for _, p := range paths {
		cPath := C.CString(p)
		var errMsg *C.char
		rc := C.duq_opus_load_path(api, cPath, &errMsg) //nolint:gocritic // cgo pointer checks trigger false-positive dupSubExpr.
		C.free(unsafe.Pointer(cPath))
		if rc == 0 {
			loaded = true
			break
		}
		lastErr = C.GoString(errMsg)
	}
	if !loaded {
		return nil, fmt.Errorf("load libopus: %s", lastErr)
	}
	var encErr, decErr C.int
	c.enc = C.duq_opus_enc_new(api, sampleRate, 1, opusAppVOIP, &encErr)
	if c.enc == nil || encErr != 0 {
		C.duq_opus_unload(api)
		return nil, fmt.Errorf("opus_encoder_create failed: %d", int(encErr))
	}
	c.dec = C.duq_opus_dec_new(api, sampleRate, 1, &decErr)
	if c.dec == nil || decErr != 0 {
		C.duq_opus_enc_free(api, c.enc)
		C.duq_opus_unload(api)
		return nil, fmt.Errorf("opus_decoder_create failed: %d", int(decErr))
	}
	return c, nil
}

// Encode encodes one 640-byte (20 ms, 16 kHz mono s16le) PCM frame into Opus.
func (c *OpusCodec) Encode(pcm []byte) ([]byte, error) {
	if len(pcm) != frameBytes {
		return nil, fmt.Errorf("opus encode: got %d bytes, want %d", len(pcm), frameBytes)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.enc == nil {
		return nil, errors.New("opus encoder closed")
	}
	out := make([]byte, maxOpusBytes)
	n := C.duq_opus_enc(&c.api, c.enc, unsafe.Pointer(&pcm[0]), frameSamples, unsafe.Pointer(&out[0]), maxOpusBytes) //nolint:gocritic // cgo pointer checks trigger false-positive dupSubExpr.
	if n < 0 {
		return nil, fmt.Errorf("opus_encode failed: %d", int(n))
	}
	return out[:n], nil
}

// Decode decodes one Opus packet into 640 bytes (20 ms, 16 kHz mono s16le) PCM.
func (c *OpusCodec) Decode(opus []byte) ([]byte, error) {
	if len(opus) == 0 {
		return nil, errors.New("opus decode: empty packet")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dec == nil {
		return nil, errors.New("opus decoder closed")
	}
	pcm := make([]byte, frameBytes)
	n := C.duq_opus_dec(&c.api, c.dec, unsafe.Pointer(&opus[0]), C.int32_t(len(opus)), unsafe.Pointer(&pcm[0]), frameSamples) //nolint:gocritic // cgo pointer checks trigger false-positive dupSubExpr.
	if n < 0 {
		return nil, fmt.Errorf("opus_decode failed: %d", int(n))
	}
	return pcm[:n*2], nil
}

// Close releases encoder, decoder, and shared library handle.
func (c *OpusCodec) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	C.duq_opus_enc_free(&c.api, c.enc) //nolint:gocritic // cgo pointer checks trigger false-positive dupSubExpr.
	C.duq_opus_dec_free(&c.api, c.dec) //nolint:gocritic // cgo pointer checks trigger false-positive dupSubExpr.
	c.enc = nil
	c.dec = nil
	C.duq_opus_unload(&c.api) //nolint:gocritic // cgo pointer checks trigger false-positive dupSubExpr.
	return nil
}

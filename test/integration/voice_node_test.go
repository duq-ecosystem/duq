package integration

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	nodevoice "github.com/duq-ecosystem/duq/internal/node/voice"
)

func TestOpusCodecDynamicLoadRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stubSo := filepath.Join(dir, "libstubopus.so")
	cSrc := `
#include <stdint.h>
#include <stdlib.h>
void *opus_encoder_create(int32_t fs, int ch, int app, int *err) { *err = 0; return malloc(4); }
int32_t opus_encode(void *st, const int16_t *pcm, int fs, unsigned char *out, int32_t max) {
	if (pcm[0] == -1) return -3;
	out[0] = 0xAA; out[1] = 0xBB;
	return 2;
}
void opus_encoder_destroy(void *st) { free(st); }
void *opus_decoder_create(int32_t fs, int ch, int *err) { *err = 0; return malloc(4); }
int opus_decode(void *st, const unsigned char *in, int32_t len, int16_t *pcm, int fs, int fec) {
	if (in[0] == 0xFF) return -2;
	pcm[0] = 42;
	return fs;
}
void opus_decoder_destroy(void *st) { free(st); }
`
	cmd := exec.CommandContext(t.Context(), "/usr/bin/gcc", "-shared", "-fPIC", "-x", "c", "-", "-o", stubSo) //nolint:gosec // G204: test compiles temporary stub library in t.TempDir().
	cmd.Stdin = strings.NewReader(cSrc)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gcc stub failed: %v\n%s", err, out)
	}

	codec, err := nodevoice.NewOpusCodec(stubSo)
	if err != nil {
		t.Fatalf("NewOpusCodec(stub) error = %v", err)
	}
	pkt, err := codec.Encode(make([]byte, 640))
	if err != nil || len(pkt) != 2 {
		t.Fatalf("Encode() = (%v, %v), want 2 bytes", pkt, err)
	}
	badPCM := make([]byte, 640)
	badPCM[0], badPCM[1] = 0xff, 0xff
	if _, err := codec.Encode(badPCM); err == nil {
		t.Fatal("Encode(-1 sentinel) succeeded, want error")
	}
	pcm, err := codec.Decode([]byte{0xAA, 0xBB})
	if err != nil || len(pcm) != 640 {
		t.Fatalf("Decode() = (len=%d, %v), want 640", len(pcm), err)
	}
	if _, err := codec.Decode([]byte{0xFF}); err == nil {
		t.Fatal("Decode(0xFF sentinel) succeeded, want error")
	}
	if err := codec.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

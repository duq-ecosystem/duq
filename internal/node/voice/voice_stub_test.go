//go:build (!linux || !cgo) && !(windows && amd64)

package voice

import "testing"

func TestVoiceOpenReturnsErrorOnUnsupportedPlatform(t *testing.T) {
	t.Parallel()
	v, closeFn, err := Open(t.Context(), Config{WakeDir: "x", WakeThreshold: 0.5, OnnxLib: "y"})
	if err == nil || v != nil || closeFn != nil {
		t.Fatalf("Open() = (%v, close!=nil:%v, %v), want (nil, false, err)", v, closeFn != nil, err)
	}
}

//go:build !linux || !cgo

package voice

import "testing"

func TestVoiceOpenReturnsErrorWithoutLinuxCGO(t *testing.T) {
	t.Parallel()
	v, closeFn, err := Open(t.Context(), Config{WakeDir: "x", WakeThreshold: 0.5, OnnxLib: "y"})
	if err == nil || v != nil || closeFn != nil {
		t.Fatalf("Open() = (%v, close!=nil:%v, %v), want (nil, false, err)", v, closeFn != nil, err)
	}
}

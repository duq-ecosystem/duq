// Package voice provides native device audio capture, playback, Opus framing, and ONNX openWakeWord detection for duq-node.
package voice

const (
	sampleRate   = 16000
	frameSamples = 320 // 20 ms @ 16 kHz mono
	frameBytes   = frameSamples * 2
	opusAppVOIP  = 2048
	maxOpusBytes = 4000
)

// Config configures native voice capture, playback, Opus codec, and wake-word detection.
type Config struct {
	WakeDir       string
	WakeThreshold float32
	OnnxLib       string
}

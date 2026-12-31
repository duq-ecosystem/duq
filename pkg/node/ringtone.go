package node

import (
	"encoding/binary"
	"math"
	"time"
)

const (
	defaultRingChimeInterval = 2600 * time.Millisecond
	ringFrameInterval        = 20 * time.Millisecond
	ringSampleRate           = 16000.0
	ringFrameSamples         = 320
	ringToneFrames           = 8
	ringSilenceFrames        = 2
	ringEnvelopeSamples      = 240 // 15 ms @ 16 kHz
	ringPeakAmplitude        = 6000.0
	ringToneA5Hz             = 880.0
	ringToneCS6Hz            = 1108.73
)

func ringChimeFrames() [][]byte {
	frames := make([][]byte, 0, ringToneFrames+ringSilenceFrames+ringToneFrames)
	frames = append(frames, synthesizeToneFrames(ringToneA5Hz, ringToneFrames)...)
	for range ringSilenceFrames {
		frames = append(frames, make([]byte, voiceFrameBytes))
	}
	frames = append(frames, synthesizeToneFrames(ringToneCS6Hz, ringToneFrames)...)
	return frames
}

func synthesizeToneFrames(freqHz float64, numFrames int) [][]byte {
	totalSamples := numFrames * ringFrameSamples
	out := make([][]byte, numFrames)
	step := 2.0 * math.Pi * freqHz / ringSampleRate
	for f := range numFrames {
		buf := make([]byte, voiceFrameBytes)
		base := f * ringFrameSamples
		for i := range ringFrameSamples {
			idx := base + i
			env := raisedCosineEnvelope(idx, totalSamples)
			val := int(math.Round(ringPeakAmplitude * env * math.Sin(step*float64(idx))))
			binary.LittleEndian.PutUint16(buf[i*2:i*2+2], uint16(val&0xffff))
		}
		out[f] = buf
	}
	return out
}

func raisedCosineEnvelope(sampleIdx, totalSamples int) float64 {
	if sampleIdx < ringEnvelopeSamples {
		return 0.5 * (1.0 - math.Cos(math.Pi*float64(sampleIdx)/float64(ringEnvelopeSamples)))
	}
	rem := totalSamples - 1 - sampleIdx
	if rem < ringEnvelopeSamples {
		return 0.5 * (1.0 - math.Cos(math.Pi*float64(max(0, rem))/float64(ringEnvelopeSamples)))
	}
	return 1.0
}

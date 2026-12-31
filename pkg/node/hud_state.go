package node

import (
	"encoding/binary"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
)

// HudPhase describes the live visual state of the node's Duck HUD.
type HudPhase string

// Known HUD phases reported by duq-voice and rendered by the desktop Duck HUD.
const (
	HudIdle      HudPhase = "idle"
	HudRinging   HudPhase = "ringing"
	HudListening HudPhase = "listening"
	HudThinking  HudPhase = "thinking"
	HudSpeaking  HudPhase = "speaking"
)

const rmsThrottle = 40 * time.Millisecond

// HudSnapshot is an immutable snapshot of the node's connection, mute, audio level, and voice turn state.
type HudSnapshot struct {
	Node          string   `json:"node"`
	Title         string   `json:"title"`
	Connected     bool     `json:"connected"`
	Muted         bool     `json:"muted"`
	CallActive    bool     `json:"callActive"`
	Phase         HudPhase `json:"phase"`
	MicLevel      float32  `json:"micLevel"`
	UserText      string   `json:"userText,omitempty"`
	AssistantText string   `json:"assistantText,omitempty"`
	StatusText    string   `json:"statusText,omitempty"`
}

// VoiceController coordinates local mute and Push-to-Talk actions between the HUD and voiceSession.
type VoiceController struct {
	muted         atomic.Bool
	mu            sync.Mutex
	session       *voiceSession
	onHud         *hudState
	pendingErrors []string
}

// NewVoiceController returns a controller for local mic mute and Push-to-Talk.
func NewVoiceController() *VoiceController {
	return &VoiceController{}
}

// Muted reports whether local microphone capture is muted.
func (c *VoiceController) Muted() bool {
	return c != nil && c.muted.Load()
}

// Active reports whether an on-demand voice call is currently active on the session.
func (c *VoiceController) Active() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	s := c.session
	c.mu.Unlock()
	return s != nil && s.isCallActive()
}

// SetMuted sets the local microphone mute state.
func (c *VoiceController) SetMuted(muted bool) {
	if c == nil {
		return
	}
	c.muted.Store(muted)
	c.mu.Lock()
	s := c.session
	h := c.onHud
	c.mu.Unlock()
	if s != nil {
		if muted && s.isRinging() {
			s.reportAudioError("player flush", s.voice.Player.Flush())
		}
		s.signalPlay()
	}
	if h != nil {
		h.setMuted(muted)
	}
}

// ToggleMute flips the local microphone mute state and returns the new value.
func (c *VoiceController) ToggleMute() bool {
	if c == nil {
		return false
	}
	next := !c.muted.Load()
	c.SetMuted(next)
	return next
}

// TriggerListen unmutes if needed and opens an active mic window immediately (Push-to-Talk).
func (c *VoiceController) TriggerListen() {
	if c == nil {
		return
	}
	c.SetMuted(false)
	c.mu.Lock()
	s := c.session
	h := c.onHud
	c.mu.Unlock()
	if s != nil {
		s.triggerListen()
	}
	if h != nil {
		h.setPhase(HudListening)
	}
}

// StopListen closes any active mic window back to idle/wake standby.
func (c *VoiceController) StopListen() {
	if c == nil {
		return
	}
	c.mu.Lock()
	s := c.session
	h := c.onHud
	c.mu.Unlock()
	if s != nil {
		s.stopListen()
	}
	if h != nil {
		h.setPhase(HudIdle)
	}
}

// AcceptCall accepts an incoming ringing call, opening the active call and notifying core.
func (c *VoiceController) AcceptCall() {
	if c == nil {
		return
	}
	c.SetMuted(false)
	c.mu.Lock()
	s := c.session
	h := c.onHud
	c.mu.Unlock()
	if s != nil {
		s.acceptCall()
	}
	if h != nil {
		h.setPhase(HudListening)
	}
}

// DeclineCall declines an incoming ringing call and returns to idle standby.
func (c *VoiceController) DeclineCall() {
	if c == nil {
		return
	}
	c.mu.Lock()
	s := c.session
	h := c.onHud
	c.mu.Unlock()
	if s != nil {
		s.declineCall()
	}
	if h != nil {
		h.setCallActive(false)
		h.setPhase(HudIdle)
	}
}

// ReportError forwards a bounded client-side audio or runtime error to core telemetry over the active voice stream.
func (c *VoiceController) ReportError(msg string) {
	if c == nil {
		return
	}
	clean := cleanClientError(msg)
	if clean == "" {
		return
	}
	c.mu.Lock()
	s := c.session
	if s == nil {
		if len(c.pendingErrors) == 4 {
			copy(c.pendingErrors, c.pendingErrors[1:])
			c.pendingErrors[3] = clean
		} else {
			c.pendingErrors = append(c.pendingErrors, clean)
		}
	}
	c.mu.Unlock()
	if s != nil {
		s.reportError(clean)
	}
}

func cleanClientError(msg string) string {
	return truncateUTF8(strings.TrimSpace(strings.ToValidUTF8(msg, "")), 512)
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	for maxBytes > 0 && (s[maxBytes]&0xc0) == 0x80 {
		maxBytes--
	}
	return s[:maxBytes]
}

func (c *VoiceController) attach(s *voiceSession, h *hudState) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.session = s
	c.onHud = h
	var pending []string
	if s != nil && len(c.pendingErrors) > 0 {
		pending = c.pendingErrors
		c.pendingErrors = nil
	}
	c.mu.Unlock()
	for _, msg := range pending {
		s.reportError(msg)
	}
}

type hudState struct {
	mu       sync.Mutex
	snap     HudSnapshot
	lastRMS  time.Time
	emitFunc func(HudSnapshot)
}

func newHudState(nodeName, title string, muted bool, emit func(HudSnapshot)) *hudState {
	return &hudState{
		snap: HudSnapshot{
			Node:  nodeName,
			Title: title,
			Muted: muted,
			Phase: HudIdle,
		},
		emitFunc: emit,
	}
}

func (h *hudState) emitLocked() {
	if h.emitFunc != nil {
		h.emitFunc(h.snap)
	}
}

func (h *hudState) setConnected(connected bool) {
	h.mu.Lock()
	h.snap.Connected = connected
	h.emitLocked()
	h.mu.Unlock()
}

func (h *hudState) setMuted(muted bool) {
	h.mu.Lock()
	h.snap.Muted = muted
	if muted {
		h.snap.MicLevel = 0
	}
	h.emitLocked()
	h.mu.Unlock()
}

func (h *hudState) setCallActive(active bool) {
	h.mu.Lock()
	h.snap.CallActive = active
	if !active {
		h.snap.MicLevel = 0
	}
	h.emitLocked()
	h.mu.Unlock()
}

func (h *hudState) phase() HudPhase {
	h.mu.Lock()
	p := h.snap.Phase
	h.mu.Unlock()
	return p
}

func (h *hudState) setIdleLocked() {
	h.snap.Phase = HudIdle
	h.snap.MicLevel = 0
	h.snap.UserText = ""
	h.snap.AssistantText = ""
	h.snap.StatusText = ""
}

func (h *hudState) clearCallAndIdle() {
	h.mu.Lock()
	h.snap.CallActive = false
	h.setIdleLocked()
	h.emitLocked()
	h.mu.Unlock()
}

func (h *hudState) setPhase(phase HudPhase) {
	h.mu.Lock()
	if phase == HudIdle {
		h.setIdleLocked()
	} else {
		h.snap.Phase = phase
	}
	h.emitLocked()
	h.mu.Unlock()
}

func (h *hudState) updateMicLevel(now time.Time, level float32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.lastRMS.IsZero() && now.Sub(h.lastRMS) < rmsThrottle {
		return
	}
	h.lastRMS = now
	h.snap.MicLevel = level
	h.emitLocked()
}

func (h *hudState) applyProto(hud *voicev1.HudState) {
	if hud == nil {
		return
	}
	h.mu.Lock()
	switch hud.GetPhase() {
	case voicev1.HudPhase_HUD_PHASE_LISTENING:
		h.snap.Phase = HudListening
		h.setTextsLocked(hud.GetUserText(), hud.GetAssistantText(), hud.GetStatusText())
	case voicev1.HudPhase_HUD_PHASE_IDLE:
		h.snap.Phase = HudIdle
		h.snap.MicLevel = 0
		h.setTextsLocked(hud.GetUserText(), hud.GetAssistantText(), hud.GetStatusText())
	case voicev1.HudPhase_HUD_PHASE_RINGING:
		h.snap.Phase = HudRinging
		h.snap.MicLevel = 0
		h.setTextsLocked("", hud.GetAssistantText(), hud.GetStatusText())
	case voicev1.HudPhase_HUD_PHASE_THINKING, voicev1.HudPhase_HUD_PHASE_SPEAKING:
		h.snap.Phase = hudPhaseFromProto(hud.GetPhase())
		h.mergeTextsLocked(hud)
	case voicev1.HudPhase_HUD_PHASE_UNSPECIFIED:
		h.mergeTextsLocked(hud)
	}
	h.emitLocked()
	h.mu.Unlock()
}

func (h *hudState) setTextsLocked(user, assistant, status string) {
	h.snap.UserText = user
	h.snap.AssistantText = assistant
	h.snap.StatusText = status
}

func (h *hudState) mergeTextsLocked(hud *voicev1.HudState) {
	if u := hud.GetUserText(); u != "" {
		h.snap.UserText = u
	}
	if a := hud.GetAssistantText(); a != "" {
		h.snap.AssistantText = a
	}
	if st := hud.GetStatusText(); st != "" {
		h.snap.StatusText = st
	}
}

func hudPhaseFromProto(p voicev1.HudPhase) HudPhase {
	switch p {
	case voicev1.HudPhase_HUD_PHASE_RINGING:
		return HudRinging
	case voicev1.HudPhase_HUD_PHASE_LISTENING:
		return HudListening
	case voicev1.HudPhase_HUD_PHASE_THINKING:
		return HudThinking
	case voicev1.HudPhase_HUD_PHASE_SPEAKING:
		return HudSpeaking
	case voicev1.HudPhase_HUD_PHASE_UNSPECIFIED, voicev1.HudPhase_HUD_PHASE_IDLE:
		return HudIdle
	default:
		return HudIdle
	}
}

func pcmRMS(pcm []byte) float32 {
	n := len(pcm) / 2
	if n == 0 {
		return 0
	}
	var sum float64
	for i := 0; i+1 < len(pcm); i += 2 {
		s := float64(int16(binary.LittleEndian.Uint16(pcm[i : i+2]))) //nolint:gosec // intentional s16le two's-complement cast.
		sum += s * s
	}
	v := float32(math.Sqrt(sum/float64(n)) / 32768.0)
	if v > 1.0 {
		return 1.0
	}
	return v
}

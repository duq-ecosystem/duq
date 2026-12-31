package host

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

//go:embed all:ui
var uiFiles embed.FS

// HudDesktop controls the native desktop HUD window and tray state.
type HudDesktop interface {
	SetLayout(expanded, acting bool)
	SetVisible(visible bool)
	SetStatus(phase string, muted bool)
	Drag(start bool, screenX, screenY int)
	Close() error
}

// Duck HUD action domains, states, and notice hold timings.
const (
	ActDomainScreen  = "SCREEN"
	ActDomainBrowser = "BROWSER"

	ActStateActive      = "active"
	ActStateWorking     = "working"
	ActStatePaused      = "paused"
	ActStateInterrupted = "interrupted"
	ActStateDone        = "done"

	DefaultActNoticeHold  = 2500 * time.Millisecond
	DefaultActSessionHold = 12 * time.Second
	hudDoneHoldCap        = 900 * time.Millisecond
)

// HudActions holds callbacks invoked by the HUD UI and tray menu.
type HudActions struct {
	OnPushToTalk  func()
	OnStopListen  func()
	OnToggleMute  func() bool
	OnAcceptCall  func()
	OnDeclineCall func()
	OnStopAct     func()
}

// HudRect is a screen bounding box highlighted during an active screen action batch.
type HudRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// HudUpdate carries live voice telemetry or screen action state to the HUD UI.
type HudUpdate struct {
	Connected  *bool    `json:"connected,omitempty"`
	Phase      string   `json:"phase"`
	Level      float32  `json:"level"`
	Muted      bool     `json:"muted"`
	CallActive bool     `json:"callActive"`
	UserText   string   `json:"userText"`
	AgentText  string   `json:"agentText"`
	StatusText string   `json:"statusText"`
	ActDomain  string   `json:"actDomain,omitempty"`
	ActState   string   `json:"actState,omitempty"`
	ActStep    string   `json:"actStep,omitempty"`
	ActTarget  *HudRect `json:"actTarget,omitempty"`
	ClearAct   bool     `json:"-"`
}

// HudView is the JSON state rendered by the loopback HUD UI.
type HudView struct {
	Connected  bool     `json:"connected"`
	Phase      string   `json:"phase"`
	Level      float32  `json:"level"`
	Muted      bool     `json:"muted"`
	CallActive bool     `json:"callActive"`
	Expanded   bool     `json:"expanded"`
	Visible    bool     `json:"visible"`
	NodeName   string   `json:"nodeName"`
	NodeTitle  string   `json:"nodeTitle"`
	UserText   string   `json:"userText"`
	AgentText  string   `json:"agentText"`
	StatusText string   `json:"statusText"`
	ActDomain  string   `json:"actDomain,omitempty"`
	ActState   string   `json:"actState,omitempty"`
	ActStep    string   `json:"actStep,omitempty"`
	ActTarget  *HudRect `json:"actTarget,omitempty"`
}

// HudConfig configures the loopback HUD server and history proxy.
type HudConfig struct {
	NodeID         string
	NodeName       string
	NodeTitle      string
	NodeKey        string
	ClientOrigin   string
	Transport      http.RoundTripper
	Listener       net.Listener
	Actions        HudActions
	ActNoticeHold  time.Duration
	ActSessionHold time.Duration
}

const hudMouseTakeoverThresholdPx = 48

type hudActState struct {
	seq             uint64
	active          bool
	session         bool
	stopped         bool
	domain          string
	lastStep        string
	interruptReason string
	hasRefPos       bool
	refX            int
	refY            int
	holdCancel      context.CancelFunc
}

// HudServer serves the token-authenticated loopback HUD over HTTP and SSE.
type HudServer struct {
	cfg     HudConfig
	token   string
	uiFS    http.Handler
	mu      sync.Mutex
	view    HudView
	act     hudActState
	desktop HudDesktop
	subs    map[chan []byte]struct{}
	srv     *http.Server
	lis     net.Listener
	url     string
}

// NewHudServer creates a token-authenticated HudServer.
func NewHudServer(cfg HudConfig) (*HudServer, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	sub, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		return nil, err
	}
	return &HudServer{
		cfg:   cfg,
		token: hex.EncodeToString(raw[:]),
		uiFS:  http.FileServerFS(sub),
		subs:  make(map[chan []byte]struct{}),
		view: HudView{
			Connected: true,
			Phase:     "idle",
			Visible:   true,
			NodeName:  cfg.NodeName,
			NodeTitle: cfg.NodeTitle,
		},
	}, nil
}

// AttachDesktop attaches a native desktop overlay/tray driver.
func (s *HudServer) AttachDesktop(d HudDesktop) {
	s.mu.Lock()
	s.desktop = d
	v := s.view
	acting := s.viewActingLocked()
	s.mu.Unlock()
	if d != nil {
		d.SetStatus(v.Phase, v.Muted)
		d.SetVisible(v.Visible)
		d.SetLayout(v.Expanded, acting)
	}
}

// PathPrefix returns the token-authenticated URL path prefix.
func (s *HudServer) PathPrefix() string { return "/" + s.token + "/" }

// URL returns the started loopback URL.
func (s *HudServer) URL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.url
}

// Start binds the loopback listener and serves the HUD until ctx ends or Close is called.
func (s *HudServer) Start(ctx context.Context) (string, error) {
	lis := s.cfg.Listener
	if lis == nil {
		var err error
		lis, err = listenLoopback(ctx)
		if err != nil {
			return "", err
		}
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	hudURL := (&url.URL{Scheme: "http", Host: lis.Addr().String(), Path: s.PathPrefix()}).String()
	s.mu.Lock()
	s.lis = lis
	s.srv = srv
	s.url = hudURL
	s.mu.Unlock()

	go func() {
		err := srv.Serve(lis)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			if cErr := lis.Close(); cErr != nil {
				return
			}
		}
	}()
	go s.waitShutdown(ctx, srv)
	return hudURL, nil
}

// Close shuts down the loopback server and attached desktop driver.
func (s *HudServer) Close() error {
	s.mu.Lock()
	s.cancelActHoldLocked()
	srv := s.srv
	desk := s.desktop
	s.mu.Unlock()
	var err error
	if srv != nil {
		err = errors.Join(err, srv.Close())
	}
	if desk != nil {
		err = errors.Join(err, desk.Close())
	}
	return err
}

// Publish broadcasts a voice telemetry or action highlight update to connected SSE clients.
func (s *HudServer) Publish(up HudUpdate) {
	s.mu.Lock()
	wasActing := s.viewActingLocked()
	reveal := s.applyUpdateLocked(up)
	nowActing := s.viewActingLocked()
	v := s.view
	desk := s.desktop
	payload := s.snapshotLocked()
	s.broadcastLocked(payload)
	s.mu.Unlock()
	if desk != nil {
		if reveal {
			desk.SetVisible(true)
		}
		if nowActing != wasActing {
			desk.SetLayout(v.Expanded, nowActing)
		}
		if up.Phase != "" {
			desk.SetStatus(v.Phase, v.Muted)
		}
	}
}

func cloneHudRect(r *HudRect) *HudRect {
	if r == nil {
		return nil
	}
	cp := *r
	return &cp
}

func (s *HudServer) applyUpdateLocked(up HudUpdate) bool {
	if up.Connected != nil {
		s.view.Connected = *up.Connected
	}
	revealVoice := s.applyVoiceUpdateLocked(up)
	revealAct := s.applyActUpdateLocked(up)
	return revealVoice || revealAct
}

func (s *HudServer) applyVoiceUpdateLocked(up HudUpdate) bool {
	if up.Phase != "" {
		s.view.Phase = up.Phase
		s.view.Level = up.Level
		s.view.Muted = up.Muted
		if s.view.CallActive != up.CallActive {
			s.view.CallActive = up.CallActive
		}
	}
	s.applyTextUpdateLocked(up)
	if up.Phase == "ringing" {
		s.view.Visible = true
		return true
	}
	return false
}

func (s *HudServer) applyTextUpdateLocked(up HudUpdate) {
	clearText := up.Phase == "idle" || up.Phase == "ringing" || up.Phase == "listening"
	if up.UserText != "" || clearText {
		s.view.UserText = up.UserText
	}
	if up.AgentText != "" || clearText {
		s.view.AgentText = up.AgentText
	}
	if up.StatusText != "" || clearText {
		s.view.StatusText = up.StatusText
	}
}

func (s *HudServer) viewActingLocked() bool {
	return s.view.ActStep != "" || s.view.ActTarget != nil
}

func (s *HudServer) clearActViewLocked() {
	s.view.ActDomain = ""
	s.view.ActState = ""
	s.view.ActStep = ""
	s.view.ActTarget = nil
}

func (s *HudServer) cancelActHoldLocked() {
	if s.act.holdCancel != nil {
		s.act.holdCancel()
		s.act.holdCancel = nil
	}
}

func (s *HudServer) setActStateLocked(step string, target *HudRect) bool {
	s.view.ActStep = step
	s.view.ActTarget = cloneHudRect(target)
	if (step != "" || target != nil) && !s.view.Visible {
		s.view.Visible = true
		return true
	}
	return false
}

func (s *HudServer) applyActUpdateLocked(up HudUpdate) bool {
	if up.ClearAct {
		s.act.session = false
		s.cancelActHoldLocked()
		s.clearActViewLocked()
		return false
	}
	if up.ActStep == "" && up.ActTarget == nil && up.ActDomain == "" && up.ActState == "" {
		return false
	}
	s.cancelActHoldLocked()
	if dom := normalizeActDomain(up.ActDomain); up.ActDomain != "" {
		s.view.ActDomain = dom
	} else if s.view.ActDomain == "" {
		s.view.ActDomain = ActDomainScreen
	}
	if up.ActState != "" {
		s.view.ActState = up.ActState
	} else if s.view.ActState == "" {
		s.view.ActState = ActStateActive
	}
	step := s.view.ActStep
	if up.ActStep != "" {
		step = up.ActStep
	}
	return s.setActStateLocked(step, up.ActTarget)
}

func normalizeActDomain(domain string) string {
	d := strings.ToUpper(strings.TrimSpace(domain))
	if d == "" {
		return ActDomainScreen
	}
	return d
}

// Handler returns the HTTP handler enforcing token auth and serving assets, SSE, actions, and history.
func (s *HudServer) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := s.stripToken(r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		switch rest {
		case "state":
			s.handleState(w)
		case "events":
			s.handleEvents(w, r)
		case "ws":
			s.handleWS(w, r)
		case "action":
			s.handleAction(w, r)
		case "history":
			s.handleHistory(w, r)
		case "send":
			s.handleSend(w, r)
		case "media":
			s.handleMedia(w, r)
		default:
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/" + rest
			s.uiFS.ServeHTTP(w, r2)
		}
	})
}

func (s *HudServer) stripToken(path string) (string, bool) {
	trimmed := strings.TrimPrefix(path, "/")
	seg, rest, found := strings.Cut(trimmed, "/")
	if !found || subtle.ConstantTimeCompare([]byte(seg), []byte(s.token)) != 1 {
		return "", false
	}
	return rest, true
}

func (s *HudServer) handleState(w http.ResponseWriter) {
	s.mu.Lock()
	payload := s.snapshotLocked()
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	writeJSONBytes(w, payload)
}

func (s *HudServer) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := make(chan []byte, 16)
	s.mu.Lock()
	initial := s.snapshotLocked()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()
	if !writeSSE(w, flusher, initial) {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			if !writeSSE(w, flusher, msg) {
				return
			}
		}
	}
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, data []byte) bool {
	frame := make([]byte, 0, len(data)+8)
	frame = append(frame, "data: "...)
	frame = append(frame, data...)
	frame = append(frame, "\n\n"...)
	if _, err := w.Write(frame); err != nil {
		return false
	}
	flusher.Flush()
	return true
}

func (s *HudServer) handleAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Action string `json:"action"`
		X      int    `json:"x"`
		Y      int    `json:"y"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	switch req.Action {
	case "drag_start":
		s.ApplyDrag(true, req.X, req.Y)
		w.Header().Set("Content-Type", "application/json")
		writeJSONBytes(w, []byte(`{"ok":true}`))
		return
	case "drag_move":
		s.ApplyDrag(false, req.X, req.Y)
		w.Header().Set("Content-Type", "application/json")
		writeJSONBytes(w, []byte(`{"ok":true}`))
		return
	}
	s.ApplyAction(req.Action)
	s.handleState(w)
}

// ApplyDrag forwards a pointer drag start or move event to the native desktop overlay.
func (s *HudServer) ApplyDrag(start bool, screenX, screenY int) {
	s.mu.Lock()
	desk := s.desktop
	s.mu.Unlock()
	if desk != nil {
		desk.Drag(start, screenX, screenY)
	}
}

// ApplyAction executes a HUD control action and broadcasts the updated state.
func (s *HudServer) ApplyAction(action string) {
	switch action {
	case "push_to_talk":
		s.pushToTalkAction()
	case "stop_listen":
		callAction(s.cfg.Actions.OnStopListen)
	case "accept_call":
		callAction(s.cfg.Actions.OnAcceptCall)
	case "decline_call":
		callAction(s.cfg.Actions.OnDeclineCall)
	case "toggle_mute":
		s.toggleMuteAction()
	case "toggle_expand":
		s.toggleExpandAction()
	case "toggle_visible":
		s.toggleVisibleAction()
	case "hide":
		s.setVisibleAction(false)
	case "show":
		s.setVisibleAction(true)
	case "stop_act":
		s.stopActAction()
	}
}

func (s *HudServer) stopActAction() {
	var desk HudDesktop
	var exp, layoutChanged bool
	s.mu.Lock()
	if s.act.active {
		s.act.stopped = true
		if s.act.interruptReason == "" {
			s.act.interruptReason = "stopped from Duck HUD"
		}
	} else if s.viewActingLocked() {
		s.cancelActHoldLocked()
		s.clearActViewLocked()
		exp = s.view.Expanded
		desk = s.desktop
		layoutChanged = true
		s.broadcastLocked(s.snapshotLocked())
	}
	s.mu.Unlock()
	if layoutChanged && desk != nil {
		desk.SetLayout(exp, false)
	}
	callAction(s.cfg.Actions.OnStopAct)
}

// ActHandle tracks one active UI operation batch within a persistent Duck HUD session.
type ActHandle struct {
	srv *HudServer
	end func()
	seq uint64
}

// Step updates the active step label and optional screen bounding box highlight.
func (h *ActHandle) Step(step string, target *HudRect) {
	if h != nil && h.srv != nil {
		h.srv.actStep(h.seq, step, target)
	}
}

// Pause transitions the HUD between soft-paused pointer yield and resumed active execution.
func (h *ActHandle) Pause(paused bool, reason string) {
	if h != nil && h.srv != nil {
		h.srv.actPause(h.seq, paused, reason)
	}
}

// NoteInterrupt records a hard human-takeover reason reported by the underlying UI driver.
func (h *ActHandle) NoteInterrupt(reason string) {
	if h != nil && h.srv != nil && strings.TrimSpace(reason) != "" {
		h.srv.recordInterruptReason(h.seq, strings.TrimSpace(reason))
	}
}

// ShouldInterrupt reports whether the owner clicked Stop or pressed Esc×2 in Duck HUD.
func (h *ActHandle) ShouldInterrupt() (string, bool) {
	if h == nil || h.srv == nil {
		return "", false
	}
	return h.srv.actShouldInterrupt(h.seq, nil)
}

// End concludes the current batch, holding session presence or takeover/done notices as configured.
func (h *ActHandle) End() {
	if h != nil && h.end != nil {
		h.end()
	}
}

// BeginActHandle starts a tracked action batch without duplicate pointer polling (for drivers with native pointer guards).
func (s *HudServer) BeginActHandle(ctx context.Context, domain string) *ActHandle {
	detached := context.WithoutCancel(ctx)
	seq := s.startActSeq(domain, nil, true)
	return &ActHandle{
		srv: s,
		seq: seq,
		end: func() { s.actEnd(detached, seq) },
	}
}

// BeginBriefStep marks a read-only inspection step (such as a snapshot); if no multi-step session is active,
// concluding the step transitions directly to ActStateDone instead of holding ActSessionHold for 12s.
func (s *HudServer) BeginBriefStep(ctx context.Context, domain, step string) func() {
	detached := context.WithoutCancel(ctx)
	seq := s.startActSeq(domain, nil, false)
	if trimmed := strings.TrimSpace(step); trimmed != "" {
		s.actStep(seq, trimmed, nil)
	}
	return func() { s.actEnd(detached, seq) }
}

// RefreshActSession refreshes an already-active persistent UI session without starting a new 12s session hold.
func (s *HudServer) RefreshActSession(ctx context.Context, domain, step string) {
	if s.cfg.ActSessionHold <= 0 || strings.TrimSpace(step) == "" {
		return
	}
	s.mu.Lock()
	hasSession := s.act.session && s.act.domain == normalizeActDomain(domain)
	s.mu.Unlock()
	if !hasSession {
		return
	}
	s.TouchActSession(ctx, domain, step)
}

// TouchActSession starts or refreshes a persistent UI session when ActSessionHold is enabled.
func (s *HudServer) TouchActSession(ctx context.Context, domain, step string) {
	if s.cfg.ActSessionHold <= 0 || strings.TrimSpace(step) == "" {
		return
	}
	h := s.BeginActHandle(ctx, domain)
	h.Step(step, nil)
	h.End()
}

// EndActSession concludes a held working UI session immediately (e.g. when the last browser tab closes).
func (s *HudServer) EndActSession(ctx context.Context, domain string) {
	detached := context.WithoutCancel(ctx)
	norm := normalizeActDomain(domain)
	var desk HudDesktop
	var exp, layoutChanged bool
	s.mu.Lock()
	if s.act.active || !s.viewActingLocked() || s.view.ActDomain != norm || s.view.ActState != ActStateWorking {
		s.mu.Unlock()
		return
	}
	wasActing := s.viewActingLocked()
	s.act.session = false
	s.cancelActHoldLocked()
	s.act.seq++
	seq := s.act.seq
	hold := s.cfg.ActNoticeHold
	if hold <= 0 {
		s.clearActViewLocked()
	} else {
		s.view.ActState = ActStateDone
		s.view.ActStep = "Session complete"
		s.view.ActTarget = nil
		s.scheduleActClearLocked(detached, seq, min(hold, hudDoneHoldCap))
	}
	nowActing := s.viewActingLocked()
	exp = s.view.Expanded
	desk = s.desktop
	layoutChanged = nowActing != wasActing
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if layoutChanged && desk != nil {
		desk.SetLayout(exp, nowActing)
	}
}

// BeginScreenAct starts a tracked screen action batch with HUD step highlights and takeover detection.
func (s *HudServer) BeginScreenAct(
	cursorPos func() (x, y int, ok bool),
) (
	onStep func(step string, target *HudRect),
	setAgentCursor func(x, y int),
	shouldInterrupt func() (reason string, stop bool),
	end func(),
) {
	return s.BeginAct(context.Background(), ActDomainScreen, cursorPos)
}

// BeginAct starts a tracked action batch for domain ("SCREEN" or "BROWSER") with HUD step highlights and takeover detection.
func (s *HudServer) BeginAct(
	ctx context.Context,
	domain string,
	cursorPos func() (x, y int, ok bool),
) (
	onStep func(step string, target *HudRect),
	setAgentCursor func(x, y int),
	shouldInterrupt func() (reason string, stop bool),
	end func(),
) {
	detached := context.WithoutCancel(ctx)
	seq := s.startActSeq(domain, cursorPos, true)
	onStep = func(step string, target *HudRect) { s.actStep(seq, step, target) }
	setAgentCursor = func(x, y int) { s.actSetCursor(seq, x, y) }
	shouldInterrupt = func() (string, bool) { return s.actShouldInterrupt(seq, cursorPos) }
	end = func() { s.actEnd(detached, seq) }
	return onStep, setAgentCursor, shouldInterrupt, end
}

func (s *HudServer) startActSeq(domain string, cursorPos func() (x, y int, ok bool), promoteSession bool) uint64 {
	var refX, refY int
	var hasRef bool
	if cursorPos != nil {
		refX, refY, hasRef = cursorPos()
	}
	normDomain := normalizeActDomain(domain)
	s.mu.Lock()
	s.cancelActHoldLocked()
	s.act.seq++
	seq := s.act.seq
	s.act.active = true
	if promoteSession {
		s.act.session = true
	} else if s.act.domain != "" && s.act.domain != normDomain {
		s.act.session = false
	}
	s.act.stopped = false
	s.act.domain = normDomain
	s.act.lastStep = ""
	s.act.interruptReason = ""
	s.act.hasRefPos = hasRef
	s.act.refX = refX
	s.act.refY = refY
	s.mu.Unlock()
	return seq
}

func (s *HudServer) actStep(seq uint64, step string, target *HudRect) {
	s.mu.Lock()
	if !s.act.active || s.act.seq != seq {
		s.mu.Unlock()
		return
	}
	wasActing := s.viewActingLocked()
	s.act.lastStep = step
	s.view.ActDomain = s.act.domain
	s.view.ActState = ActStateActive
	reveal := s.setActStateLocked(step, target)
	nowActing := s.viewActingLocked()
	exp := s.view.Expanded
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		if reveal {
			desk.SetVisible(true)
		}
		if nowActing != wasActing {
			desk.SetLayout(exp, nowActing)
		}
	}
}

func (s *HudServer) actPause(seq uint64, paused bool, reason string) {
	s.mu.Lock()
	if !s.act.active || s.act.seq != seq {
		s.mu.Unlock()
		return
	}
	wasActing := s.viewActingLocked()
	s.view.ActDomain = s.act.domain
	var label string
	if paused {
		s.view.ActState = ActStatePaused
		label = "Mouse moved — resuming when idle…"
		if r := strings.TrimSpace(reason); r != "" && r != "physical mouse moved" {
			label = "Waiting: " + r
		}
	} else {
		s.view.ActState = ActStateActive
		label = s.act.lastStep
		if label == "" {
			label = "Resuming…"
		}
	}
	reveal := s.setActStateLocked(label, nil)
	nowActing := s.viewActingLocked()
	exp := s.view.Expanded
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		if reveal {
			desk.SetVisible(true)
		}
		if nowActing != wasActing {
			desk.SetLayout(exp, nowActing)
		}
	}
}

func (s *HudServer) actSetCursor(seq uint64, x, y int) {
	s.mu.Lock()
	if s.act.active && s.act.seq == seq {
		s.act.hasRefPos = true
		s.act.refX = x
		s.act.refY = y
	}
	s.mu.Unlock()
}

func (s *HudServer) actShouldInterrupt(seq uint64, cursorPos func() (x, y int, ok bool)) (string, bool) {
	s.mu.Lock()
	if !s.act.active || s.act.seq != seq {
		s.mu.Unlock()
		return "", false
	}
	if s.act.stopped {
		s.act.interruptReason = "stopped from Duck HUD"
		s.mu.Unlock()
		return "stopped from Duck HUD", true
	}
	hasRef, refX, refY := s.act.hasRefPos, s.act.refX, s.act.refY
	s.mu.Unlock()

	if cursorPos == nil || !hasRef {
		return "", false
	}
	cx, cy, ok := cursorPos()
	if !ok {
		return "", false
	}
	if max(cx-refX, refX-cx) > hudMouseTakeoverThresholdPx || max(cy-refY, refY-cy) > hudMouseTakeoverThresholdPx {
		s.recordInterruptReason(seq, "owner moved mouse")
		return "owner moved mouse", true
	}
	return "", false
}

func (s *HudServer) recordInterruptReason(seq uint64, reason string) {
	s.mu.Lock()
	if s.act.active && s.act.seq == seq && s.act.interruptReason == "" {
		s.act.interruptReason = reason
	}
	s.mu.Unlock()
}

func (s *HudServer) actEnd(baseCtx context.Context, seq uint64) {
	s.mu.Lock()
	if !s.act.active || s.act.seq != seq {
		s.mu.Unlock()
		return
	}
	wasActing := s.viewActingLocked()
	reason := s.act.interruptReason
	domain := s.act.domain
	s.act.active = false
	s.act.stopped = false
	s.act.hasRefPos = false
	s.act.interruptReason = ""

	reveal := s.finishActViewLocked(baseCtx, seq, domain, reason, wasActing)
	nowActing := s.viewActingLocked()
	exp := s.view.Expanded
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		if reveal {
			desk.SetVisible(true)
		}
		if nowActing != wasActing {
			desk.SetLayout(exp, nowActing)
		}
	}
}

func (s *HudServer) finishActViewLocked(baseCtx context.Context, seq uint64, domain, reason string, wasActing bool) bool {
	hold := s.cfg.ActNoticeHold
	if reason != "" {
		s.act.session = false
		if hold <= 0 {
			s.clearActViewLocked()
			return false
		}
		s.view.ActDomain = domain
		s.view.ActState = ActStateInterrupted
		reveal := s.setActStateLocked("Paused: "+reason, nil)
		s.scheduleActClearLocked(baseCtx, seq, hold)
		return reveal
	}
	if !wasActing {
		s.act.session = false
		s.clearActViewLocked()
		return false
	}
	if s.act.session && s.cfg.ActSessionHold > 0 {
		s.view.ActDomain = domain
		s.view.ActState = ActStateWorking
		s.setActStateLocked("Working — preparing next step…", nil)
		s.scheduleSessionHoldLocked(baseCtx, seq, s.cfg.ActSessionHold)
		return false
	}
	s.act.session = false
	if hold <= 0 {
		s.clearActViewLocked()
		return false
	}
	s.view.ActDomain = domain
	s.view.ActState = ActStateDone
	s.view.ActTarget = nil
	s.scheduleActClearLocked(baseCtx, seq, min(hold, hudDoneHoldCap))
	return false
}

func (s *HudServer) scheduleSessionHoldLocked(baseCtx context.Context, seq uint64, delay time.Duration) {
	s.cancelActHoldLocked()
	holdCtx, cancel := context.WithTimeout(baseCtx, delay)
	s.act.holdCancel = cancel
	go s.waitSessionHold(holdCtx, cancel, seq)
}

func (s *HudServer) waitSessionHold(holdCtx context.Context, cancel context.CancelFunc, seq uint64) {
	defer cancel()
	<-holdCtx.Done()
	if !errors.Is(holdCtx.Err(), context.DeadlineExceeded) {
		return
	}
	s.expireSessionHold(context.WithoutCancel(holdCtx), seq)
}

func (s *HudServer) expireSessionHold(baseCtx context.Context, seq uint64) {
	s.mu.Lock()
	if s.act.seq != seq || s.act.active {
		s.mu.Unlock()
		return
	}
	s.act.session = false
	s.act.holdCancel = nil
	hold := s.cfg.ActNoticeHold
	if hold <= 0 || !s.viewActingLocked() {
		wasActing := s.viewActingLocked()
		s.clearActViewLocked()
		exp := s.view.Expanded
		desk := s.desktop
		s.broadcastLocked(s.snapshotLocked())
		s.mu.Unlock()
		if wasActing && desk != nil {
			desk.SetLayout(exp, false)
		}
		return
	}
	s.view.ActState = ActStateDone
	s.view.ActStep = "Session complete"
	s.view.ActTarget = nil
	s.scheduleActClearLocked(baseCtx, seq, min(hold, hudDoneHoldCap))
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
}

func (s *HudServer) scheduleActClearLocked(baseCtx context.Context, seq uint64, delay time.Duration) {
	s.cancelActHoldLocked()
	holdCtx, cancel := context.WithTimeout(baseCtx, delay)
	s.act.holdCancel = cancel
	go s.waitActHold(holdCtx, cancel, seq)
}

func (s *HudServer) waitActHold(holdCtx context.Context, cancel context.CancelFunc, seq uint64) {
	defer cancel()
	<-holdCtx.Done()
	if !errors.Is(holdCtx.Err(), context.DeadlineExceeded) {
		return
	}
	s.clearHeldAct(seq)
}

func (s *HudServer) clearHeldAct(seq uint64) {
	s.mu.Lock()
	if s.act.seq != seq || s.act.active {
		s.mu.Unlock()
		return
	}
	s.act.session = false
	s.act.holdCancel = nil
	if !s.viewActingLocked() {
		s.mu.Unlock()
		return
	}
	s.clearActViewLocked()
	exp := s.view.Expanded
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		desk.SetLayout(exp, false)
	}
}

func (s *HudServer) pushToTalkAction() {
	s.mu.Lock()
	listening := s.view.Phase == "listening"
	s.mu.Unlock()
	if listening {
		callAction(s.cfg.Actions.OnStopListen)
		return
	}
	callAction(s.cfg.Actions.OnPushToTalk)
}

func callAction(fn func()) {
	if fn != nil {
		fn()
	}
}

func (s *HudServer) toggleMuteAction() {
	muted := false
	if s.cfg.Actions.OnToggleMute != nil {
		muted = s.cfg.Actions.OnToggleMute()
	}
	s.mu.Lock()
	s.view.Muted = muted
	v := s.view
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		desk.SetStatus(v.Phase, v.Muted)
	}
}

func (s *HudServer) toggleExpandAction() {
	s.mu.Lock()
	s.view.Expanded = !s.view.Expanded
	exp := s.view.Expanded
	acting := s.viewActingLocked()
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		desk.SetLayout(exp, acting)
	}
}

func (s *HudServer) toggleVisibleAction() {
	s.mu.Lock()
	s.view.Visible = !s.view.Visible
	vis := s.view.Visible
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		desk.SetVisible(vis)
	}
}

func (s *HudServer) setVisibleAction(vis bool) {
	s.mu.Lock()
	s.view.Visible = vis
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		desk.SetVisible(vis)
	}
}

func (s *HudServer) snapshotLocked() []byte {
	b, err := json.Marshal(s.view)
	if err != nil {
		return []byte(`{}`)
	}
	return b
}

func (s *HudServer) broadcastLocked(payload []byte) {
	for ch := range s.subs {
		select {
		case ch <- payload:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- payload:
			default:
			}
		}
	}
}

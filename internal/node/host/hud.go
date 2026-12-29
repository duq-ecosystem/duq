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
	SetExpanded(expanded bool)
	SetVisible(visible bool)
	SetStatus(phase string, muted bool)
	Drag(start bool, screenX, screenY int)
	Close() error
}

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
	ActStep    string   `json:"actStep,omitempty"`
	ActTarget  *HudRect `json:"actTarget,omitempty"`
}

// HudConfig configures the loopback HUD server and history proxy.
type HudConfig struct {
	NodeID       string
	NodeName     string
	NodeTitle    string
	NodeKey      string
	ClientOrigin string
	Transport    http.RoundTripper
	Listener     net.Listener
	Actions      HudActions
}

const hudMouseTakeoverThresholdPx = 12

type hudActState struct {
	seq       uint64
	active    bool
	stopped   bool
	hasRefPos bool
	refX      int
	refY      int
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
	s.mu.Unlock()
	if d != nil {
		d.SetStatus(v.Phase, v.Muted)
		d.SetVisible(v.Visible)
		d.SetExpanded(v.Expanded)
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
	reveal := s.applyUpdateLocked(up)
	v := s.view
	desk := s.desktop
	payload := s.snapshotLocked()
	s.broadcastLocked(payload)
	s.mu.Unlock()
	if desk != nil {
		if reveal {
			desk.SetVisible(true)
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
	if up.Phase == "ringing" && !s.view.Visible {
		s.view.Visible = true
		return true
	}
	return false
}

func (s *HudServer) applyTextUpdateLocked(up HudUpdate) {
	clearText := up.Phase == "idle" || up.Phase == "ringing"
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
		return s.setActStateLocked("", nil)
	}
	if up.ActStep == "" && up.ActTarget == nil {
		return false
	}
	step := s.view.ActStep
	if up.ActStep != "" {
		step = up.ActStep
	}
	return s.setActStateLocked(step, up.ActTarget)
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
	s.mu.Lock()
	if s.act.active {
		s.act.stopped = true
	} else if s.view.ActStep != "" || s.view.ActTarget != nil {
		s.setActStateLocked("", nil)
		s.broadcastLocked(s.snapshotLocked())
	}
	s.mu.Unlock()
	callAction(s.cfg.Actions.OnStopAct)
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
	var refX, refY int
	var hasRef bool
	if cursorPos != nil {
		refX, refY, hasRef = cursorPos()
	}
	s.mu.Lock()
	s.act.seq++
	seq := s.act.seq
	s.act.active = true
	s.act.stopped = false
	s.act.hasRefPos = hasRef
	s.act.refX = refX
	s.act.refY = refY
	s.mu.Unlock()

	onStep = func(step string, target *HudRect) { s.actStep(seq, step, target) }
	setAgentCursor = func(x, y int) { s.actSetCursor(seq, x, y) }
	shouldInterrupt = func() (string, bool) { return s.actShouldInterrupt(seq, cursorPos) }
	end = func() { s.actEnd(seq) }
	return onStep, setAgentCursor, shouldInterrupt, end
}

func (s *HudServer) actStep(seq uint64, step string, target *HudRect) {
	s.mu.Lock()
	if !s.act.active || s.act.seq != seq {
		s.mu.Unlock()
		return
	}
	reveal := s.setActStateLocked(step, target)
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if reveal && desk != nil {
		desk.SetVisible(true)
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
		return "owner moved mouse", true
	}
	return "", false
}

func (s *HudServer) actEnd(seq uint64) {
	s.mu.Lock()
	if !s.act.active || s.act.seq != seq {
		s.mu.Unlock()
		return
	}
	s.act.active = false
	s.act.stopped = false
	s.act.hasRefPos = false
	s.setActStateLocked("", nil)
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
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
	desk := s.desktop
	s.broadcastLocked(s.snapshotLocked())
	s.mu.Unlock()
	if desk != nil {
		desk.SetExpanded(exp)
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
		}
	}
}

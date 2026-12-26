package host

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeHUDListener struct {
	addr   net.Addr
	closed chan struct{}
	once   sync.Once
}

func (l *fakeHUDListener) Accept() (net.Conn, error) {
	<-l.closed
	return nil, net.ErrClosed
}

func (l *fakeHUDListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *fakeHUDListener) Addr() net.Addr { return l.addr }

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type sseWriter struct {
	header http.Header
	code   int
	chunks chan string
}

func (w *sseWriter) Header() http.Header { return w.header }
func (w *sseWriter) WriteHeader(c int)   { w.code = c }
func (w *sseWriter) Write(p []byte) (int, error) {
	w.chunks <- string(p)
	return len(p), nil
}
func (w *sseWriter) Flush() {}

type recordingDesktop struct {
	mu       sync.Mutex
	expanded []bool
	visible  []bool
	statuses []string
	drags    [][3]int
	closed   bool
}

func (d *recordingDesktop) SetExpanded(v bool) {
	d.mu.Lock()
	d.expanded = append(d.expanded, v)
	d.mu.Unlock()
}

func (d *recordingDesktop) SetVisible(v bool) {
	d.mu.Lock()
	d.visible = append(d.visible, v)
	d.mu.Unlock()
}

func (d *recordingDesktop) SetStatus(phase string, muted bool) {
	d.mu.Lock()
	mode := "open"
	if muted {
		mode = "muted"
	}
	d.statuses = append(d.statuses, phase+":"+mode)
	d.mu.Unlock()
}

func (d *recordingDesktop) Drag(start bool, screenX, screenY int) {
	d.mu.Lock()
	s := 0
	if start {
		s = 1
	}
	d.drags = append(d.drags, [3]int{s, screenX, screenY})
	d.mu.Unlock()
}

func (d *recordingDesktop) Close() error {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	return nil
}

// Pipeline: HUD loopback server enforces token auth, streams SSE state, and proxies unified history
func TestPipelineHUDLoopbackServerEnforcesTokenAuthStreamsSSEStateAndProxiesUnifiedHistory(t *testing.T) {
	t.Parallel()
	var pttCount, stopCount, muteCount atomic.Int32
	var muted atomic.Bool
	var gotAuth, gotProto, gotPath, gotBody string

	lis := &fakeHUDListener{
		addr:   &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 45123},
		closed: make(chan struct{}),
	}
	srv, err := NewHudServer(HudConfig{
		NodeID:       "11111111-1111-4111-8111-111111111111",
		NodeName:     "laptop",
		NodeTitle:    "Ноутбук",
		NodeKey:      "secret-key",
		ClientOrigin: "https://duq.example",
		Listener:     lis,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			gotAuth = req.Header.Get("Authorization")
			gotProto = req.Header.Get("Connect-Protocol-Version")
			gotPath = req.URL.String()
			raw, readErr := io.ReadAll(req.Body)
			if readErr != nil {
				return nil, readErr
			}
			gotBody = string(raw)
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"items":[{"turn":"42","at":"2026-12-25T21:00:00Z","kind":"voice","input":"Сколько времени?","answer":"Сейчас девять вечера.","outcome":"delivered"}]}`)),
			}, nil
		}),
		Actions: HudActions{
			OnPushToTalk: func() { pttCount.Add(1) },
			OnStopListen: func() { stopCount.Add(1) },
			OnToggleMute: func() bool {
				muteCount.Add(1)
				return muted.Swap(!muted.Load()) == false
			},
		},
	})
	if err != nil {
		t.Fatalf("NewHudServer: %v", err)
	}
	desk := &recordingDesktop{}
	srv.AttachDesktop(desk)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hudURL, err := srv.Start(ctx)
	if err != nil {
		t.Fatalf("srv.Start: %v", err)
	}
	defer func() {
		if cErr := srv.Close(); cErr != nil {
			t.Error(cErr)
		}
	}()

	if !strings.HasPrefix(hudURL, "http://127.0.0.1:45123/") || len(strings.TrimSuffix(strings.TrimPrefix(hudURL, "http://127.0.0.1:45123/"), "/")) != 64 {
		t.Fatalf("hudURL = %q, want http://127.0.0.1:45123/<64-hex>/", hudURL)
	}
	token := strings.Trim(strings.TrimPrefix(hudURL, "http://127.0.0.1:45123"), "/")
	h := srv.Handler()

	// 1. Unauthenticated / bad token requests must be rejected.
	for _, path := range []string{"/", "/badtoken/state", "/badtoken/history"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
			t.Fatalf("GET %s = %d, want 404/403", path, rec.Code)
		}
	}

	// 2. Embedded UI assets must be served with Precision Industrial Dark palette.
	for _, asset := range []string{"", "styles.css", "app.js", "duck.svg"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/"+asset, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET asset %q = %d (len=%d)", asset, rec.Code, rec.Body.Len())
		}
		if asset == "styles.css" && (!strings.Contains(rec.Body.String(), "#09090B") || !strings.Contains(rec.Body.String(), "#FACC15")) {
			t.Fatalf("styles.css missing Precision Industrial Dark tokens")
		}
	}

	// 3. Initial state JSON.
	stateRec := httptest.NewRecorder()
	h.ServeHTTP(stateRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/state", nil))
	if stateRec.Code != http.StatusOK {
		t.Fatalf("GET /state = %d", stateRec.Code)
	}
	var st map[string]any
	if err := json.Unmarshal(stateRec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode /state: %v", err)
	}
	if st["nodeName"] != "laptop" || st["nodeTitle"] != "Ноутбук" || st["phase"] != "idle" {
		t.Fatalf("unexpected initial state: %+v", st)
	}

	// 4. SSE live streaming.
	sseCtx, sseCancel := context.WithCancel(ctx)
	sseReq := httptest.NewRequestWithContext(sseCtx, http.MethodGet, "/"+token+"/events", nil)
	sw := &sseWriter{header: make(http.Header), chunks: make(chan string, 16)}
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		h.ServeHTTP(sw, sseReq)
	}()
	first := <-sw.chunks
	if !strings.Contains(first, `"phase":"idle"`) {
		t.Fatalf("first SSE chunk = %q, want idle", first)
	}
	srv.Publish(HudUpdate{Phase: "listening", Level: 0.75, UserText: "эй дак"})
	second := <-sw.chunks
	if !strings.Contains(second, `"phase":"listening"`) || !strings.Contains(second, "эй дак") {
		t.Fatalf("second SSE chunk = %q, want listening + user text", second)
	}
	sseCancel()
	<-sseDone

	// 5. Actions drive VoiceController + Desktop callbacks.
	srv.Publish(HudUpdate{Phase: "idle"})
	for _, tc := range []string{"push_to_talk", "stop_listen", "toggle_mute", "toggle_expand", "hide", "show"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+token+"/action", bytes.NewBufferString(`{"action":"`+tc+`"}`))
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /action %s = %d: %s", tc, rec.Code, rec.Body.String())
		}
	}
	if pttCount.Load() != 1 || stopCount.Load() != 1 || muteCount.Load() != 1 {
		t.Fatalf("action counts = (%d,%d,%d), want (1,1,1)", pttCount.Load(), stopCount.Load(), muteCount.Load())
	}
	desk.mu.Lock()
	if !slices.Equal(desk.expanded, []bool{false, true}) || !slices.Equal(desk.visible, []bool{true, false, true}) {
		desk.mu.Unlock()
		t.Fatalf("desktop callbacks = expanded:%v visible:%v", desk.expanded, desk.visible)
	}
	desk.mu.Unlock()

	// 6. History proxy to ClientService/ListActivity.
	histRec := httptest.NewRecorder()
	h.ServeHTTP(histRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/history", nil))
	if histRec.Code != http.StatusOK || !strings.Contains(histRec.Body.String(), `"Сколько времени?"`) {
		t.Fatalf("GET /history = %d, body=%q", histRec.Code, histRec.Body.String())
	}
	if gotPath != "https://duq.example/duq.client.v1.ClientService/ListActivity" ||
		gotAuth != "node 11111111-1111-4111-8111-111111111111:secret-key" ||
		gotProto != "1" || !strings.Contains(gotBody, `"limit":30`) || !strings.Contains(gotBody, `"conversationOnly":true`) {
		t.Fatalf("upstream proxy call mismatch: path=%q auth=%q proto=%q body=%q", gotPath, gotAuth, gotProto, gotBody)
	}

	// 7. Empty ClientOrigin fallback returns empty items cleanly.
	noOriginSrv, err := NewHudServer(HudConfig{NodeName: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	noTok := strings.Trim(noOriginSrv.PathPrefix(), "/")
	noRec := httptest.NewRecorder()
	noOriginSrv.Handler().ServeHTTP(noRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+noTok+"/history", nil))
	if noRec.Code != http.StatusOK || !strings.Contains(noRec.Body.String(), `"items":[]`) {
		t.Fatalf("empty ClientOrigin /history = %d, body=%q", noRec.Code, noRec.Body.String())
	}
	if d := OpenWindowsDesktop(nil, hudURL, nil); d != nil {
		t.Fatalf("OpenWindowsDesktop on non-windows = %v, want nil", d)
	}

	// 7b. ApplyAction("toggle_visible") toggles visibility cleanly for tray callbacks.
	srv.ApplyAction("toggle_visible")
	srv.ApplyAction("toggle_visible")
	desk.mu.Lock()
	visLen := len(desk.visible)
	lastVis := visLen > 0 && desk.visible[visLen-1]
	desk.mu.Unlock()
	if visLen < 5 || !lastVis {
		t.Fatalf("expected toggle_visible to toggle false->true, visible=%v", desk.visible)
	}

	// 8. Publish updates AgentText, StatusText, and clears StatusText on idle.
	srv.Publish(HudUpdate{Phase: "speaking", AgentText: "Готово!", StatusText: "В работе"})
	st2Rec := httptest.NewRecorder()
	h.ServeHTTP(st2Rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/state", nil))
	if !strings.Contains(st2Rec.Body.String(), `"agentText":"Готово!"`) || !strings.Contains(st2Rec.Body.String(), `"statusText":"В работе"`) {
		t.Fatalf("state after Publish speaking = %s", st2Rec.Body.String())
	}
	srv.Publish(HudUpdate{Phase: "idle"})
	st3Rec := httptest.NewRecorder()
	h.ServeHTTP(st3Rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/state", nil))
	if strings.Contains(st3Rec.Body.String(), `"В работе"`) || strings.Contains(st3Rec.Body.String(), `"Готово!"`) {
		t.Fatalf("expected StatusText/AgentText cleared on idle, got %s", st3Rec.Body.String())
	}

	// 9. Method / payload validation on /action.
	getAct := httptest.NewRecorder()
	h.ServeHTTP(getAct, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/action", nil))
	if getAct.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /action = %d, want 405", getAct.Code)
	}
	badJSON := httptest.NewRecorder()
	h.ServeHTTP(badJSON, httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+token+"/action", strings.NewReader("{")))
	if badJSON.Code != http.StatusBadRequest {
		t.Fatalf("POST bad JSON /action = %d, want 400", badJSON.Code)
	}
	unkAct := httptest.NewRecorder()
	h.ServeHTTP(unkAct, httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+token+"/action", strings.NewReader(`{"action":"bogus"}`)))
	if unkAct.Code != http.StatusOK {
		t.Fatalf("POST unknown /action = %d, want 200", unkAct.Code)
	}
	for _, body := range []string{`{"action":"drag_start","x":100,"y":200}`, `{"action":"drag_move","x":120,"y":180}`} {
		dragRec := httptest.NewRecorder()
		h.ServeHTTP(dragRec, httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+token+"/action", strings.NewReader(body)))
		if dragRec.Code != http.StatusOK || !strings.Contains(dragRec.Body.String(), `"ok":true`) {
			t.Fatalf("POST %s = (%d, %s)", body, dragRec.Code, dragRec.Body.String())
		}
	}
	desk.mu.Lock()
	drags := slices.Clone(desk.drags)
	desk.mu.Unlock()
	if !slices.Equal(drags, [][3]int{{1, 100, 200}, {0, 120, 180}}) {
		t.Fatalf("drags = %v, want [[1 100 200] [0 120 180]]", drags)
	}

	// 10. Upstream error on /history falls back cleanly to empty items, and Close before Start is safe.
	errOriginSrv, err := NewHudServer(HudConfig{
		NodeName:     "laptop",
		NodeKey:      "k",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(strings.NewReader("boom")),
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	errTok := strings.Trim(errOriginSrv.PathPrefix(), "/")
	errRec := httptest.NewRecorder()
	errOriginSrv.Handler().ServeHTTP(errRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+errTok+"/history", nil))
	if errRec.Code != http.StatusOK || !strings.Contains(errRec.Body.String(), `"items":[]`) {
		t.Fatalf("upstream 500 /history = %d, body=%q", errRec.Code, errRec.Body.String())
	}
	errOriginSrv.Publish(HudUpdate{Phase: "listening"})
	if cErr := errOriginSrv.Close(); cErr != nil {
		t.Fatalf("Close before Start: %v", cErr)
	}
}

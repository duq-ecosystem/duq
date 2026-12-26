package host

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha1" //nolint:gosec // Test verifies RFC 6455 Sec-WebSocket-Accept handshake.
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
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
		if asset == "styles.css" && (!strings.Contains(rec.Body.String(), "backdrop-filter") || !strings.Contains(rec.Body.String(), "#FACC15")) {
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

type hijackRecorder struct {
	header http.Header
	conn   net.Conn
	rw     *bufio.ReadWriter
}

func (h *hijackRecorder) Header() http.Header         { return h.header }
func (h *hijackRecorder) Write(p []byte) (int, error) { return len(p), nil }
func (h *hijackRecorder) WriteHeader(int)             {}
func (h *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return h.conn, h.rw, nil
}

func writeMaskedWSFrame(t *testing.T, w io.Writer, op byte, payload []byte) {
	t.Helper()
	if len(payload) > 125 {
		t.Fatalf("payload too long for test frame: %d", len(payload))
	}
	var hdr [6]byte
	hdr[0] = op
	hdr[1] = 0x80 | byte(len(payload)) //nolint:gosec // length checked <= 125 above.
	hdr[2], hdr[3], hdr[4], hdr[5] = 1, 2, 3, 4
	if _, err := w.Write(hdr[:]); err != nil {
		t.Fatal(err)
	}
	masked := make([]byte, len(payload))
	for i, b := range payload {
		masked[i] = b ^ hdr[2+(i%4)]
	}
	if len(masked) > 0 {
		if _, err := w.Write(masked); err != nil {
			t.Fatal(err)
		}
	}
}

func readServerWSFrame(t *testing.T, r io.Reader) string {
	t.Helper()
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		t.Fatalf("read ws header: %v", err)
	}
	n := int(head[1] & 0x7f)
	if n == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			t.Fatal(err)
		}
		n = int(binary.BigEndian.Uint16(ext[:]))
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatalf("read ws payload: %v", err)
	}
	return string(buf)
}

func TestHUDWebSocketStreamsStateWatchActivityAndCommands(t *testing.T) {
	t.Parallel()
	var muteCount atomic.Int32
	srv, err := NewHudServer(HudConfig{
		NodeID:       "11111111-1111-4111-8111-111111111111",
		NodeName:     "laptop",
		NodeKey:      "secret-key",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "/WatchActivity") {
				pr, pw := io.Pipe()
				go func() {
					msg := []byte(`{"items":[{"turn":"7","at":"2026-12-26T00:00:00Z","kind":"message","channel":"Telegram","input":"ping","answer":"pong","outcome":"answered"}]}`)
					if _, wErr := pw.Write(encodeConnectFrame(msg)); wErr != nil {
						return
					}
					<-req.Context().Done()
					if cErr := pw.Close(); cErr != nil {
						return
					}
				}()
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/connect+json"}},
					Body:       pr,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"items":[]}`)),
			}, nil
		}),
		Actions: HudActions{
			OnToggleMute: func() bool {
				muteCount.Add(1)
				return true
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	desk := &recordingDesktop{}
	srv.AttachDesktop(desk)

	serverSide, clientSide := net.Pipe()
	t.Cleanup(func() {
		if cErr := clientSide.Close(); cErr != nil && !strings.Contains(cErr.Error(), "closed") {
			t.Error(cErr)
		}
	})

	tok := strings.Trim(srv.PathPrefix(), "/")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	wsKey := base64.StdEncoding.EncodeToString([]byte("duq-hud-ws-nonce"))
	sum := sha1.Sum([]byte(wsKey + wsGUID)) //nolint:gosec // Test verifies RFC 6455 handshake.
	wantAccept := base64.StdEncoding.EncodeToString(sum[:])

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+tok+"/ws", nil)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Sec-WebSocket-Key", wsKey)
	rec := &hijackRecorder{
		header: make(http.Header),
		conn:   serverSide,
		rw:     bufio.NewReadWriter(bufio.NewReader(serverSide), bufio.NewWriter(serverSide)),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.Handler().ServeHTTP(rec, req)
	}()

	br := bufio.NewReader(clientSide)
	resp, err := http.ReadResponse(br, req)
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != wantAccept {
		t.Fatalf("WS upgrade = (%+v, %v)", resp, err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}

	// Expect initial state and WatchActivity history frames (in either order).
	var gotState, gotHistory bool
	for range 2 {
		f := readServerWSFrame(t, br)
		if strings.Contains(f, `"type":"state"`) {
			gotState = true
		}
		if strings.Contains(f, `"type":"history"`) && strings.Contains(f, `"ping"`) {
			gotHistory = true
		}
	}
	if !gotState || !gotHistory {
		t.Fatalf("expected initial state (%v) and WatchActivity history (%v)", gotState, gotHistory)
	}

	// Test ping -> pong, sync_history, drag, and toggle_mute commands over WS.
	writeMaskedWSFrame(t, clientSide, 0x89, []byte("hi"))
	var pongHdr [2]byte
	if _, err := io.ReadFull(br, pongHdr[:]); err != nil || pongHdr[0] != 0x8A {
		t.Fatalf("expected pong frame, got (%x, %v)", pongHdr, err)
	}
	pongBuf := make([]byte, pongHdr[1]&0x7f)
	if _, err := io.ReadFull(br, pongBuf); err != nil || string(pongBuf) != "hi" {
		t.Fatalf("pong payload = (%q, %v)", pongBuf, err)
	}

	writeMaskedWSFrame(t, clientSide, 0x81, []byte(`{"action":"sync_history"}`))
	if f := readServerWSFrame(t, br); !strings.Contains(f, `"type":"history"`) {
		t.Fatalf("sync_history frame = %s", f)
	}

	writeMaskedWSFrame(t, clientSide, 0x81, []byte(`{"action":"drag_start","x":10,"y":20}`))
	writeMaskedWSFrame(t, clientSide, 0x81, []byte(`{"action":"drag_move","x":30,"y":40}`))
	writeMaskedWSFrame(t, clientSide, 0x81, []byte(`{"action":"toggle_mute"}`))
	// Read broadcast state update caused by toggle_mute.
	for {
		f := readServerWSFrame(t, br)
		if strings.Contains(f, `"muted":true`) {
			break
		}
	}
	if muteCount.Load() != 1 {
		t.Fatalf("muteCount = %d, want 1", muteCount.Load())
	}
	writeMaskedWSFrame(t, clientSide, 0x88, nil)
	cancel()
	if cErr := clientSide.Close(); cErr != nil {
		t.Fatal(cErr)
	}
	<-done

	// Test wsConn 16-bit frame length (>= 126 bytes) and fallback when WatchActivity returns 500.
	c1, c2 := net.Pipe()
	t.Cleanup(func() {
		if cErr := c1.Close(); cErr != nil && !strings.Contains(cErr.Error(), "closed") {
			t.Error(cErr)
		}
		if cErr := c2.Close(); cErr != nil && !strings.Contains(cErr.Error(), "closed") {
			t.Error(cErr)
		}
	})
	wc := &wsConn{netConn: c1, br: bufio.NewReader(c1)}
	longMsg := strings.Repeat("x", 200)
	go func() {
		if wErr := wc.writeJSON(map[string]string{"msg": longMsg}); wErr != nil {
			return
		}
	}()
	if got := readServerWSFrame(t, bufio.NewReader(c2)); !strings.Contains(got, longMsg) {
		t.Fatalf("long WS frame mismatch: len=%d", len(got))
	}
}

func TestHUDWebSocketEdgeCasesAndFallback(t *testing.T) {
	t.Parallel()
	srv, err := NewHudServer(HudConfig{
		NodeName:     "laptop",
		NodeKey:      "k",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "/WatchActivity") {
				return &http.Response{
					StatusCode: http.StatusInternalServerError,
					Body:       io.NopCloser(strings.NewReader("err")),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"items":[{"turn":"9","kind":"message","input":"fb","answer":"ok"}]}`)),
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.Trim(srv.PathPrefix(), "/")
	h := srv.Handler()

	// HTTP validation paths on /ws.
	noUpg := httptest.NewRecorder()
	h.ServeHTTP(noUpg, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/ws", nil))
	if noUpg.Code != http.StatusUpgradeRequired {
		t.Fatalf("GET /ws without Upgrade = %d, want 426", noUpg.Code)
	}
	noKey := httptest.NewRecorder()
	reqNoKey := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/ws", nil)
	reqNoKey.Header.Set("Upgrade", "websocket")
	h.ServeHTTP(noKey, reqNoKey)
	if noKey.Code != http.StatusBadRequest {
		t.Fatalf("GET /ws without key = %d, want 400", noKey.Code)
	}
	noHijack := httptest.NewRecorder()
	reqNoHijack := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/ws", nil)
	reqNoHijack.Header.Set("Upgrade", "websocket")
	reqNoHijack.Header.Set("Sec-WebSocket-Key", "abc")
	h.ServeHTTP(noHijack, reqNoHijack)
	if noHijack.Code != http.StatusInternalServerError {
		t.Fatalf("GET /ws without Hijacker = %d, want 500", noHijack.Code)
	}

	// WatchActivity 500 falls back to ListActivity and streams fallback history over WS.
	sConn, cConn := net.Pipe()
	t.Cleanup(func() {
		if cErr := cConn.Close(); cErr != nil && !strings.Contains(cErr.Error(), "closed") {
			t.Error(cErr)
		}
	})
	wsReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/ws", nil)
	wsReq.Header.Set("Upgrade", "websocket")
	wsReq.Header.Set("Sec-WebSocket-Key", "xyz")
	rec := &hijackRecorder{
		header: make(http.Header),
		conn:   sConn,
		rw:     bufio.NewReadWriter(bufio.NewReader(sConn), bufio.NewWriter(sConn)),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(rec, wsReq)
	}()
	br := bufio.NewReader(cConn)
	resp, err := http.ReadResponse(br, wsReq)
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("fallback WS upgrade = (%+v, %v)", resp, err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	var gotFallback bool
	for range 2 {
		if f := readServerWSFrame(t, br); strings.Contains(f, `"fb"`) {
			gotFallback = true
		}
	}
	if !gotFallback {
		t.Fatal("expected fallback history frame over WS when WatchActivity returns 500")
	}

	// Test masked 126-byte extended client frame read + close.
	longCmd := `{"action":"bogus","pad":"` + strings.Repeat("a", 150) + `"}`
	var extHdr [8]byte
	extHdr[0] = 0x81
	extHdr[1] = 0x80 | 126
	binary.BigEndian.PutUint16(extHdr[2:4], uint16(len(longCmd))) //nolint:gosec // test payload length < 65535.
	extHdr[4], extHdr[5], extHdr[6], extHdr[7] = 5, 6, 7, 8
	if _, err := cConn.Write(extHdr[:]); err != nil {
		t.Fatal(err)
	}
	masked := []byte(longCmd)
	for i := range masked {
		masked[i] ^= extHdr[4+(i%4)]
	}
	if _, err := cConn.Write(masked); err != nil {
		t.Fatal(err)
	}
	writeMaskedWSFrame(t, cConn, 0x88, nil)
	<-done
}

func TestHUDHistoryAndWebSocketFramingBoundaries(t *testing.T) {
	t.Parallel()
	// 1. POST /history returns 405; Transport == nil falls back cleanly.
	noTransportSrv, err := NewHudServer(HudConfig{
		NodeName:     "laptop",
		NodeKey:      "k",
		ClientOrigin: "https://duq.example",
		Transport:    nil,
	})
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.Trim(noTransportSrv.PathPrefix(), "/")
	postHist := httptest.NewRecorder()
	noTransportSrv.Handler().ServeHTTP(postHist, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/history", nil))
	if postHist.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /history = %d, want 405", postHist.Code)
	}
	getHist := httptest.NewRecorder()
	noTransportSrv.Handler().ServeHTTP(getHist, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/history", nil))
	if getHist.Code != http.StatusOK || !strings.Contains(getHist.Body.String(), `"items":[]`) {
		t.Fatalf("nil transport /history = (%d, %s)", getHist.Code, getHist.Body.String())
	}
	if conn, sErr := noTransportSrv.streamWatchActivity(t.Context(), func(json.RawMessage) error { return nil }); conn || sErr != nil {
		t.Fatalf("nil transport streamWatchActivity = (%v, %v), want (false, nil)", conn, sErr)
	}

	// 2. readConnectStream handles malformed JSON, empty {}, valid items, 0x02 trailer, and 1<<20 size boundary.
	var streamBuf bytes.Buffer
	streamBuf.Write(encodeConnectFrame([]byte(`{bad-json`)))
	streamBuf.Write(encodeConnectFrame([]byte(`{}`)))
	streamBuf.Write(encodeConnectFrame([]byte(`{"items":[{"turn":"1"}]}`)))
	trailer := encodeConnectFrame([]byte(`{}`))
	trailer[0] = 0x02
	streamBuf.Write(trailer)
	var seen []string
	if err := readConnectStream(&streamBuf, func(items json.RawMessage) error {
		seen = append(seen, string(items))
		return nil
	}); err != nil {
		t.Fatalf("readConnectStream: %v", err)
	}
	if !slices.Equal(seen, []string{`[]`, `[{"turn":"1"}]`}) {
		t.Fatalf("readConnectStream seen = %v", seen)
	}

	var hugeHdr [5]byte
	binary.BigEndian.PutUint32(hugeHdr[1:5], (1<<20)+1)
	if err := readConnectStream(bytes.NewReader(hugeHdr[:]), func(json.RawMessage) error { return nil }); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized connect frame err = %v", err)
	}
	binary.BigEndian.PutUint32(hugeHdr[1:5], 1<<20)
	if err := readConnectStream(bytes.NewReader(hugeHdr[:]), func(json.RawMessage) error { return nil }); !errors.Is(err, io.EOF) {
		t.Fatalf("exact 1MiB connect frame with EOF err = %v, want EOF", err)
	}

	// 3. wsConn writeFrame boundaries (0, 125, 126, 65536) and closed-conn error.
	for _, size := range []int{0, 125, 126, 65536} {
		c1, c2 := net.Pipe()
		wc := &wsConn{netConn: c1, br: bufio.NewReader(c1)}
		payload := bytes.Repeat([]byte("z"), size)
		go func() {
			if wErr := wc.writeFrame(0x81, payload); wErr != nil {
				t.Error(wErr)
			}
			if cErr := c1.Close(); cErr != nil {
				t.Error(cErr)
			}
		}()
		var hdr [2]byte
		if _, err := io.ReadFull(c2, hdr[:]); err != nil {
			t.Fatalf("size %d read hdr: %v", size, err)
		}
		var n uint64
		switch hdr[1] & 0x7f {
		case 126:
			var ext [2]byte
			if _, err := io.ReadFull(c2, ext[:]); err != nil {
				t.Fatal(err)
			}
			n = uint64(binary.BigEndian.Uint16(ext[:]))
		case 127:
			var ext [8]byte
			if _, err := io.ReadFull(c2, ext[:]); err != nil {
				t.Fatal(err)
			}
			n = binary.BigEndian.Uint64(ext[:])
		default:
			n = uint64(hdr[1] & 0x7f)
		}
		got := make([]byte, n)
		if _, err := io.ReadFull(c2, got); err != nil {
			t.Fatalf("size %d read payload: %v", size, err)
		}
		if int(n) != size || !bytes.Equal(got, payload) {
			t.Fatalf("size %d mismatch: got %d", size, len(got))
		}
		if cErr := c2.Close(); cErr != nil {
			t.Fatal(cErr)
		}
	}
	closed1, closed2 := net.Pipe()
	if cErr := closed1.Close(); cErr != nil {
		t.Fatal(cErr)
	}
	if cErr := closed2.Close(); cErr != nil {
		t.Fatal(cErr)
	}
	if err := (&wsConn{netConn: closed1, br: bufio.NewReader(closed1)}).writeFrame(0x81, []byte("x")); err == nil {
		t.Fatal("expected writeFrame error on closed conn")
	}

	// 4. wsConn readFrameLen(127) exact 64KiB vs >64KiB boundary.
	for _, tc := range []struct {
		size    uint64
		wantErr bool
	}{{20, false}, {64 * 1024, false}, {64*1024 + 1, true}} {
		c1, c2 := net.Pipe()
		wc := &wsConn{netConn: c1, br: bufio.NewReader(c1)}
		go func() {
			var hdr [14]byte
			hdr[0] = 0x81
			hdr[1] = 0x80 | 127
			binary.BigEndian.PutUint64(hdr[2:10], tc.size)
			hdr[10], hdr[11], hdr[12], hdr[13] = 1, 2, 3, 4
			if _, wErr := c2.Write(hdr[:]); wErr != nil {
				return
			}
			if !tc.wantErr {
				if _, wErr := c2.Write(make([]byte, tc.size)); wErr != nil {
					return
				}
			}
			if cErr := c2.Close(); cErr != nil {
				return
			}
		}()
		_, got, rErr := wc.readFrame()
		if cErr := c1.Close(); cErr != nil {
			t.Fatal(cErr)
		}
		if tc.wantErr {
			if rErr == nil || !strings.Contains(rErr.Error(), "too large") {
				t.Fatalf("size %d readFrame err = %v, want too large", tc.size, rErr)
			}
		} else if rErr != nil || uint64(len(got)) != tc.size {
			t.Fatalf("size %d readFrame = (%d, %v)", tc.size, len(got), rErr)
		}
	}

	// 5. sendFallbackHistory invalid JSON, null items, and sendItems error.
	badJSONSrv, err := NewHudServer(HudConfig{
		NodeName:     "laptop",
		NodeKey:      "k",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("not-json"))}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	var fbOut string
	badJSONSrv.sendFallbackHistory(t.Context(), func(items json.RawMessage) error {
		fbOut = string(items)
		return errors.New("write err")
	})
	if fbOut != "[]" {
		t.Fatalf("invalid json fallback = %q, want []", fbOut)
	}

	// 6. WatchActivity ends via 0x02 trailer (connected == true -> conn.close()) and pumpWSState closes on write failure.
	streamEndSrv, err := NewHudServer(HudConfig{
		NodeName:     "laptop",
		NodeKey:      "k",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "/WatchActivity") {
				var body bytes.Buffer
				body.Write(encodeConnectFrame([]byte(`{"items":[]}`)))
				tr := encodeConnectFrame([]byte(`{}`))
				tr[0] = 0x02
				body.Write(tr)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(&body)}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"items":[]}`))}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	sConn, cConn := net.Pipe()
	wc := &wsConn{netConn: sConn, br: bufio.NewReader(sConn)}
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		streamEndSrv.serveWS(t.Context(), wc)
	}()
	// Drain initial frames until server closes WS after WatchActivity trailer.
	_ = readServerWSFrame(t, cConn)
	_ = readServerWSFrame(t, cConn)
	<-serveDone
	if cErr := cConn.Close(); cErr != nil {
		t.Fatal(cErr)
	}

	// pumpWSState write error cancels serveWS cleanly.
	s2, c2 := net.Pipe()
	wc2 := &wsConn{netConn: s2, br: bufio.NewReader(s2)}
	serve2Done := make(chan struct{})
	go func() {
		defer close(serve2Done)
		noTransportSrv.serveWS(t.Context(), wc2)
	}()
	_ = readServerWSFrame(t, c2)
	if cErr := c2.Close(); cErr != nil {
		t.Fatal(cErr)
	}
	noTransportSrv.Publish(HudUpdate{Phase: "speaking", AgentText: "bye"})
	<-serve2Done
}

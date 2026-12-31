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
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	clientv1 "github.com/duq-ecosystem/duq/internal/gen/duq/client/v1"
)

const testWSGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

func testConnectFrame(flags byte, payload []byte) []byte {
	frame := make([]byte, 5+len(payload))
	frame[0] = flags
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload))) //nolint:gosec // small test frame payload.
	copy(frame[5:], payload)
	return frame
}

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
	layouts  [][2]bool
	visible  []bool
	statuses []string
	drags    [][3]int
	closed   bool
}

func (d *recordingDesktop) SetLayout(expanded, acting bool) {
	d.mu.Lock()
	d.expanded = append(d.expanded, expanded)
	d.layouts = append(d.layouts, [2]bool{expanded, acting})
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
	var pttCount, stopCount, muteCount, acceptCount, declineCount atomic.Int32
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
			OnAcceptCall:  func() { acceptCount.Add(1) },
			OnDeclineCall: func() { declineCount.Add(1) },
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
	for _, tc := range []string{"push_to_talk", "stop_listen", "toggle_mute", "accept_call", "decline_call", "toggle_expand", "hide", "show"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/"+token+"/action", bytes.NewBufferString(`{"action":"`+tc+`"}`))
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /action %s = %d: %s", tc, rec.Code, rec.Body.String())
		}
	}
	if pttCount.Load() != 1 || stopCount.Load() != 1 || muteCount.Load() != 1 || acceptCount.Load() != 1 || declineCount.Load() != 1 {
		t.Fatalf("action counts = (%d,%d,%d,%d,%d), want (1,1,1,1,1)", pttCount.Load(), stopCount.Load(), muteCount.Load(), acceptCount.Load(), declineCount.Load())
	}
	desk.mu.Lock()
	if !slices.Equal(desk.expanded, []bool{false, true}) || !slices.Equal(desk.visible, []bool{true, false, true}) {
		desk.mu.Unlock()
		t.Fatalf("desktop callbacks = expanded:%v visible:%v", desk.expanded, desk.visible)
	}
	desk.mu.Unlock()

	// 5b. Incoming ringing reveals a hidden-to-tray HUD AND re-asserts SetVisible(true)
	// even when s.view.Visible is already true or s.view.Phase is already "ringing".
	srv.ApplyAction("hide")
	desk.mu.Lock()
	visBeforeRing := len(desk.visible)
	desk.mu.Unlock()
	srv.Publish(HudUpdate{Phase: "ringing", StatusText: "Входящий звонок"})
	srv.Publish(HudUpdate{Phase: "ringing", StatusText: "Повторный звонок"})
	desk.mu.Lock()
	visAfterRing := slices.Clone(desk.visible[visBeforeRing:])
	desk.mu.Unlock()
	if !slices.Equal(visAfterRing, []bool{true, true}) {
		t.Fatalf("expected every ringing Publish to call SetVisible(true), got %v", visAfterRing)
	}
	cssRec := httptest.NewRecorder()
	h.ServeHTTP(cssRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/styles.css", nil))
	cssBody := cssRec.Body.String()
	if cssRec.Code != http.StatusOK ||
		!strings.Contains(cssBody, "ringGlow") ||
		!strings.Contains(cssBody, "ringWiggle") ||
		!strings.Contains(cssBody, `.hud-pill[data-phase="ringing"] .node-title`) ||
		!strings.Contains(cssBody, `.hud-pill[data-phase="ringing"] #hideBtn`) ||
		!strings.Contains(cssBody, `.hud-pill[data-phase="listening"] .wave`) {
		t.Fatalf("GET /styles.css missing ringing layout rules: code=%d", cssRec.Code)
	}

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

	// 8. Publish updates AgentText, StatusText, clears stale AgentText immediately on barge-in
	// listening transition, never drops phase transition behind 16+ queued MicLevel updates, and clears on idle.
	srv.Publish(HudUpdate{Phase: "speaking", CallActive: true, AgentText: "Готово!", StatusText: "В работе", UserText: "Старый запрос"})
	st2Rec := httptest.NewRecorder()
	h.ServeHTTP(st2Rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/state", nil))
	if !strings.Contains(st2Rec.Body.String(), `"agentText":"Готово!"`) || !strings.Contains(st2Rec.Body.String(), `"statusText":"В работе"`) {
		t.Fatalf("state after Publish speaking = %s", st2Rec.Body.String())
	}

	overflowSub := make(chan []byte, 16)
	srv.mu.Lock()
	srv.subs[overflowSub] = struct{}{}
	srv.mu.Unlock()
	for i := range 20 {
		srv.Publish(HudUpdate{Phase: "speaking", CallActive: true, Level: float32(i+1) * 0.04})
	}
	srv.Publish(HudUpdate{Phase: "listening", CallActive: true})
	var lastPayload string
	for len(overflowSub) > 0 {
		lastPayload = string(<-overflowSub)
	}
	srv.mu.Lock()
	delete(srv.subs, overflowSub)
	srv.mu.Unlock()
	if !strings.Contains(lastPayload, `"phase":"listening"`) || strings.Contains(lastPayload, `"Готово!"`) || strings.Contains(lastPayload, `"В работе"`) || strings.Contains(lastPayload, `"Старый запрос"`) {
		t.Fatalf("expected listening transition to evict stale MicLevel frames and clear stale AgentText/StatusText, got %s", lastPayload)
	}
	jsRec := httptest.NewRecorder()
	h.ServeHTTP(jsRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/app.js", nil))
	if jsRec.Code != http.StatusOK || !strings.Contains(jsRec.Body.String(), `s.userText || s.statusText || 'Listening…'`) {
		t.Fatalf("app.js missing immediate Listening… subtitle branch: code=%d", jsRec.Code)
	}

	srv.Publish(HudUpdate{Phase: "speaking", AgentText: "Финал", StatusText: "В работе"})
	srv.Publish(HudUpdate{Phase: "idle"})
	st3Rec := httptest.NewRecorder()
	h.ServeHTTP(st3Rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+token+"/state", nil))
	if strings.Contains(st3Rec.Body.String(), `"В работе"`) || strings.Contains(st3Rec.Body.String(), `"Финал"`) {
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
func (h *hijackRecorder) Write(p []byte) (int, error) { return h.rw.Write(p) }
func (h *hijackRecorder) WriteHeader(code int) {
	if _, err := fmt.Fprintf(h.rw, "HTTP/1.1 %d %s\r\n", code, http.StatusText(code)); err != nil {
		return
	}
	if err := h.header.Write(h.rw); err != nil {
		return
	}
	if _, err := h.rw.WriteString("\r\n"); err != nil {
		return
	}
	if err := h.rw.Flush(); err != nil {
		return
	}
}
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
					if _, wErr := pw.Write(testConnectFrame(0, msg)); wErr != nil {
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
	sum := sha1.Sum([]byte(wsKey + testWSGUID)) //nolint:gosec // Test verifies RFC 6455 handshake.
	wantAccept := base64.StdEncoding.EncodeToString(sum[:])

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/"+tok+"/ws", nil)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Sec-WebSocket-Version", "13")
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
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"code":"internal","message":"err"}`)),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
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
	reqNoKey.Header.Set("Connection", "Upgrade")
	reqNoKey.Header.Set("Sec-WebSocket-Version", "13")
	h.ServeHTTP(noKey, reqNoKey)
	if noKey.Code != http.StatusBadRequest {
		t.Fatalf("GET /ws without key = %d, want 400", noKey.Code)
	}
	noHijack := httptest.NewRecorder()
	reqNoHijack := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/ws", nil)
	reqNoHijack.Header.Set("Upgrade", "websocket")
	reqNoHijack.Header.Set("Connection", "Upgrade")
	reqNoHijack.Header.Set("Sec-WebSocket-Version", "13")
	reqNoHijack.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString([]byte("16-byte-ws-nonce")))
	h.ServeHTTP(noHijack, reqNoHijack)
	if noHijack.Code < 400 {
		t.Fatalf("GET /ws without Hijacker = %d, want error status", noHijack.Code)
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
	wsReq.Header.Set("Connection", "Upgrade")
	wsReq.Header.Set("Sec-WebSocket-Version", "13")
	wsReq.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString([]byte("16-byte-ws-nonce")))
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

	// 2. marshalActivityItems handles empty slice and populated ActivityItems via protojson.
	if got := string(marshalActivityItems(nil)); got != "[]" {
		t.Fatalf("marshalActivityItems(nil) = %q, want []", got)
	}
	itemsJSON := string(marshalActivityItems([]*clientv1.ActivityItem{{Turn: 7, Kind: "talk", Input: "hi", Answer: "yo"}}))
	if !strings.Contains(itemsJSON, `"turn"`) || !strings.Contains(itemsJSON, `"hi"`) {
		t.Fatalf("marshalActivityItems = %s", itemsJSON)
	}

	// 3. sendFallbackHistory invalid JSON, null items, and sendItems error.
	badJSONSrv, err := NewHudServer(HudConfig{
		NodeName:     "laptop",
		NodeKey:      "k",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader("not-json")),
			}, nil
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

	// 4. WatchActivity ends via 0x02 trailer (connected == true -> closes WS) and pumpWSState closes on write failure.
	streamEndSrv, err := NewHudServer(HudConfig{
		NodeName:     "laptop",
		NodeKey:      "k",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if strings.HasSuffix(req.URL.Path, "/WatchActivity") {
				var body bytes.Buffer
				body.Write(testConnectFrame(0, []byte(`{"items":[{"turn":"1","kind":"talk","input":"a","answer":"b"}]}`)))
				body.Write(testConnectFrame(0x02, []byte(`{}`)))
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/connect+json"}},
					Body:       io.NopCloser(&body),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"items":[]}`)),
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	endTok := strings.Trim(streamEndSrv.PathPrefix(), "/")
	sConn, cConn := net.Pipe()
	endReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+endTok+"/ws", nil)
	endReq.Header.Set("Upgrade", "websocket")
	endReq.Header.Set("Connection", "Upgrade")
	endReq.Header.Set("Sec-WebSocket-Version", "13")
	endReq.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString([]byte("16-byte-ws-end!!")))
	endRec := &hijackRecorder{
		header: make(http.Header),
		conn:   sConn,
		rw:     bufio.NewReadWriter(bufio.NewReader(sConn), bufio.NewWriter(sConn)),
	}
	serveDone := make(chan struct{})
	go func() {
		defer close(serveDone)
		streamEndSrv.Handler().ServeHTTP(endRec, endReq)
	}()
	endBR := bufio.NewReader(cConn)
	endResp, err := http.ReadResponse(endBR, endReq)
	if err != nil || endResp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("endResp = (%+v, %v)", endResp, err)
	}
	if err := endResp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	_ = readServerWSFrame(t, endBR)
	_ = readServerWSFrame(t, endBR)
	<-serveDone
	if cErr := cConn.Close(); cErr != nil && !strings.Contains(cErr.Error(), "closed") {
		t.Fatal(cErr)
	}

	// pumpWSState write error cancels serveWS cleanly.
	s2, c2 := net.Pipe()
	ws2Req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/ws", nil)
	ws2Req.Header.Set("Upgrade", "websocket")
	ws2Req.Header.Set("Connection", "Upgrade")
	ws2Req.Header.Set("Sec-WebSocket-Version", "13")
	ws2Req.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString([]byte("16-byte-ws-err!!")))
	ws2Rec := &hijackRecorder{
		header: make(http.Header),
		conn:   s2,
		rw:     bufio.NewReadWriter(bufio.NewReader(s2), bufio.NewWriter(s2)),
	}
	serve2Done := make(chan struct{})
	go func() {
		defer close(serve2Done)
		noTransportSrv.Handler().ServeHTTP(ws2Rec, ws2Req)
	}()
	ws2BR := bufio.NewReader(c2)
	ws2Resp, err := http.ReadResponse(ws2BR, ws2Req)
	if err != nil || ws2Resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("ws2Resp = (%+v, %v)", ws2Resp, err)
	}
	if err := ws2Resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	_ = readServerWSFrame(t, ws2BR)
	if cErr := c2.Close(); cErr != nil {
		t.Fatal(cErr)
	}
	noTransportSrv.Publish(HudUpdate{Phase: "speaking", AgentText: "bye"})
	<-serve2Done
}

func TestHUDSendAndMediaBinaryProxy(t *testing.T) {
	t.Parallel()
	var gotSendProto, gotMediaProto []byte
	var gotSendAuth, gotSendCT string
	sendStatus := http.StatusOK
	sendBody := ""
	var mediaResp []byte

	srv, err := NewHudServer(HudConfig{
		NodeID:       "11111111-1111-4111-8111-111111111111",
		NodeName:     "laptop",
		NodeKey:      "secret-key",
		ClientOrigin: "https://duq.example",
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, rErr := io.ReadAll(req.Body)
			if rErr != nil {
				return nil, rErr
			}
			switch {
			case strings.HasSuffix(req.URL.Path, "/SendMessage"):
				gotSendProto = raw
				gotSendAuth = req.Header.Get("Authorization")
				gotSendCT = req.Header.Get("Content-Type")
				ct := "application/proto"
				if sendStatus != http.StatusOK {
					ct = "application/json"
				}
				return &http.Response{
					StatusCode: sendStatus,
					Status:     http.StatusText(sendStatus),
					Header:     http.Header{"Content-Type": []string{ct}},
					Body:       io.NopCloser(strings.NewReader(sendBody)),
				}, nil
			case strings.HasSuffix(req.URL.Path, "/GetTurnMedia"):
				gotMediaProto = raw
				if len(mediaResp) == 0 {
					return &http.Response{
						StatusCode: http.StatusNotFound,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"code":"not_found","message":"not found"}`)),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/proto"}},
					Body:       io.NopCloser(bytes.NewReader(mediaResp)),
				}, nil
			default:
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			}
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.Trim(srv.PathPrefix(), "/")
	h := srv.Handler()

	// UI HTML exposes multimodal composer controls.
	idxRec := httptest.NewRecorder()
	h.ServeHTTP(idxRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/", nil))
	if idxRec.Code != http.StatusOK || !strings.Contains(idxRec.Body.String(), "composeForm") || !strings.Contains(idxRec.Body.String(), "chatInput") {
		t.Fatalf("GET / = (%d), missing composer controls", idxRec.Code)
	}

	// Build multipart/form-data request with text + PNG + MP4.
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("id", "msg-42"); err != nil {
		t.Fatal(err)
	}
	if err := mw.WriteField("text", "look at these"); err != nil {
		t.Fatal(err)
	}
	fw1, err := mw.CreateFormFile("file", "shot.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw1.Write([]byte("png-raw")); err != nil {
		t.Fatal(err)
	}
	fw2, err := mw.CreateFormFile("file", "clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw2.Write([]byte("mp4-raw")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/send", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("POST /send = (%d, %s)", rec.Code, rec.Body.String())
	}
	if gotSendCT != "application/proto" || gotSendAuth != "node 11111111-1111-4111-8111-111111111111:secret-key" {
		t.Fatalf("upstream SendMessage headers ct=%q auth=%q", gotSendCT, gotSendAuth)
	}
	if !bytes.Contains(gotSendProto, []byte("look at these")) || !bytes.Contains(gotSendProto, []byte("png-raw")) || !bytes.Contains(gotSendProto, []byte("mp4-raw")) {
		t.Fatalf("encoded SendMessageRequest missing expected fields: %q", gotSendProto)
	}

	// Send validation & upstream error paths.
	getSend := httptest.NewRecorder()
	h.ServeHTTP(getSend, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/send", nil))
	if getSend.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /send = %d, want 405", getSend.Code)
	}
	var emptyBody bytes.Buffer
	emw := multipart.NewWriter(&emptyBody)
	if err := emw.WriteField("text", "   "); err != nil {
		t.Fatal(err)
	}
	if err := emw.Close(); err != nil {
		t.Fatal(err)
	}
	emptyReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/send", &emptyBody)
	emptyReq.Header.Set("Content-Type", emw.FormDataContentType())
	emptyRec := httptest.NewRecorder()
	h.ServeHTTP(emptyRec, emptyReq)
	if emptyRec.Code != http.StatusBadRequest {
		t.Fatalf("empty POST /send = %d, want 400", emptyRec.Code)
	}

	sendStatus = http.StatusBadRequest
	sendBody = `{"code":"failed_precondition","message":"attachments exceed limit"}`
	var errBody bytes.Buffer
	emw2 := multipart.NewWriter(&errBody)
	if err := emw2.WriteField("text", "hi"); err != nil {
		t.Fatal(err)
	}
	if err := emw2.Close(); err != nil {
		t.Fatal(err)
	}
	errReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/send", &errBody)
	errReq.Header.Set("Content-Type", emw2.FormDataContentType())
	errRec := httptest.NewRecorder()
	h.ServeHTTP(errRec, errReq)
	if errRec.Code != http.StatusPreconditionFailed || !strings.Contains(errRec.Body.String(), "attachments exceed limit") {
		t.Fatalf("upstream 412 /send = (%d, %s)", errRec.Code, errRec.Body.String())
	}

	// GET /media success + validation + 404.
	protoResp, err := proto.Marshal(&clientv1.GetTurnMediaResponse{
		Name:     "clip.mp4",
		MimeType: "video/mp4",
		Data:     []byte("mp4-raw"),
	})
	if err != nil {
		t.Fatal(err)
	}
	mediaResp = protoResp

	mRec := httptest.NewRecorder()
	h.ServeHTTP(mRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/media?turn=42&index=1", nil))
	if mRec.Code != http.StatusOK || mRec.Header().Get("Content-Type") != "video/mp4" || mRec.Body.String() != "mp4-raw" || len(gotMediaProto) == 0 {
		t.Fatalf("GET /media = (%d, ct=%q, body=%q)", mRec.Code, mRec.Header().Get("Content-Type"), mRec.Body.String())
	}

	mediaResp = nil
	m404 := httptest.NewRecorder()
	h.ServeHTTP(m404, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/media?turn=42&index=9", nil))
	if m404.Code != http.StatusNotFound {
		t.Fatalf("GET /media missing = %d, want 404", m404.Code)
	}
	for _, bad := range []string{"?turn=0&index=0", "?turn=42&index=-1"} {
		bRec := httptest.NewRecorder()
		h.ServeHTTP(bRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/media"+bad, nil))
		if bRec.Code != http.StatusBadRequest {
			t.Fatalf("GET /media%s = %d, want 400", bad, bRec.Code)
		}
	}
}

func TestHUDSendValidationAndErrors(t *testing.T) {
	t.Parallel()
	tok := "hud-tok-val"
	unconfigured := &HudServer{cfg: HudConfig{}}
	uRec := httptest.NewRecorder()
	unconfigured.handleSend(uRec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/send", nil))
	if uRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured /send = %d, want 503", uRec.Code)
	}
	gRec := httptest.NewRecorder()
	unconfigured.handleSend(gRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/send", nil))
	if gRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /send = %d, want 405", gRec.Code)
	}

	var rt roundTripFunc = func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/proto"}},
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	}
	srv := &HudServer{cfg: HudConfig{ClientOrigin: "https://core.example", Transport: rt}}

	// Non-multipart, empty message, empty file, 10 files ok, 11 files fail.
	badRec := httptest.NewRecorder()
	srv.handleSend(badRec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/send", strings.NewReader("plain")))
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("non-multipart = %d, want 400", badRec.Code)
	}

	postMultipart := func(build func(*multipart.Writer)) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		build(mw)
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/send", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		srv.handleSend(rec, req)
		return rec
	}

	mustField := func(mw *multipart.Writer, k, v string) {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	mustFile := func(mw *multipart.Writer, name, body string) {
		pw, err := mw.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			if _, err := pw.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
	}

	if rec := postMultipart(func(mw *multipart.Writer) { mustField(mw, "ignored", "x") }); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty multipart = %d, want 400", rec.Code)
	}
	if rec := postMultipart(func(mw *multipart.Writer) { mustFile(mw, "empty.txt", "") }); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty file = %d, want 400", rec.Code)
	}
	if rec := postMultipart(func(mw *multipart.Writer) {
		for range hudSendMaxFiles {
			mustFile(mw, ".", "a")
		}
	}); rec.Code != http.StatusOK {
		t.Fatalf("10 files = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	if rec := postMultipart(func(mw *multipart.Writer) {
		for range hudSendMaxFiles + 1 {
			mustFile(mw, "f.bin", "a")
		}
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("11 files = %d, want 400", rec.Code)
	}

	// Upstream 500 -> 502; transport error -> 502; connectCodeToHTTP mapping.
	srv.cfg.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusInternalServerError,
			Status:     "500 Internal",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"code":"internal","message":"fail"}`)),
		}, nil
	})
	if rec := postMultipart(func(mw *multipart.Writer) { mustField(mw, "text", "hi") }); rec.Code != http.StatusBadGateway {
		t.Fatalf("upstream 500 = %d, want 502", rec.Code)
	}
	srv.cfg.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("dial failed")
	})
	if rec := postMultipart(func(mw *multipart.Writer) { mustField(mw, "text", "hi") }); rec.Code != http.StatusBadGateway {
		t.Fatalf("transport err = %d, want 502", rec.Code)
	}
	for _, tc := range []struct {
		code connect.Code
		want int
	}{
		{connect.CodeInvalidArgument, http.StatusBadRequest},
		{connect.CodeOutOfRange, http.StatusBadRequest},
		{connect.CodeUnauthenticated, http.StatusUnauthorized},
		{connect.CodePermissionDenied, http.StatusForbidden},
		{connect.CodeNotFound, http.StatusNotFound},
		{connect.CodeAlreadyExists, http.StatusConflict},
		{connect.CodeAborted, http.StatusConflict},
		{connect.CodeFailedPrecondition, http.StatusPreconditionFailed},
		{connect.CodeResourceExhausted, http.StatusTooManyRequests},
		{connect.CodeInternal, http.StatusBadGateway},
	} {
		if got := connectCodeToHTTP(tc.code); got != tc.want {
			t.Fatalf("connectCodeToHTTP(%v) = %d, want %d", tc.code, got, tc.want)
		}
	}
}

func TestHUDMediaAndProtoCodec(t *testing.T) {
	t.Parallel()
	tok := "hud-tok-med"
	unconfigured := &HudServer{cfg: HudConfig{}}
	pRec := httptest.NewRecorder()
	unconfigured.handleMedia(pRec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/media", nil))
	if pRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /media = %d, want 405", pRec.Code)
	}
	nRec := httptest.NewRecorder()
	unconfigured.handleMedia(nRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/media?turn=1&index=0", nil))
	if nRec.Code != http.StatusNotFound {
		t.Fatalf("unconfigured /media = %d, want 404", nRec.Code)
	}

	srv := &HudServer{cfg: HudConfig{ClientOrigin: "https://core.example"}}
	srv.cfg.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("net down")
	})
	eRec := httptest.NewRecorder()
	srv.handleMedia(eRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/media?turn=1&index=0", nil))
	if eRec.Code != http.StatusBadGateway {
		t.Fatalf("transport err /media = %d, want 502", eRec.Code)
	}
	srv.cfg.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/proto"}},
			Body:       io.NopCloser(bytes.NewReader([]byte{0xff})),
		}, nil
	})
	cRec := httptest.NewRecorder()
	srv.handleMedia(cRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/media?turn=1&index=0", nil))
	if cRec.Code != http.StatusBadGateway {
		t.Fatalf("corrupt proto /media = %d, want 502", cRec.Code)
	}
	defaultMimeBytes, err := proto.Marshal(&clientv1.GetTurnMediaResponse{Data: []byte("ok")})
	if err != nil {
		t.Fatal(err)
	}
	srv.cfg.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/proto"}},
			Body:       io.NopCloser(bytes.NewReader(defaultMimeBytes)),
		}, nil
	})
	okRec := httptest.NewRecorder()
	srv.handleMedia(okRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/media?turn=1&index=0", nil))
	if okRec.Code != http.StatusOK || okRec.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("default mime /media = (%d, %q)", okRec.Code, okRec.Header().Get("Content-Type"))
	}

	if resolveHudMime("a.png", "application/octet-stream", nil) != "image/png" ||
		resolveHudMime("x.bin", "audio/ogg; codecs=opus", nil) != "audio/ogg" {
		t.Fatal("resolveHudMime mismatch")
	}
}

func TestHUDPublishConnectedStatus(t *testing.T) {
	t.Parallel()
	srv, err := NewHudServer(HudConfig{NodeName: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.Trim(srv.PathPrefix(), "/")
	checkConnected := func(want bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/state", nil))
		var v HudView
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if v.Connected != want {
			t.Fatalf("view.Connected = %v, want %v", v.Connected, want)
		}
	}
	checkConnected(true)
	falseVal := false
	srv.Publish(HudUpdate{Connected: &falseVal, Phase: "idle"})
	checkConnected(false)
	trueVal := true
	srv.Publish(HudUpdate{Connected: &trueVal, Phase: "idle"})
	checkConnected(true)
}

// Pipeline: Duck HUD broadcasts step highlights and halts ScreenAct on human takeover signal
func TestPipelineDuckHUDBroadcastsStepHighlightsAndHaltsScreenActOnHumanTakeoverSignal(t *testing.T) {
	t.Parallel()
	var stopActCount atomic.Int32
	srv, err := NewHudServer(HudConfig{
		NodeName: "laptop",
		Actions: HudActions{
			OnStopAct: func() { stopActCount.Add(1) },
		},
	})
	if err != nil {
		t.Fatalf("NewHudServer: %v", err)
	}
	desk := &recordingDesktop{}
	srv.AttachDesktop(desk)
	tok := strings.Trim(srv.PathPrefix(), "/")
	h := srv.Handler()

	for _, uiCheck := range []struct {
		path string
		want []string
	}{
		{"", []string{"actBar", "stopActBtn", "Esc×2"}},
		{"app.js", []string{"stop_act", "450", "Escape"}},
		{"styles.css", []string{".stop-act-btn", ".act-bar"}},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/"+uiCheck.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /%s = %d", uiCheck.path, rec.Code)
		}
		body := rec.Body.String()
		for _, needle := range uiCheck.want {
			if !strings.Contains(body, needle) {
				t.Fatalf("GET /%s missing %q", uiCheck.path, needle)
			}
		}
	}

	sseCtx, sseCancel := context.WithCancel(t.Context())
	sw := &sseWriter{header: make(http.Header), chunks: make(chan string, 16)}
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		h.ServeHTTP(sw, httptest.NewRequestWithContext(sseCtx, http.MethodGet, "/"+tok+"/events", nil))
	}()
	defer func() {
		sseCancel()
		<-sseDone
	}()

	initChunk := <-sw.chunks
	if !strings.Contains(initChunk, `"phase":"idle"`) {
		t.Fatalf("initial SSE chunk = %q, want idle", initChunk)
	}

	srv.ApplyAction("hide")
	hideChunk := <-sw.chunks
	if !strings.Contains(hideChunk, `"visible":false`) {
		t.Fatalf("hide SSE chunk = %q, want visible:false", hideChunk)
	}

	steps := []string{"Click Sign In (@e1)", "Type username (@e2)", "Press Enter"}
	runBatch := func(
		cursorPos func() (int, int, bool),
		afterStep func(stepIdx int, setCursor func(int, int), shouldInterrupt func() (string, bool)),
	) (completed int, interrupted bool, reason string) {
		onStep, setAgentCursor, shouldInterrupt, end := srv.BeginScreenAct(cursorPos)
		defer end()
		if r, stop := shouldInterrupt(); stop || r != "" {
			t.Fatalf("initial shouldInterrupt = (%q, %v), want (\"\", false)", r, stop)
		}
		for i, label := range steps {
			onStep(label, &HudRect{X: 200 + i*10, Y: 140, W: 96, H: 32})
			completed++
			afterStep(i, setAgentCursor, shouldInterrupt)
			if r, stop := shouldInterrupt(); stop {
				return completed, true, r
			}
		}
		return completed, false, ""
	}

	// Case A: Physical mouse displacement takeover > 12px.
	cx, cy, cok := 100, 100, true
	cursorFn := func() (int, int, bool) { return cx, cy, cok }
	completedA, interruptedA, reasonA := runBatch(cursorFn, func(stepIdx int, setCursor func(int, int), shouldInterrupt func() (string, bool)) {
		if stepIdx != 0 {
			return
		}
		setCursor(248, 156)
		stepChunk := <-sw.chunks
		if !strings.Contains(stepChunk, `"actStep":"Click Sign In (@e1)"`) ||
			!strings.Contains(stepChunk, `"actTarget":{"x":200,"y":140,"w":96,"h":32}`) ||
			!strings.Contains(stepChunk, `"visible":true`) {
			t.Fatalf("step-1 SSE chunk = %q", stepChunk)
		}
		desk.mu.Lock()
		revealed := len(desk.visible) > 0 && desk.visible[len(desk.visible)-1]
		desk.mu.Unlock()
		if !revealed {
			t.Fatalf("expected hidden HUD to be revealed on step 1, visible=%v", desk.visible)
		}

		srv.Publish(HudUpdate{Phase: "speaking", Level: 0.4, AgentText: "Clicking"})
		voiceChunk := <-sw.chunks
		if !strings.Contains(voiceChunk, `"phase":"speaking"`) ||
			!strings.Contains(voiceChunk, `"agentText":"Clicking"`) ||
			!strings.Contains(voiceChunk, `"actStep":"Click Sign In (@e1)"`) ||
			!strings.Contains(voiceChunk, `"actTarget":{"x":200,"y":140,"w":96,"h":32}`) {
			t.Fatalf("voice SSE chunk clobbered act state: %q", voiceChunk)
		}

		for _, jitter := range [][2]int{{296, 108}, {200, 204}} {
			cx, cy = jitter[0], jitter[1]
			if r, stop := shouldInterrupt(); stop {
				t.Fatalf("unexpected interrupt on <=48px jitter %v: %q", jitter, r)
			}
		}
		cx, cy = 297, 156
	})
	if completedA != 1 || !interruptedA || reasonA != "owner moved mouse" {
		t.Fatalf("Case A = (completed=%d, interrupted=%v, reason=%q)", completedA, interruptedA, reasonA)
	}
	endChunkA := <-sw.chunks
	if strings.Contains(endChunkA, `"actStep"`) || strings.Contains(endChunkA, `"actTarget"`) {
		t.Fatalf("Case A end SSE chunk did not clear act state: %q", endChunkA)
	}

	// Case B: POST /<token>/action {"action":"stop_act"} takeover.
	cx, cy = 100, 100
	completedB, interruptedB, reasonB := runBatch(cursorFn, func(stepIdx int, _ func(int, int), _ func() (string, bool)) {
		if stepIdx != 0 {
			return
		}
		stepChunk := <-sw.chunks
		if !strings.Contains(stepChunk, `"actStep":"Click Sign In (@e1)"`) ||
			!strings.Contains(stepChunk, `"actTarget":{"x":200,"y":140,"w":96,"h":32}`) {
			t.Fatalf("Case B step-1 SSE chunk = %q", stepChunk)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+tok+"/action", strings.NewReader(`{"action":"stop_act"}`))
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST stop_act = %d: %s", rec.Code, rec.Body.String())
		}
	})
	if stopActCount.Load() != 1 || completedB != 1 || !interruptedB || reasonB != "stopped from Duck HUD" {
		t.Fatalf("Case B = (stopAct=%d, completed=%d, interrupted=%v, reason=%q)", stopActCount.Load(), completedB, interruptedB, reasonB)
	}
	endChunkB := <-sw.chunks
	if strings.Contains(endChunkB, `"actStep"`) || strings.Contains(endChunkB, `"actTarget"`) {
		t.Fatalf("Case B end SSE chunk did not clear act state: %q", endChunkB)
	}
}

func TestHUDScreenActBoundaries(t *testing.T) {
	t.Parallel()
	var stopActCount atomic.Int32
	srv, err := NewHudServer(HudConfig{
		NodeName: "laptop",
		Actions: HudActions{
			OnStopAct: func() { stopActCount.Add(1) },
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	desk := &recordingDesktop{}
	srv.AttachDesktop(desk)
	tok := strings.Trim(srv.PathPrefix(), "/")

	// 1. Exact 48px non-interrupt boundaries and 49px negative X, positive Y, negative Y mouse drift thresholds + ok==false handling.
	cx, cy, cok := 200, 200, true
	onStep, setCursor, shouldInterrupt, end := srv.BeginScreenAct(func() (int, int, bool) { return cx, cy, cok })
	for _, boundary := range [][2]int{{152, 200}, {248, 200}, {200, 152}, {200, 248}} {
		cx, cy = boundary[0], boundary[1]
		if reason, stop := shouldInterrupt(); stop || reason != "" {
			t.Fatalf("48px boundary %v => (%q, %v), want (\"\", false)", boundary, reason, stop)
		}
	}
	for _, drift := range [][2]int{{151, 200}, {200, 249}, {200, 151}} {
		cx, cy = drift[0], drift[1]
		if reason, stop := shouldInterrupt(); !stop || reason != "owner moved mouse" {
			t.Fatalf("drift %v => (%q, %v), want (owner moved mouse, true)", drift, reason, stop)
		}
	}
	cok = false
	if reason, stop := shouldInterrupt(); stop || reason != "" {
		t.Fatalf("cursor ok=false => (%q, %v), want (\"\", false)", reason, stop)
	}

	// 2. Caller mutating *HudRect after onStep must not mutate stored view.
	rect := &HudRect{X: 10, Y: 20, W: 30, H: 40}
	onStep("Step 1", rect)
	rect.X = 999
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/state", nil))
	var view HudView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.ActTarget == nil || view.ActTarget.X != 10 {
		t.Fatalf("mutated caller rect leaked into view: %+v", view.ActTarget)
	}

	// 3. Stale callbacks after end() and across a new batch are safe no-ops.
	end()
	onStep("Stale Step", &HudRect{X: 1, Y: 2, W: 3, H: 4})
	setCursor(500, 500)
	if reason, stop := shouldInterrupt(); stop || reason != "" {
		t.Fatalf("stale shouldInterrupt after end = (%q, %v)", reason, stop)
	}
	end()

	onStep2, _, shouldInterrupt2, end2 := srv.BeginScreenAct(nil)
	if reason, stop := shouldInterrupt2(); stop || reason != "" {
		t.Fatalf("nil cursorPos shouldInterrupt = (%q, %v)", reason, stop)
	}
	// Stale callbacks from batch 1 must not affect active batch 2.
	onStep("From Batch 1", nil)
	end()
	onStep2("Batch 2", nil)
	srv.mu.Lock()
	gotStep := srv.view.ActStep
	srv.mu.Unlock()
	if gotStep != "Batch 2" {
		t.Fatalf("stale callback overwrote batch 2 step: %q", gotStep)
	}
	end2()

	// 4. Baseline cursor ok==false then becoming true does not trigger without setAgentCursor.
	cx, cy, cok = 0, 0, false
	_, setCursor3, shouldInterrupt3, end3 := srv.BeginScreenAct(func() (int, int, bool) { return cx, cy, cok })
	cx, cy, cok = 500, 500, true
	if reason, stop := shouldInterrupt3(); stop || reason != "" {
		t.Fatalf("unavailable baseline should not interrupt: (%q, %v)", reason, stop)
	}
	setCursor3(500, 500)
	cx = 548
	if reason, stop := shouldInterrupt3(); stop || reason != "" {
		t.Fatalf("sub-threshold 48px jitter should not interrupt: (%q, %v)", reason, stop)
	}
	cx = 549
	if reason, stop := shouldInterrupt3(); !stop || reason != "owner moved mouse" {
		t.Fatalf("after setAgentCursor drift => (%q, %v)", reason, stop)
	}
	end3()

	// 5. Publish with ActStep/ActTarget reveals hidden HUD without clobbering voice Phase/Level/Muted or calling SetStatus,
	// and ClearAct / idle stop_act clear ActStep/ActTarget cleanly.
	srv.Publish(HudUpdate{Phase: "listening", Level: 0.65, Muted: true})
	srv.ApplyAction("hide")
	desk.mu.Lock()
	statusesBefore := len(desk.statuses)
	desk.mu.Unlock()

	srv.Publish(HudUpdate{ActStep: "Published step", ActTarget: &HudRect{X: 5, Y: 6, W: 7, H: 8}})
	desk.mu.Lock()
	statusesAfter := len(desk.statuses)
	revealedByPublish := len(desk.visible) > 0 && desk.visible[len(desk.visible)-1]
	desk.mu.Unlock()
	if statusesAfter != statusesBefore || !revealedByPublish {
		t.Fatalf("act-only Publish status calls (%d->%d) or reveal (%v) mismatch", statusesBefore, statusesAfter, revealedByPublish)
	}

	srv.mu.Lock()
	v := srv.view
	srv.mu.Unlock()
	if v.Phase != "listening" || v.Level != 0.65 || !v.Muted || v.ActStep != "Published step" {
		t.Fatalf("act-only Publish clobbered voice state: %+v", v)
	}

	srv.Publish(HudUpdate{ActTarget: &HudRect{X: 9, Y: 9, W: 10, H: 10}})
	srv.mu.Lock()
	v = srv.view
	srv.mu.Unlock()
	if v.ActStep != "Published step" || v.ActTarget == nil || *v.ActTarget != (HudRect{X: 9, Y: 9, W: 10, H: 10}) {
		t.Fatalf("target-only Publish did not preserve ActStep or update ActTarget: %+v", v)
	}

	srv.ApplyAction("stop_act")
	if stopActCount.Load() != 1 {
		t.Fatalf("stopActCount = %d, want 1", stopActCount.Load())
	}
	srv.mu.Lock()
	clearedStep, clearedTarget := srv.view.ActStep, srv.view.ActTarget
	srv.mu.Unlock()
	if clearedStep != "" || clearedTarget != nil {
		t.Fatalf("idle stop_act did not clear act state: (%q, %+v)", clearedStep, clearedTarget)
	}

	srv.Publish(HudUpdate{ActStep: "To Clear", ActTarget: &HudRect{X: 1, Y: 1, W: 2, H: 2}})
	srv.Publish(HudUpdate{ClearAct: true})
	srv.mu.Lock()
	clearedStep, clearedTarget = srv.view.ActStep, srv.view.ActTarget
	srv.mu.Unlock()
	if clearedStep != "" || clearedTarget != nil {
		t.Fatalf("Publish ClearAct did not clear act state: (%q, %+v)", clearedStep, clearedTarget)
	}
}

func TestHUDPublishCallActiveBroadcastAndAssets(t *testing.T) {
	t.Parallel()
	srv, err := NewHudServer(HudConfig{NodeName: "laptop"})
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.Trim(srv.PathPrefix(), "/")
	h := srv.Handler()

	// Verify embedded UI assets contain hangupBtn and data-call.
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"", []string{"hangupBtn", "data-call"}},
		{"styles.css", []string{"hangup-btn", `data-call="true"`}},
		{"app.js", []string{"hangupBtn", "callActive", "formatCallDuration"}},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/"+tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /%s = %d, want 200", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, sub := range tc.want {
			if !strings.Contains(body, sub) {
				t.Fatalf("GET /%s missing %q", tc.path, sub)
			}
		}
	}

	sConn, cConn := net.Pipe()
	t.Cleanup(func() {
		if cErr := cConn.Close(); cErr != nil && !strings.Contains(cErr.Error(), "closed") {
			t.Error(cErr)
		}
	})
	wsReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/ws", nil)
	wsReq.Header.Set("Upgrade", "websocket")
	wsReq.Header.Set("Connection", "Upgrade")
	wsReq.Header.Set("Sec-WebSocket-Version", "13")
	wsReq.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString([]byte("16-byte-ws-nonce")))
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
		t.Fatalf("WS upgrade = (%+v, %v)", resp, err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	// Drain initial state + history frames.
	for range 2 {
		_ = readServerWSFrame(t, br)
	}

	checkWSState := func(want bool) {
		t.Helper()
		for range 4 {
			frame := readServerWSFrame(t, br)
			var msg struct {
				Type  string  `json:"type"`
				State HudView `json:"state"`
			}
			if json.Unmarshal([]byte(frame), &msg) == nil && msg.Type == "state" {
				if msg.State.CallActive != want {
					t.Fatalf("WS state.CallActive = %v, want %v (frame=%s)", msg.State.CallActive, want, frame)
				}
				return
			}
		}
		t.Fatalf("did not receive WS state frame for CallActive=%v", want)
	}

	srv.Publish(HudUpdate{Phase: "idle", CallActive: true})
	checkWSState(true)

	stateRec := httptest.NewRecorder()
	h.ServeHTTP(stateRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/state", nil))
	var view HudView
	if err := json.Unmarshal(stateRec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if !view.CallActive {
		t.Fatalf("HudView.CallActive = false, want true")
	}

	srv.Publish(HudUpdate{Phase: "idle", CallActive: false})
	checkWSState(false)

	writeMaskedWSFrame(t, cConn, 0x88, nil)
	<-done
}

func TestHUDActNoticeHoldLayoutAndBrowserDomain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		advance := func(d time.Duration) {
			waitCtx, cancel := context.WithTimeout(t.Context(), d)
			<-waitCtx.Done()
			cancel()
			synctest.Wait()
		}

		srv, err := NewHudServer(HudConfig{
			NodeName:      "laptop",
			ActNoticeHold: DefaultActNoticeHold,
		})
		if err != nil {
			t.Fatalf("NewHudServer: %v", err)
		}
		defer func() {
			if cErr := srv.Close(); cErr != nil {
				t.Errorf("Close: %v", cErr)
			}
		}()

		desk := &recordingDesktop{}
		srv.AttachDesktop(desk)
		tok := strings.Trim(srv.PathPrefix(), "/")
		h := srv.Handler()

		// UI assets expose live Acting / Takeover badge, domain tag, and hidden stop button rule.
		for _, check := range []struct {
			path string
			want []string
		}{
			{"", []string{"actDomainTag"}},
			{"app.js", []string{"Takeover", "Acting", "PAUSED", "actDomainTag", "appendInlineCodeNodes", "fenceLen"}},
			{"styles.css", []string{"height: 50px", `.stop-act-btn[hidden]`, `data-act-state="interrupted"`}},
		} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/"+check.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /%s = %d", check.path, rec.Code)
			}
			for _, needle := range check.want {
				if !strings.Contains(rec.Body.String(), needle) {
					t.Fatalf("GET /%s missing %q", check.path, needle)
				}
			}
		}

		readView := func() HudView {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/state", nil))
			var v HudView
			if uErr := json.Unmarshal(rec.Body.Bytes(), &v); uErr != nil {
				t.Fatalf("decode state: %v", uErr)
			}
			return v
		}

		// 1. Normal browser completion holds ActStateDone for 900ms, then clears and collapses layout.
		onStepB, _, shouldInterruptB, endB := srv.BeginAct(t.Context(), "browser", nil)
		onStepB("Open tab https://duq.dev", nil)
		vActive := readView()
		if vActive.ActDomain != ActDomainBrowser || vActive.ActState != ActStateActive || vActive.ActStep != "Open tab https://duq.dev" {
			t.Fatalf("active browser view = %+v", vActive)
		}
		if r, stop := shouldInterruptB(); stop || r != "" {
			t.Fatalf("browser shouldInterrupt = (%q, %v)", r, stop)
		}
		endB()

		vDone := readView()
		if vDone.ActDomain != ActDomainBrowser || vDone.ActState != ActStateDone || vDone.ActStep != "Open tab https://duq.dev" {
			t.Fatalf("held done browser view = %+v", vDone)
		}
		advance(500 * time.Millisecond)
		if readView().ActState != ActStateDone {
			t.Fatal("expected done notice still held at 500ms")
		}
		advance(500 * time.Millisecond)
		vCleared := readView()
		if vCleared.ActStep != "" || vCleared.ActState != "" || vCleared.ActDomain != "" {
			t.Fatalf("expected done notice cleared after 900ms, got %+v", vCleared)
		}

		// 2. Mouse-takeover interruption holds ActStateInterrupted ("Paused: owner moved mouse") for 2.5s.
		cx, cy := 100, 100
		onStepS, setCurS, shouldInterruptS, endS := srv.BeginScreenAct(func() (int, int, bool) { return cx, cy, true })
		onStepS("Step 1/2: click @e1", &HudRect{X: 80, Y: 90, W: 40, H: 20})
		setCurS(100, 100)
		cx = 160
		reason, stop := shouldInterruptS()
		if !stop || reason != "owner moved mouse" {
			t.Fatalf("mouse takeover = (%q, %v)", reason, stop)
		}
		endS()

		vPaused := readView()
		if vPaused.ActDomain != ActDomainScreen || vPaused.ActState != ActStateInterrupted ||
			vPaused.ActStep != "Paused: owner moved mouse" || vPaused.ActTarget != nil {
			t.Fatalf("held takeover view = %+v", vPaused)
		}
		advance(1500 * time.Millisecond)
		if readView().ActState != ActStateInterrupted {
			t.Fatal("expected takeover notice still held at 1.5s")
		}
		advance(1100 * time.Millisecond)
		if vAfter := readView(); vAfter.ActStep != "" || vAfter.ActState != "" {
			t.Fatalf("expected takeover notice cleared after 2.5s, got %+v", vAfter)
		}

		// 3. Starting a new batch while a takeover notice is held cancels the old timer without clearing the new batch.
		onStep3, _, shouldInterrupt3, end3 := srv.BeginAct(t.Context(), ActDomainBrowser, nil)
		onStep3("Step 1/2: click @e5", nil)
		srv.ApplyAction("stop_act")
		if r3, s3 := shouldInterrupt3(); !s3 || r3 != "stopped from Duck HUD" {
			t.Fatalf("stop_act interrupt = (%q, %v)", r3, s3)
		}
		end3()
		if got := readView(); got.ActState != ActStateInterrupted || got.ActStep != "Paused: stopped from Duck HUD" {
			t.Fatalf("stop_act paused view = %+v", got)
		}

		onStep4, _, _, end4 := srv.BeginAct(t.Context(), ActDomainScreen, nil)
		onStep4("Fresh active step", nil)
		advance(3 * time.Second)
		if got := readView(); got.ActState != ActStateActive || got.ActStep != "Fresh active step" {
			t.Fatalf("old hold timer clobbered fresh active batch: %+v", got)
		}
		end4()
		// Dismiss held notice immediately via stop_act.
		srv.ApplyAction("stop_act")
		if got := readView(); got.ActStep != "" || got.ActState != "" {
			t.Fatalf("idle stop_act did not dismiss held notice: %+v", got)
		}

		// 4. Empty batch without steps does not hold a spurious "done" notice, and Publish ClearAct resizes layout cleanly.
		_, _, _, endEmpty := srv.BeginAct(t.Context(), "", nil)
		endEmpty()
		if got := readView(); got.ActStep != "" || got.ActState != "" {
			t.Fatalf("empty batch held spurious state: %+v", got)
		}
		srv.Publish(HudUpdate{ActDomain: " browser ", ActState: ActStateActive, ActStep: "Direct step"})
		if got := readView(); got.ActDomain != ActDomainBrowser || got.ActState != ActStateActive || got.ActStep != "Direct step" {
			t.Fatalf("direct Publish act state = %+v", got)
		}
		srv.Publish(HudUpdate{ClearAct: true})
		if got := readView(); got.ActDomain != "" || got.ActState != "" || got.ActStep != "" {
			t.Fatalf("Publish ClearAct = %+v", got)
		}

		desk.mu.Lock()
		layouts := slices.Clone(desk.layouts)
		desk.mu.Unlock()
		wantLayouts := [][2]bool{
			{false, false}, // AttachDesktop
			{false, true},  // browser active
			{false, false}, // browser done hold expired
			{false, true},  // screen active -> held takeover
			{false, false}, // screen takeover hold expired
			{false, true},  // batch 3 active -> superseded by batch 4 -> held done
			{false, false}, // dismissed via stop_act
			{false, true},  // Publish Direct step
			{false, false}, // Publish ClearAct
		}
		if !slices.Equal(layouts, wantLayouts) {
			t.Fatalf("desktop SetLayout sequence = %v, want %v", layouts, wantLayouts)
		}
	})
}

// Pipeline: Persistent UI session holds Duck HUD and screen border across inter-step thinking and soft-pause auto-resume
func TestPipelinePersistentUISessionHoldsDuckHUDAndScreenBorderAcrossInterStepThinkingAndSoftPauseAutoResume(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		advance := func(d time.Duration) {
			waitCtx, cancel := context.WithTimeout(t.Context(), d)
			<-waitCtx.Done()
			cancel()
			synctest.Wait()
		}

		srv, err := NewHudServer(HudConfig{
			NodeName:       "laptop",
			ActNoticeHold:  DefaultActNoticeHold,
			ActSessionHold: DefaultActSessionHold,
		})
		if err != nil {
			t.Fatalf("NewHudServer: %v", err)
		}
		defer func() {
			if cErr := srv.Close(); cErr != nil {
				t.Errorf("Close: %v", cErr)
			}
		}()

		desk := &recordingDesktop{}
		srv.AttachDesktop(desk)
		tok := strings.Trim(srv.PathPrefix(), "/")
		handler := srv.Handler()

		readView := func() HudView {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/"+tok+"/state", nil))
			var v HudView
			if uErr := json.Unmarshal(rec.Body.Bytes(), &v); uErr != nil {
				t.Fatalf("decode state: %v", uErr)
			}
			return v
		}

		// Expand the chat drawer before starting so expanded+acting screen border persistence is verified too.
		srv.ApplyAction("toggle_expand")

		// 1. Batch 1 completes; ActSessionHold keeps SCREEN · WORKING and acting=true across a 5s thinking pause.
		h1 := srv.BeginActHandle(t.Context(), ActDomainScreen)
		h1.Step("Step 1/2: click @e1", &HudRect{X: 40, Y: 50, W: 80, H: 28})
		if v := readView(); v.ActDomain != ActDomainScreen || v.ActState != ActStateActive {
			t.Fatalf("active step 1 view = %+v", v)
		}
		h1.End()

		vWork := readView()
		if vWork.ActDomain != ActDomainScreen || vWork.ActState != ActStateWorking || vWork.ActTarget != nil {
			t.Fatalf("inter-step working view = %+v", vWork)
		}
		advance(5 * time.Second)
		if vMid := readView(); vMid.ActState != ActStateWorking {
			t.Fatalf("session dropped during 5s thinking gap: %+v", vMid)
		}

		// 2. Batch 2 triggers soft-pause on an accidental mouse nudge, then auto-resumes to active, then touches session.
		h2 := srv.BeginActHandle(t.Context(), ActDomainScreen)
		h2.Step("Step 2/2: fill @e2", &HudRect{X: 120, Y: 160, W: 140, H: 32})
		h2.Pause(true, "physical mouse moved")
		if vPaused := readView(); vPaused.ActState != ActStatePaused || vPaused.ActStep != "Mouse moved — resuming when idle…" {
			t.Fatalf("soft-paused view = %+v", vPaused)
		}
		h2.Pause(false, "")
		if vResumed := readView(); vResumed.ActState != ActStateActive || vResumed.ActStep != "Step 2/2: fill @e2" {
			t.Fatalf("auto-resumed view = %+v", vResumed)
		}
		h2.End()

		srv.TouchActSession(t.Context(), ActDomainScreen, "Capture screen snapshot")
		if vTouched := readView(); vTouched.ActState != ActStateWorking {
			t.Fatalf("after TouchActSession view = %+v", vTouched)
		}

		// 3. Session lease expires after DefaultActSessionHold -> ActStateDone (900ms) -> cleared & acting=false.
		advance(DefaultActSessionHold + 50*time.Millisecond)
		if vDone := readView(); vDone.ActState != ActStateDone || vDone.ActStep != "Session complete" {
			t.Fatalf("expired session done view = %+v", vDone)
		}
		advance(hudDoneHoldCap + 50*time.Millisecond)
		if vClear := readView(); vClear.ActStep != "" || vClear.ActState != "" {
			t.Fatalf("cleared session view = %+v", vClear)
		}

		// 4. EndActSession immediately concludes a held BROWSER · WORKING session when the last tab closes.
		hb := srv.BeginActHandle(t.Context(), ActDomainBrowser)
		hb.Step("Open tab https://duq.dev", nil)
		hb.End()
		if readView().ActState != ActStateWorking {
			t.Fatal("expected BROWSER · WORKING before EndActSession")
		}
		srv.EndActSession(t.Context(), ActDomainBrowser)
		if vBDone := readView(); vBDone.ActDomain != ActDomainBrowser || vBDone.ActState != ActStateDone {
			t.Fatalf("after EndActSession view = %+v", vBDone)
		}
		advance(hudDoneHoldCap + 50*time.Millisecond)
		if vBClear := readView(); vBClear.ActStep != "" {
			t.Fatalf("browser session not cleared: %+v", vBClear)
		}

		desk.mu.Lock()
		layouts := slices.Clone(desk.layouts)
		desk.mu.Unlock()
		wantLayouts := [][2]bool{
			{false, false}, // AttachDesktop
			{true, false},  // toggle_expand while idle
			{true, true},   // screen session begins (kept continuously across batch 1 -> thinking -> soft pause -> batch 2 -> done!)
			{true, false},  // screen session done hold expired
			{true, true},   // browser session begins
			{true, false},  // browser EndActSession done hold expired
		}
		if !slices.Equal(layouts, wantLayouts) {
			t.Fatalf("desktop SetLayout sequence = %v, want %v", layouts, wantLayouts)
		}
	})
}

package nodemobile_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
	"github.com/duq-ecosystem/duq/pkg/nodemobile"
)

type fakeAudio struct {
	mu        sync.Mutex
	frames    chan []byte
	played    [][]byte
	flushed   int
	playedCh  chan struct{}
	flushedCh chan struct{}
}

func newFakeAudio() *fakeAudio {
	return &fakeAudio{
		frames:    make(chan []byte, 8),
		playedCh:  make(chan struct{}, 8),
		flushedCh: make(chan struct{}, 8),
	}
}

func (a *fakeAudio) ReadPCM(buf []byte) (int, error) {
	frame, ok := <-a.frames
	if !ok {
		return 0, io.EOF
	}
	n := copy(buf, frame)
	return n, nil
}

func (a *fakeAudio) WritePCM(pcm []byte) error {
	a.mu.Lock()
	a.played = append(a.played, bytes.Clone(pcm))
	a.mu.Unlock()
	select {
	case a.playedCh <- struct{}{}:
	default:
	}
	return nil
}

func (a *fakeAudio) FlushPlayback() error {
	a.mu.Lock()
	a.flushed++
	a.mu.Unlock()
	select {
	case a.flushedCh <- struct{}{}:
	default:
	}
	return nil
}

func (a *fakeAudio) EncodeOpus(pcm []byte) ([]byte, error) {
	return bytes.Clone(pcm), nil
}

func (a *fakeAudio) DecodeOpus(opus []byte) ([]byte, error) {
	return bytes.Clone(opus), nil
}

type fakeHudListener struct {
	mu     sync.Mutex
	events []nodemobile.HudUpdate
	connCh chan bool
}

func newFakeHudListener() *fakeHudListener {
	return &fakeHudListener{connCh: make(chan bool, 8)}
}

func (l *fakeHudListener) OnHud(snap nodemobile.HudUpdate) {
	l.mu.Lock()
	l.events = append(l.events, snap)
	l.mu.Unlock()
	if snap.Connected {
		select {
		case l.connCh <- true:
		default:
		}
	}
}

type fakeVoiceServer struct {
	voicev1.UnimplementedVoiceServiceServer
	gotUp chan *voicev1.AudioUp
}

func (v *fakeVoiceServer) Stream(stream grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown]) error {
	sentAudio := false
	sentClear := false
	for {
		msg, err := stream.Recv()
		if err != nil {
			return err
		}
		select {
		case v.gotUp <- msg:
		default:
		}
		if len(msg.GetOpusFrame()) > 0 && !sentAudio {
			sentAudio = true
			if err := stream.Send(&voicev1.AudioDown{
				Epoch:     1,
				Seq:       1,
				OpusFrame: []byte{1, 2, 3, 4},
			}); err != nil {
				return err
			}
		}
		if msg.GetAckDownSeq() >= 1 && !sentClear {
			sentClear = true
			if err := stream.Send(&voicev1.AudioDown{
				Epoch:   2,
				Control: voicev1.Control_CONTROL_CLEAR,
			}); err != nil {
				return err
			}
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

// Pipeline: Mobile bridge parses invites, claims credentials, and runs a voice and file session
func TestPipelineMobileBridgeParsesInvitesClaimsCredentialsAndRunsAVoiceAndFileSession(t *testing.T) {
	t.Parallel()

	// 1. ParseInvite cases.
	for _, tc := range []struct {
		raw        string
		wantOrigin string
		wantToken  string
		wantErr    bool
	}{
		{
			raw:        "duq://pair?origin=https%3A%2F%2Fduq.example.com%2F&token=tok123",
			wantOrigin: "https://duq.example.com",
			wantToken:  "tok123",
		},
		{
			raw:        "https://duq.example.com/node-install/tok456/android",
			wantOrigin: "https://duq.example.com",
			wantToken:  "tok456",
		},
		{
			raw:        "curl -fsSL https://duq.example.com/node-install/tok789 | sh",
			wantOrigin: "https://duq.example.com",
			wantToken:  "tok789",
		},
		{raw: "", wantErr: true},
		{raw: "duq://other?origin=https://a&token=b", wantErr: true},
		{raw: "duq://pair?origin=ftp://bad&token=b", wantErr: true},
		{raw: "duq://pair?origin=https://a&token=bad/tok", wantErr: true},
		{raw: "not-a-link", wantErr: true},
	} {
		got, err := nodemobile.ParseInvite(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseInvite(%q) = %+v, want error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseInvite(%q) = %v", tc.raw, err)
		}
		if got.Origin != tc.wantOrigin || got.Token != tc.wantToken {
			t.Errorf("ParseInvite(%q) = %+v, want origin=%q token=%q", tc.raw, got, tc.wantOrigin, tc.wantToken)
		}
	}

	// 2. Claim cases.
	validKey := strings.Repeat("ab", 32)
	claimBody := strings.Join([]string{
		"phone-1",
		"duq.example.com:9090",
		validKey,
		"pin-value",
		"My Phone",
		"https://duq.example.com",
		"11111111-1111-4111-8111-111111111111",
	}, "\n") + "\n"
	claimed, err := nodemobile.Claim(t.Context(), roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || !strings.HasSuffix(req.URL.Path, "/node-install/tok1/claim") {
			t.Errorf("unexpected claim request: %s %s", req.Method, req.URL.String())
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(claimBody)),
		}, nil
	}).Do, "https://duq.example.com/", "tok1")
	if err != nil {
		t.Fatalf("Claim() = %v", err)
	}
	if claimed.Name != "phone-1" || claimed.Key != validKey || claimed.ID != "11111111-1111-4111-8111-111111111111" {
		t.Errorf("Claim() = %+v", claimed)
	}
	if _, err := nodemobile.Claim(t.Context(), nil, "https://a", "t"); err == nil {
		t.Errorf("Claim(nil) = nil, want error")
	}
	if _, err := nodemobile.Claim(t.Context(), roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
	}).Do, "https://a", "t"); err == nil {
		t.Errorf("Claim(404) = nil, want error")
	}

	// 3. NewFiles scoped relative/absolute/traversal.
	root := t.TempDir()
	files := nodemobile.NewFiles(root)
	if _, err := files.OpenWrite("../escape.txt", 0o600, true, 0); err == nil {
		t.Errorf("OpenWrite(../escape.txt) = nil, want error")
	}
	if _, _, _, err := files.OpenRead(""); err == nil {
		t.Errorf("OpenRead(\"\") = nil, want error")
	}
	if _, _, err := files.StatPartial("../escape.txt"); err == nil {
		t.Errorf("StatPartial(../escape.txt) = nil, want error")
	}
	wh, err := files.OpenWrite("sub/hello.txt", 0o600, true, 0)
	if err != nil {
		t.Fatalf("OpenWrite(sub/hello.txt) = %v", err)
	}
	if _, err := wh.Write([]byte("hello mobile")); err != nil {
		t.Fatalf("Write() = %v", err)
	}
	if err := wh.Commit(); err != nil {
		t.Fatalf("Commit() = %v", err)
	}
	if _, exists, err := files.StatPartial("sub/hello.txt"); err != nil || exists {
		t.Errorf("StatPartial() = _, %v, %v; want false, nil", exists, err)
	}
	rc, size, _, err := files.OpenRead(filepath.Join(root, "sub", "hello.txt"))
	if err != nil {
		t.Fatalf("OpenRead() = %v", err)
	}
	gotData, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("ReadAll() = %v", err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close() = %v", err)
	}
	if size != 12 || string(gotData) != "hello mobile" {
		t.Errorf("OpenRead() = %q (%d), want hello mobile", string(gotData), size)
	}

	// 4. ClientCredentials validation.
	secStore := secretstest.New()
	_, pin, err := tunneltls.EnsureCert(t.Context(), secStore)
	if err != nil {
		t.Fatalf("EnsureCert() = %v", err)
	}
	if _, err := nodemobile.ClientCredentials(pin); err != nil {
		t.Errorf("ClientCredentials(valid) = %v", err)
	}
	if _, err := nodemobile.ClientCredentials("bad-pin"); err == nil {
		t.Errorf("ClientCredentials(bad-pin) = nil, want error")
	}

	// 5. Live Session over bufconn with Link + VoiceService.
	name, err := nodes.ParseName("phone-1")
	if err != nil {
		t.Fatalf("ParseName() = %v", err)
	}
	key, err := nodes.ParseKey(validKey)
	if err != nil {
		t.Fatalf("ParseKey() = %v", err)
	}
	if err := secStore.Put(t.Context(), secrets.Node(name.String()), key.Hash()); err != nil {
		t.Fatalf("Put node secret: %v", err)
	}

	voiceSrv := &fakeVoiceServer{gotUp: make(chan *voicev1.AudioUp, 8)}
	voiceLis := bufconn.Listen(1 << 20)
	vGrpc := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(vGrpc, voiceSrv)
	go func() {
		if err := vGrpc.Serve(voiceLis); err != nil {
			t.Logf("voice serve: %v", err)
		}
	}()
	t.Cleanup(vGrpc.Stop)

	vConn, err := grpc.NewClient("passthrough:///voice",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return voiceLis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial voice: %v", err)
	}
	t.Cleanup(func() {
		if err := vConn.Close(); err != nil {
			t.Logf("close vConn: %v", err)
		}
	})

	lnk := link.New(secStore, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(vConn)))
	coreLis := bufconn.Listen(1 << 20)
	cGrpc := grpc.NewServer()
	cGrpc.RegisterService(lnk.Service())
	nodev1.RegisterNodeVoiceServiceServer(cGrpc, lnk)
	go func() {
		if err := cGrpc.Serve(coreLis); err != nil {
			t.Logf("core serve: %v", err)
		}
	}()
	t.Cleanup(cGrpc.Stop)

	mConn, err := grpc.NewClient("passthrough:///core",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return coreLis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("dial core: %v", err)
	}
	t.Cleanup(func() {
		if err := mConn.Close(); err != nil {
			t.Logf("close mConn: %v", err)
		}
	})

	audio := newFakeAudio()
	hud := newFakeHudListener()
	sess, err := nodemobile.Start(t.Context(), mConn, nodemobile.Config{
		Name:      "phone-1",
		Title:     "My Phone",
		Revision:  "rev123",
		FilesRoot: root,
	}, validKey, audio, hud)
	if err != nil {
		t.Fatalf("Start() = %v", err)
	}

	select {
	case <-hud.connCh:
	case <-t.Context().Done():
		t.Fatal("timed out waiting for HUD connected event")
	}

	ver, err := lnk.Version(t.Context(), name, "req-1")
	if err != nil || ver != "android-rev123" {
		t.Errorf("Version() = %q, %v; want android-rev123", ver, err)
	}

	sess.SetMuted(true)
	if !sess.Muted() {
		t.Errorf("Muted() = false, want true")
	}
	if sess.ToggleMute() {
		t.Errorf("ToggleMute() = true, want false")
	}
	sess.TriggerListen()
	audio.frames <- bytes.Repeat([]byte{0x10}, 640)

	select {
	case <-audio.playedCh:
	case <-t.Context().Done():
		t.Fatal("timed out waiting for audio playback")
	}
	select {
	case <-audio.flushedCh:
	case <-t.Context().Done():
		t.Fatal("timed out waiting for audio flush")
	}

	sess.StopListen()
	close(audio.frames)
	if err := sess.Stop(); err != nil {
		t.Errorf("Stop() = %v", err)
	}
}

func TestStartValidationAndNilSession(t *testing.T) {
	t.Parallel()

	var nilSess *nodemobile.Session
	nilSess.TriggerListen()
	nilSess.StopListen()
	nilSess.SetMuted(true)
	if nilSess.ToggleMute() || nilSess.Muted() {
		t.Errorf("nil Session mute methods should return false")
	}
	if err := nilSess.Stop(); err != nil {
		t.Errorf("nil Session.Stop() = %v", err)
	}
	if err := nilSess.Wait(); err != nil {
		t.Errorf("nil Session.Wait() = %v", err)
	}

	if _, err := nodemobile.Start(t.Context(), nil, nodemobile.Config{Name: "a"}, "k", nil, nil); err == nil {
		t.Errorf("Start(nil conn) = nil, want error")
	}
	if _, err := nodemobile.Claim(t.Context(), roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("boom")
	}).Do, "", ""); err == nil {
		t.Errorf("Claim(empty) = nil, want error")
	}
	if _, err := nodemobile.Claim(t.Context(), roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("only-one-line"))}, nil
	}).Do, "https://a", "t"); err == nil {
		t.Errorf("Claim(incomplete) = nil, want error")
	}
}

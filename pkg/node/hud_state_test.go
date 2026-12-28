package node_test

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/pkg/node"
)

func TestVoiceHudTelemetryMuteAndPushToTalk(t *testing.T) {
	t.Parallel()
	key, err := nodes.ParseKey(alphaKey)
	if err != nil {
		t.Fatal(err)
	}
	store := secretstest.New()
	if err := store.Put(t.Context(), secrets.Node("alpha"), key.Hash()); err != nil {
		t.Fatal(err)
	}

	p7 := newFakeP7()
	p7Srv := grpc.NewServer()
	voicev1.RegisterVoiceServiceServer(p7Srv, p7)
	p7Lis := bufconn.Listen(1 << 20)
	go func() {
		if sErr := p7Srv.Serve(p7Lis); sErr != nil {
			t.Log(sErr)
		}
	}()
	t.Cleanup(p7Srv.Stop)

	p7Conn, err := grpc.NewClient("passthrough:///p7-hud",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p7Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cErr := p7Conn.Close(); cErr != nil {
			t.Error(cErr)
		}
	})

	l := link.New(store, slog.New(slog.DiscardHandler), link.WithVoiceClient(voicev1.NewVoiceServiceClient(p7Conn)))
	p1 := grpc.NewServer(grpc.StreamInterceptor(l.Authenticate))
	p1.RegisterService(l.Service())
	nodev1.RegisterNodeVoiceServiceServer(p1, l)
	p1Lis := bufconn.Listen(1 << 20)
	go func() {
		if sErr := p1.Serve(p1Lis); sErr != nil {
			t.Log(sErr)
		}
	}()
	t.Cleanup(p1.Stop)

	p1Conn, err := grpc.NewClient("passthrough:///p1-hud",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return p1Lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cErr := p1Conn.Close(); cErr != nil {
			t.Error(cErr)
		}
	})

	now := time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	curNow := func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		nowMu.Lock()
		now = now.Add(d)
		nowMu.Unlock()
	}

	var snapsMu sync.Mutex
	var snaps []node.HudSnapshot
	gotSnap := make(chan struct{}, 64)
	onHud := func(s node.HudSnapshot) {
		snapsMu.Lock()
		snaps = append(snaps, s)
		snapsMu.Unlock()
		select {
		case gotSnap <- struct{}{}:
		default:
		}
	}
	hasSnap := func(pred func(node.HudSnapshot) bool) bool {
		snapsMu.Lock()
		defer snapsMu.Unlock()
		for _, s := range snaps {
			if pred(s) {
				return true
			}
		}
		return false
	}
	waitSnap := func(desc string, pred func(node.HudSnapshot) bool) {
		t.Helper()
		for !hasSnap(pred) {
			select {
			case <-gotSnap:
			case <-t.Context().Done():
				t.Fatalf("timed out waiting for %s; snaps=%+v", desc, snaps)
			}
		}
	}

	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	rec := newFakeRecorder()
	player := newFakePlayer()
	wake := &fakeWake{}
	ctrl := node.NewVoiceController()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		if rErr := node.Run(ctx, p1Conn, node.Node{
			Name:         node.FromNodesName(alpha),
			Title:        "Ноутбук",
			Revision:     "R-hud",
			Log:          slog.New(slog.DiscardHandler),
			TellReady:    func(context.Context) error { return nil },
			VoiceControl: ctrl,
			OnHud:        onHud,
			Voice: &node.Voice{
				Recorder: rec,
				Player:   player,
				Codec:    fakeCodec{},
				Wake:     wake,
				Now:      curNow,
			},
		}, node.FromNodesKey(key)); rErr != nil && ctx.Err() == nil {
			t.Log(rErr)
		}
	}()

	<-p7.gotUp
	waitSnap("Connected=true", func(s node.HudSnapshot) bool { return s.Connected && s.Title == "Ноутбук" })

	// 1. TriggerListen (Push-to-Talk) opens mic capture without wake word and emits HudListening + RMS.
	ctrl.TriggerListen()
	loud := make([]byte, 640)
	for k := range len(loud) / 2 {
		loud[2*k] = 0x00
		loud[2*k+1] = 0x40
	}
	advance(50 * time.Millisecond)
	rec.frames <- loud
	select {
	case <-p7.gotUp:
	case <-t.Context().Done():
		t.Fatal("expected uplink frame after TriggerListen")
	}
	waitSnap("HudListening with MicLevel", func(s node.HudSnapshot) bool {
		return s.Phase == node.HudListening && s.MicLevel > 0.3
	})

	// 2. Downstream HudState updates Phase, UserText, StatusText.
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 1,
		Hud: &voicev1.HudState{
			Phase:      voicev1.HudPhase_HUD_PHASE_THINKING,
			UserText:   "Сколько времени?",
			StatusText: "Проверяю",
		},
	}
	waitSnap("HudThinking", func(s node.HudSnapshot) bool {
		return s.Phase == node.HudThinking && s.UserText == "Сколько времени?" && s.StatusText == "Проверяю"
	})

	// 3. ToggleMute drops captured frames and emits Muted=true, MicLevel=0.
	if !ctrl.ToggleMute() {
		t.Fatal("ToggleMute() = false, want true")
	}
	advance(50 * time.Millisecond)
	rec.frames <- loud
	waitSnap("Muted=true", func(s node.HudSnapshot) bool { return s.Muted && s.MicLevel == 0 })

	// 4. StopListen resets phase to HudIdle and clears stale UserText/StatusText.
	ctrl.StopListen()
	waitSnap("HudIdle after StopListen", func(s node.HudSnapshot) bool {
		return s.Phase == node.HudIdle && s.UserText == "" && s.StatusText == ""
	})

	// 5. Downstream HUD_PHASE_IDLE proto in next epoch clears StatusText when empty.
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 2,
		Hud: &voicev1.HudState{
			Phase:      voicev1.HudPhase_HUD_PHASE_THINKING,
			StatusText: "Проверяю GitHub",
		},
	}
	waitSnap("HudThinking status", func(s node.HudSnapshot) bool {
		return s.Phase == node.HudThinking && s.StatusText == "Проверяю GitHub"
	})
	p7.downCh <- &voicev1.AudioDown{
		Node:  "alpha",
		Epoch: 2,
		Hud:   &voicev1.HudState{Phase: voicev1.HudPhase_HUD_PHASE_IDLE},
	}
	waitSnap("HudIdle clears StatusText", func(s node.HudSnapshot) bool {
		return s.Phase == node.HudIdle && s.StatusText == ""
	})
}

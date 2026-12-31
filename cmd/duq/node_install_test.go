package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/client"
	nestlink "github.com/duq-ecosystem/duq/internal/nest/link"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	nodesmanager "github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

type stubInstallNodes struct {
	records map[string]nodes.Record
	invites map[string]nodes.Invite
}

func newStubInstallNodes() *stubInstallNodes {
	return &stubInstallNodes{
		records: make(map[string]nodes.Record),
		invites: make(map[string]nodes.Invite),
	}
}

func (s *stubInstallNodes) Upsert(_ context.Context, r nodes.Record) error {
	s.records[r.Name.String()] = r
	return nil
}

func (s *stubInstallNodes) SetMeta(_ context.Context, name nodes.Name, id, title string, description *string) error {
	r := s.records[name.String()]
	r.Name = name
	if r.ID == "" {
		r.ID = id
	}
	r.Title = title
	if description != nil {
		r.Description = *description
	}
	s.records[name.String()] = r
	return nil
}

func (s *stubInstallNodes) Touch(_ context.Context, _ nodes.Name, _ time.Time) error { return nil }

func (s *stubInstallNodes) List(_ context.Context) ([]nodes.Record, error) {
	out := make([]nodes.Record, 0, len(s.records))
	for _, r := range s.records {
		out = append(out, r)
	}
	return out, nil
}

func (s *stubInstallNodes) Delete(_ context.Context, name nodes.Name) error {
	delete(s.records, name.String())
	return nil
}

func (s *stubInstallNodes) PutInvite(_ context.Context, inv nodes.Invite) error {
	s.invites[inv.TokenHash] = inv
	return nil
}

func (s *stubInstallNodes) GetInvite(_ context.Context, hash string, now time.Time) (nodes.Invite, bool, error) {
	inv, ok := s.invites[hash]
	if !ok || !inv.ExpiresAt.After(now) {
		return nodes.Invite{}, false, nil
	}
	return inv, true, nil
}

func (s *stubInstallNodes) ClaimInvite(_ context.Context, hash string, now time.Time) (nodes.Invite, bool, error) {
	inv, ok := s.invites[hash]
	if !ok || !inv.ExpiresAt.After(now) {
		return nodes.Invite{}, false, nil
	}
	delete(s.invites, hash)
	return inv, true, nil
}

type stubCtrl struct {
	err error
}

func (s stubCtrl) Upgrade(context.Context, nodes.Name, string) error { return s.err }
func (s stubCtrl) Disconnect(nodes.Name)                             {}

func TestCoreNodesAddr(t *testing.T) {
	t.Parallel()
	if got := coreNodesAddr("https://duq.example:8443", "9091", ":9090"); got != "duq.example:9091" {
		t.Fatalf("coreNodesAddr(explicit) = %q", got)
	}
	if got := coreNodesAddr("https://duq.example", "", ":9443"); got != "duq.example:9443" {
		t.Fatalf("coreNodesAddr(nodesAddr fallback) = %q", got)
	}
	if got := coreNodesAddr("", "", ""); got != "127.0.0.1:9090" {
		t.Fatalf("coreNodesAddr(empty) = %q", got)
	}
}

func TestNodeActionsAdapterAndInstallHandler(t *testing.T) {
	t.Parallel()
	db := newStubInstallNodes()
	keys := secretstest.New()
	mgr := nodesmanager.New(nodesmanager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      stubCtrl{},
		Connected:    func() map[string]bool { return map[string]bool{"living": true} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		Revision:     "rev-1",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
	})
	adapter := nodeActionsAdapter{mgr: mgr}

	offer, err := adapter.Invite(t.Context(), "living", "Гостиная", "ПК в гостиной")
	if err != nil || offer.Name != "living" || offer.ID == "" || offer.Description != "ПК в гостиной" || !strings.Contains(offer.InstallCommand, "https://duq.example/node-install/") {
		t.Fatalf("adapter.Invite = (%+v, %v)", offer, err)
	}
	if _, err := adapter.Invite(t.Context(), "Bad Name", "X", ""); err == nil {
		t.Fatal("expected error for invalid invite name")
	}
	desc := "На кухне"
	st, err := adapter.Rename(t.Context(), "living", "Кухня", &desc)
	if err != nil || st.Title != "Кухня" || st.Description != desc {
		t.Fatalf("adapter.Rename = (%+v, %v)", st, err)
	}
	if _, err := adapter.Rename(t.Context(), "Bad Name", "X", nil); err == nil {
		t.Fatal("expected error for invalid rename node name")
	}
	if ver, err := adapter.Upgrade(t.Context(), "living", "req-1"); err != nil || ver != "rev-1" {
		t.Fatalf("adapter.Upgrade = (%q, %v)", ver, err)
	}
	if err := adapter.Remove(t.Context(), "living"); err != nil {
		t.Fatalf("adapter.Remove error = %v", err)
	}

	// Build temporary voice assets tar.gz generator.
	tmp := t.TempDir()
	wakeDir := filepath.Join(tmp, "wake")
	capiDir := filepath.Join(tmp, "capi")
	if err := os.MkdirAll(wakeDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(capiDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wakeDir, "hey_duq.onnx"), []byte("onnx"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(capiDir, "libonnxruntime.so.1.20.0"), []byte("so"), 0o600); err != nil {
		t.Fatal(err)
	}

	offer2, err := mgr.Invite(t.Context(), "bedroom", "Спальня", "")
	if err != nil {
		t.Fatal(err)
	}
	_, token, _ := strings.Cut(offer2.InstallCommand, "/node-install/")
	token, _, _ = strings.Cut(token, " ")

	handler := nodeInstallHandler(
		mgr,
		func() ([]byte, error) { return []byte("ELF-BIN"), nil },
		func(w io.Writer) error { return writeVoiceAssetsTarGzFrom(w, wakeDir, capiDir) },
	)

	req := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	if res := req(http.MethodGet, "/node-install/"); res.Code != http.StatusNotFound {
		t.Fatalf("empty token = %d, want 404", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/"+token+"/unknown"); res.Code != http.StatusNotFound {
		t.Fatalf("unknown subpath = %d, want 404", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/badtoken"); res.Code != http.StatusNotFound {
		t.Fatalf("bad token script = %d, want 404", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/"+token); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "duq-node") {
		t.Fatalf("GET script = %d", res.Code)
	}
	if res := req(http.MethodPost, "/node-install/"+token+"/duq-node"); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST duq-node = %d, want 405", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/badtoken/duq-node"); res.Code != http.StatusNotFound {
		t.Fatalf("bad token duq-node = %d, want 404", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/"+token+"/duq-node"); res.Code != http.StatusOK || res.Body.String() != "ELF-BIN" {
		t.Fatalf("GET duq-node = %d %q", res.Code, res.Body.String())
	}
	if res := req(http.MethodPost, "/node-install/"+token+"/voice-assets.tar.gz"); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST voice-assets = %d, want 405", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/badtoken/voice-assets.tar.gz"); res.Code != http.StatusNotFound {
		t.Fatalf("bad token voice-assets = %d, want 404", res.Code)
	}
	resVoice := req(http.MethodGet, "/node-install/"+token+"/voice-assets.tar.gz")
	if resVoice.Code != http.StatusOK {
		t.Fatalf("GET voice-assets = %d", resVoice.Code)
	}
	gz, err := gzip.NewReader(bytes.NewReader(resVoice.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var names []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, hdr.Name)
	}
	if len(names) != 3 {
		t.Fatalf("voice-assets tar entries = %v, want 3 entries", names)
	}

	if res := req(http.MethodGet, "/node-install/"+token+"/claim"); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET claim = %d, want 405", res.Code)
	}
	if res := req(http.MethodPost, "/node-install/"+token+"/claim"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "bedroom\n") {
		t.Fatalf("POST claim(1) = %d %q", res.Code, res.Body.String())
	}
	if res := req(http.MethodPost, "/node-install/"+token+"/claim"); res.Code != http.StatusNotFound {
		t.Fatalf("POST claim(2) = %d, want 404", res.Code)
	}

	// Cover error paths in voice assets tar generation and handler readers.
	var errBuf bytes.Buffer
	if err := writeVoiceAssetsTarGzFrom(&errBuf, filepath.Join(tmp, "missing-wake"), capiDir); err == nil {
		t.Fatal("expected error for missing wake dir")
	}
	if err := writeVoiceAssetsTarGzFrom(&errBuf, wakeDir, filepath.Join(tmp, "missing-capi")); err == nil {
		t.Fatal("expected error for missing capi dir")
	}
	offer3, err := mgr.Invite(t.Context(), "hall", "Коридор", "")
	if err != nil {
		t.Fatal(err)
	}
	_, tok3, _ := strings.Cut(offer3.InstallCommand, "/node-install/")
	tok3, _, _ = strings.Cut(tok3, " ")
	errHandler := nodeInstallHandler(
		mgr,
		func() ([]byte, error) { return nil, errors.New("boom bin") },
		func(io.Writer) error { return errors.New("boom voice") },
	)
	for _, path := range []string{"/node-install/" + tok3 + "/duq-node", "/node-install/" + tok3 + "/voice-assets.tar.gz"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		errHandler.ServeHTTP(w, r)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("GET %s with failing reader = %d, want 500", path, w.Code)
		}
	}
}

// Pipeline: AddNodeScreen renders and copies Windows PowerShell install command
func TestWindowsAndMultiTargetNodeInstallHandler(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		targetOS, targetArch string
		want                 string
		ok                   bool
	}{
		{"", "", nodePath, true},
		{"linux", "amd64", nodePath, true},
		{"linux", "arm64", nodePath + "-linux-arm64", true},
		{"windows", "amd64", nodePath + "-windows-amd64.exe", true},
		{"darwin", "arm64", "", false},
	} {
		got, ok := nodeBinaryPath("linux", "amd64", tc.targetOS, tc.targetArch)
		if got != tc.want || ok != tc.ok {
			t.Errorf("nodeBinaryPath(%q, %q) = (%q, %v), want (%q, %v)", tc.targetOS, tc.targetArch, got, ok, tc.want, tc.ok)
		}
	}

	db := newStubInstallNodes()
	mgr := nodesmanager.New(nodesmanager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         secretstest.New(),
		TLSPin:       func(context.Context) (string, error) { return "pin", nil },
		Arch:         "amd64",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
	})
	offer, err := mgr.Invite(t.Context(), "winpc", "ПК", "")
	if err != nil {
		t.Fatal(err)
	}
	_, tok, _ := strings.Cut(offer.WindowsInstallCommand, "/node-install/")
	tok, _, _ = strings.Cut(tok, "/")

	h := nodeTargetInstallHandler(mgr, func(goos, goarch string) ([]byte, error) {
		if goos == "windows" && goarch == "amd64" {
			return []byte("MZ-WIN"), nil
		}
		return nil, os.ErrNotExist
	}, nil)

	req := func(method, target string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, target, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if res := req(http.MethodGet, "/node-install/"+tok+"/install.ps1"); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "os=windows&arch=amd64") {
		t.Fatalf("GET install.ps1 = %d %q", res.Code, res.Body.String())
	}
	if res := req(http.MethodPost, "/node-install/"+tok+"/install.ps1"); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST install.ps1 = %d, want 405", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/bad/install.ps1"); res.Code != http.StatusNotFound {
		t.Fatalf("GET bad install.ps1 = %d, want 404", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/"+tok+"/duq-node?os=windows&arch=amd64"); res.Code != http.StatusOK || res.Body.String() != "MZ-WIN" {
		t.Fatalf("GET windows binary = %d %q", res.Code, res.Body.String())
	}
	if res := req(http.MethodGet, "/node-install/"+tok+"/duq-node?os=plan9&arch=amd64"); res.Code != http.StatusNotFound {
		t.Fatalf("GET plan9 binary = %d, want 404", res.Code)
	}

	// Pipeline: Android invite page does not consume token and android-prefixed nodes skip binary auto-upgrade
	for range 2 {
		res := req(http.MethodGet, "/node-install/"+tok+"/android")
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "duq-node.apk") || !strings.Contains(res.Body.String(), "duq://pair?origin=") {
			t.Fatalf("GET android page = %d %q", res.Code, res.Body.String())
		}
	}
	if res := req(http.MethodPost, "/node-install/"+tok+"/android"); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST android page = %d, want 405", res.Code)
	}
	if res := req(http.MethodGet, "/node-install/bad/android"); res.Code != http.StatusNotFound {
		t.Fatalf("GET bad android page = %d, want 404", res.Code)
	}
	inv, err := (nodeActionsAdapter{mgr: mgr}).Invite(t.Context(), "", "Phone", "")
	if err != nil {
		t.Fatal(err)
	}
	if inv.WindowsInstallCommand == "" || inv.AndroidInstallURL == "" || inv.AndroidPairURL == "" {
		t.Fatalf("nodeActionsAdapter.Invite missing fields: %+v", inv)
	}

	// Cover outside target binary helpers.
	if _, _, err := (outside{}).readNodeTargetBinary("", ""); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty outside.readNodeTargetBinary = %v, want ErrNotExist", err)
	}
	if _, err := (outside{}).readNodeBinaryOnly("", ""); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty outside.readNodeBinaryOnly = %v, want ErrNotExist", err)
	}
	oTarget := outside{nodeTargetBinary: func(goos, goarch string) ([]byte, []byte, error) {
		return []byte(goos), []byte(goarch), nil
	}}
	if b, s, err := oTarget.readNodeTargetBinary("windows", "amd64"); err != nil || string(b) != "windows" || string(s) != "amd64" {
		t.Fatalf("oTarget.readNodeTargetBinary = (%q, %q, %v)", b, s, err)
	}
	if b, err := oTarget.readNodeBinaryOnly("linux", "arm64"); err != nil || string(b) != "linux" {
		t.Fatalf("oTarget.readNodeBinaryOnly = (%q, %v)", b, err)
	}
	oLegacy := outside{
		nodeBinary:    func() ([]byte, error) { return []byte("bin"), nil },
		nodeSignature: func() ([]byte, error) { return []byte("sig"), nil },
	}
	if b, s, err := oLegacy.readNodeTargetBinary("", ""); err != nil || string(b) != "bin" || string(s) != "sig" {
		t.Fatalf("oLegacy.readNodeTargetBinary = (%q, %q, %v)", b, s, err)
	}
	if _, _, err := oLegacy.readNodeTargetBinary("plan9", "amd64"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oLegacy.readNodeTargetBinary(plan9) = %v, want ErrNotExist", err)
	}
	if b, err := oLegacy.readNodeBinaryOnly("", ""); err != nil || string(b) != "bin" {
		t.Fatalf("oLegacy.readNodeBinaryOnly = (%q, %v)", b, err)
	}
	if _, err := oLegacy.readNodeBinaryOnly("plan9", "amd64"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oLegacy.readNodeBinaryOnly(plan9) = %v, want ErrNotExist", err)
	}
}

type stubTransferFiles struct{}

func (stubTransferFiles) Transfer(context.Context, nodes.Name, string, nodes.Name, string, bool, string) (nodes.TransferResult, error) {
	return nodes.TransferResult{}, nodes.ErrNotConnected
}

func TestNodeActionsAdapterTransfersAndErrorMapping(t *testing.T) {
	t.Parallel()
	// Nil manager guard paths.
	nilAdapter := nodeActionsAdapter{}
	if list, err := nilAdapter.ListTransfers(t.Context()); err != nil || len(list) != 0 {
		t.Fatalf("nilAdapter.ListTransfers = (%+v, %v)", list, err)
	}
	if _, err := nilAdapter.CancelTransfer(t.Context(), "tr-1"); !errors.Is(err, client.ErrTransferNotFound) {
		t.Fatalf("nilAdapter.CancelTransfer = %v, want ErrTransferNotFound", err)
	}

	db := newStubInstallNodes()
	laptopName, err := nodes.ParseName("laptop")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert(t.Context(), nodes.Record{ID: "id-laptop", Name: laptopName, Title: "Laptop"}); err != nil {
		t.Fatal(err)
	}
	workCtx, cancelWork := context.WithCancel(t.Context())
	mgr := nodesmanager.New(nodesmanager.Dependencies{
		Store:         db,
		Files:         stubTransferFiles{},
		Connected:     func() map[string]bool { return map[string]bool{"laptop": false} },
		NestConnected: func() bool { return true },
		WorkCtx:       workCtx,
		Now:           func() time.Time { return time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC) },
	})
	t.Cleanup(func() {
		cancelWork()
		mgr.Close()
	})

	job, err := mgr.StartTransfer(t.Context(), "laptop", "/tmp/a.bin", "nest", "/srv/a.bin", true)
	if err != nil {
		t.Fatalf("StartTransfer: %v", err)
	}
	adapter := nodeActionsAdapter{mgr: mgr}
	list, err := adapter.ListTransfers(t.Context())
	if err != nil || len(list) != 1 || list[0].ID != job.ID || list[0].State != nodesmanager.TransferWaiting || list[0].WaitingFor != "laptop" || list[0].StartedAt == "" {
		t.Fatalf("adapter.ListTransfers = (%+v, %v)", list, err)
	}
	if _, err := adapter.CancelTransfer(t.Context(), ""); !errors.Is(err, client.ErrInvalidTransferID) {
		t.Fatalf("adapter.CancelTransfer(empty) = %v, want ErrInvalidTransferID", err)
	}
	if _, err := adapter.CancelTransfer(t.Context(), "tr-missing"); !errors.Is(err, client.ErrTransferNotFound) {
		t.Fatalf("adapter.CancelTransfer(missing) = %v, want ErrTransferNotFound", err)
	}
	canceled, err := adapter.CancelTransfer(t.Context(), job.ID)
	if err != nil || canceled.State != nodesmanager.TransferCanceled {
		t.Fatalf("adapter.CancelTransfer(%s) = (%+v, %v)", job.ID, canceled, err)
	}
	if _, err := adapter.CancelTransfer(t.Context(), job.ID); !errors.Is(err, client.ErrTransferDone) {
		t.Fatalf("adapter.CancelTransfer(already canceled) = %v, want ErrTransferDone", err)
	}

	mapped := toClientNodeTransfer(nodesmanager.TransferJob{
		ID:              "tr-rate",
		IsDir:           true,
		FilesDone:       2,
		FilesTotal:      5,
		RateBytesPerSec: 1536.4,
		ETA:             4200 * time.Millisecond,
		StartedAt:       time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC),
		FinishedAt:      time.Date(2026, 12, 30, 5, 1, 0, 0, time.UTC),
	})
	if mapped.RateBytesPerSec != 1536 || mapped.ETASeconds != 5 || mapped.FilesDone != 2 || mapped.FilesTotal != 5 || mapped.FinishedAt == "" {
		t.Fatalf("toClientNodeTransfer = %+v", mapped)
	}
	if nestConnectedChecker(nil) != nil || multiplexNodeConnect(nil, nil) != nil {
		t.Fatal("expected nil checkers when links are nil")
	}
	nLink := nestlink.New(secretstest.New(), slog.New(slog.DiscardHandler))
	ndLink := link.New(secretstest.New(), slog.New(slog.DiscardHandler))
	if nestConnectedChecker(nLink)() {
		t.Fatal("disconnected nestLink expected false")
	}
	unsubBoth := multiplexNodeConnect(nLink, ndLink)(func(string) {})
	unsubBoth()
	unsubNestOnly := multiplexNodeConnect(nLink, nil)(func(string) {})
	unsubNestOnly()
	unsubNodesOnly := multiplexNodeConnect(nil, ndLink)(func(string) {})
	unsubNodesOnly()

	p := program{revision: "rev-test"}
	builtWithLinks := p.newNodesManager(t.Context(), setup{}, database{nodes: db, secrets: secretstest.New()}, nLink, ndLink, nil, nil)
	builtWithLinks.Close()
	builtNilLinks := p.newNodesManager(t.Context(), setup{}, database{nodes: db, secrets: secretstest.New()}, nil, nil, nil, nil)
	builtNilLinks.Close()
}

func TestNodeVoiceAssetsHandlerAuthAndStreaming(t *testing.T) {
	t.Parallel()
	nodesStore := newStubInstallNodes()
	keys := secretstest.New()
	pcName, err := nodes.ParseName("pc")
	if err != nil {
		t.Fatal(err)
	}
	rawKey := strings.Repeat("b2", 32)
	parsedKey, err := nodes.ParseKey(rawKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := nodesStore.Upsert(t.Context(), nodes.Record{ID: "node-uuid-pc", Name: pcName, Title: "PC"}); err != nil {
		t.Fatal(err)
	}
	if err := keys.Put(t.Context(), secrets.Node("pc"), parsedKey.Hash()); err != nil {
		t.Fatal(err)
	}
	db := database{nodes: nodesStore, secrets: keys}

	tmp := t.TempDir()
	wakeDir := filepath.Join(tmp, "wake")
	capiDir := filepath.Join(tmp, "capi")
	if err := os.MkdirAll(wakeDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(capiDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wakeDir, "melspectrogram.onnx"), []byte("mel"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := nodeVoiceAssetsHandler(db, func(w io.Writer) error {
		return writeVoiceAssetsTarGzFrom(w, wakeDir, capiDir)
	})
	call := func(hdr http.Handler, method, auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), method, "/node-voice-assets.tar.gz", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		hdr.ServeHTTP(w, r)
		return w
	}

	if res := call(h, http.MethodPost, "node pc:"+rawKey); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d, want 405", res.Code)
	}
	for _, badAuth := range []string{"", "Bearer xyz", "node pc:wrong", "node unknown:" + rawKey} {
		if res := call(h, http.MethodGet, badAuth); res.Code != http.StatusUnauthorized {
			t.Fatalf("GET auth=%q = %d, want 401", badAuth, res.Code)
		}
	}
	for _, validAuth := range []string{"node pc:" + rawKey, "node node-uuid-pc:" + rawKey} {
		res := call(h, http.MethodGet, validAuth)
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "application/gzip" {
			t.Fatalf("GET auth=%q = %d ct=%q", validAuth, res.Code, res.Header().Get("Content-Type"))
		}
		gz, err := gzip.NewReader(bytes.NewReader(res.Body.Bytes()))
		if err != nil {
			t.Fatalf("gzip reader: %v", err)
		}
		if err := gz.Close(); err != nil {
			t.Fatalf("gzip close: %v", err)
		}
	}

	nilHandler := nodeVoiceAssetsHandler(db, nil)
	if res := call(nilHandler, http.MethodGet, "node pc:"+rawKey); res.Code != http.StatusNotFound {
		t.Fatalf("nil writeVoice = %d, want 404", res.Code)
	}
	errHandler := nodeVoiceAssetsHandler(db, func(io.Writer) error { return errors.New("tar failed") })
	if res := call(errHandler, http.MethodGet, "node pc:"+rawKey); res.Code != http.StatusInternalServerError {
		t.Fatalf("failing writeVoice = %d, want 500", res.Code)
	}
}

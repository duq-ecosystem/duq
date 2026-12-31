package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

type memNodes struct {
	mu      sync.Mutex
	records map[string]nodes.Record
	invites map[string]nodes.Invite
}

func newMemNodes() *memNodes {
	return &memNodes{
		records: make(map[string]nodes.Record),
		invites: make(map[string]nodes.Invite),
	}
}

func (m *memNodes) Upsert(_ context.Context, r nodes.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev, ok := m.records[r.Name.String()]; ok && prev.Title != "" {
		r.Title = prev.Title
	}
	m.records[r.Name.String()] = r
	return nil
}

func (m *memNodes) SetMeta(_ context.Context, name nodes.Name, id, title string, description *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.records[name.String()]
	rec.Name = name
	if rec.ID == "" {
		rec.ID = id
	}
	rec.Title = title
	if description != nil {
		rec.Description = *description
	}
	m.records[name.String()] = rec
	return nil
}

func (m *memNodes) Touch(_ context.Context, _ nodes.Name, _ time.Time) error { return nil }

func (m *memNodes) List(_ context.Context) ([]nodes.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]nodes.Record, 0, len(m.records))
	for _, r := range m.records {
		out = append(out, r)
	}
	return out, nil
}

func (m *memNodes) Delete(_ context.Context, name nodes.Name) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.records, name.String())
	return nil
}

func (m *memNodes) PutInvite(_ context.Context, inv nodes.Invite) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for h, old := range m.invites {
		if old.Name == inv.Name {
			delete(m.invites, h)
		}
	}
	m.invites[inv.TokenHash] = inv
	return nil
}

func (m *memNodes) GetInvite(_ context.Context, hash string, now time.Time) (nodes.Invite, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invites[hash]
	if !ok || !inv.ExpiresAt.After(now) {
		return nodes.Invite{}, false, nil
	}
	return inv, true, nil
}

func (m *memNodes) ClaimInvite(_ context.Context, hash string, now time.Time) (nodes.Invite, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invites[hash]
	if !ok || !inv.ExpiresAt.After(now) {
		return nodes.Invite{}, false, nil
	}
	delete(m.invites, hash)
	return inv, true, nil
}

type fakeControl struct {
	upgraded      []string
	upgradeReqIDs []string
	disconnected  []string
}

func (f *fakeControl) Upgrade(_ context.Context, name nodes.Name, reqID string) error {
	f.upgraded = append(f.upgraded, name.String())
	f.upgradeReqIDs = append(f.upgradeReqIDs, reqID)
	return nil
}

func (f *fakeControl) Disconnect(name nodes.Name) {
	f.disconnected = append(f.disconnected, name.String())
}

// Pipeline: Node invite script does not burn token on GET and claims once on POST
func TestPipelineNodeInviteScriptDoesNotBurnTokenOnGETAndClaimsOnceOnPOST(t *testing.T) {
	t.Parallel()
	db := newMemNodes()
	keys := secretstest.New()
	ctrl := &fakeControl{}
	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)

	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{"server": true} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		Revision:     "rev-new",
		Arch:         "amd64",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
		Now:          func() time.Time { return now },
	})

	offer, err := mgr.Invite(t.Context(), "", "ПК в гостиной", "")
	if err != nil {
		t.Fatalf("Invite() error = %v", err)
	}
	if offer.Name != "pk-v-gostinoy" || offer.Title != "ПК в гостиной" {
		t.Fatalf("Invite() = %+v, unexpected slug/title", offer)
	}
	token := strings.TrimSuffix(strings.TrimPrefix(offer.InstallCommand, "curl -fsSL https://duq.example/node-install/"), " | sh")

	for i := range 2 {
		script, ok, err := mgr.Script(t.Context(), token)
		if err != nil || !ok || !strings.Contains(script, token) || !strings.Contains(script, "analog_gain_control=false digital_gain_control=true") {
			t.Fatalf("GET Script #%d = (%v, %v), want valid script with WebRTC digital gain", i+1, ok, err)
		}
	}

	payload, ok, err := mgr.Claim(t.Context(), token)
	if err != nil || !ok {
		t.Fatalf("first Claim() = (%v, %v), want ok", ok, err)
	}
	lines := strings.Split(strings.TrimSpace(payload), "\n")
	if len(lines) != 7 || lines[0] != "pk-v-gostinoy" || lines[1] != "duq.example:9090" || lines[3] != "pin==" || lines[4] != "ПК в гостиной" || lines[5] != "https://duq.example" || lines[6] != offer.ID {
		t.Fatalf("Claim payload lines = %q", lines)
	}

	if _, ok, err := mgr.Claim(t.Context(), token); err != nil || ok {
		t.Fatalf("second Claim() = (%v, %v), want false", ok, err)
	}
	if _, err := keys.Get(t.Context(), secrets.Node("pk-v-gostinoy")); err != nil {
		t.Fatalf("secret not stored after claim: %v", err)
	}
}

// Pipeline: Removing a paired node revokes its secret and disconnects its tunnel
func TestLifecycleRenameUpgradeRemoveAndTools(t *testing.T) {
	t.Parallel()
	db := newMemNodes()
	keys := secretstest.New()
	ctrl := &fakeControl{}
	laptopName, err := nodes.ParseName("laptop")
	if err != nil {
		t.Fatal(err)
	}
	if err := keys.Put(t.Context(), secrets.Node("laptop"), "hash"); err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert(t.Context(), nodes.Record{Name: laptopName, Title: "Ноутбук", AudioIn: true, Version: "rev-old"}); err != nil {
		t.Fatal(err)
	}

	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{"laptop": true} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		Revision:     "rev-new",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
	})

	list, err := mgr.List(t.Context())
	if err != nil || len(list) != 1 || !list[0].Upgradable {
		t.Fatalf("List() = (%+v, %v), want upgradable laptop", list, err)
	}
	if _, err := mgr.Rename(t.Context(), "laptop", "Гостиная", nil); err != nil {
		t.Fatalf("Rename() error = %v", err)
	}
	// Empty Upsert on reconnect preserves the renamed title.
	if err := db.Upsert(t.Context(), nodes.Record{Name: laptopName, Title: "Ноутбук", Version: "rev-old"}); err != nil {
		t.Fatal(err)
	}
	list, err = mgr.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if list[0].Title != "Гостиная" {
		t.Fatalf("Title after Upsert = %q, want %q", list[0].Title, "Гостиная")
	}

	toolList, err := mgr.Tools()
	if err != nil || len(toolList) != 10 {
		t.Fatalf("Tools() = (%d, %v), want 10 tools", len(toolList), err)
	}
	if _, err := toolList[3].Call(t.Context(), json.RawMessage(`{"name":"laptop"}`)); err != nil {
		t.Fatalf("nodes_upgrade tool error = %v", err)
	}
	if len(ctrl.upgraded) != 1 || ctrl.upgraded[0] != "laptop" {
		t.Fatalf("upgraded = %v, want [laptop]", ctrl.upgraded)
	}

	if _, err := toolList[4].Call(t.Context(), json.RawMessage(`{"name":"laptop"}`)); err != nil {
		t.Fatalf("nodes_remove tool error = %v", err)
	}
	if _, err := keys.Get(t.Context(), secrets.Node("laptop")); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatalf("expected secret deleted after remove, got %v", err)
	}
	if len(ctrl.disconnected) != 1 || ctrl.disconnected[0] != "laptop" {
		t.Fatalf("disconnected = %v, want [laptop]", ctrl.disconnected)
	}
}

func TestManagerToolsAndCards(t *testing.T) {
	t.Parallel()
	db := newMemNodes()
	keys := secretstest.New()
	ctrl := &fakeControl{}
	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		Revision:     "rev-new",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
	})
	toolList, err := mgr.Tools()
	if err != nil || len(toolList) != 10 {
		t.Fatalf("Tools() = (%d, %v)", len(toolList), err)
	}

	// nodes_list
	if res, err := toolList[0].Call(t.Context(), json.RawMessage(`{}`)); err != nil || !strings.Contains(res.Content, "no nodes") {
		t.Fatalf("nodes_list empty = (%+v, %v)", res, err)
	}

	// nodes_invite Card + Call
	if msg, _, wrong, err := toolList[1].Card(t.Context(), json.RawMessage(`{"title":"Кухня"}`)); err != nil || wrong != "" || !strings.Contains(msg, "Кухня") {
		t.Fatalf("invite Card = (%q, %q, %v)", msg, wrong, err)
	}
	if res, err := toolList[1].Call(t.Context(), json.RawMessage(`{"title":"Кухня"}`)); err != nil || !strings.Contains(res.Content, "node=kukhnya") {
		t.Fatalf("invite Call = (%+v, %v)", res, err)
	}

	// nodes_list non-empty
	kukhnya, err := nodes.ParseName("kukhnya")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert(t.Context(), nodes.Record{Name: kukhnya, Title: "Кухня", AudioIn: true, AudioOut: true, WakeWord: true}); err != nil {
		t.Fatal(err)
	}
	if res, err := toolList[0].Call(t.Context(), json.RawMessage(`{}`)); err != nil || !strings.Contains(res.Content, "kukhnya") {
		t.Fatalf("nodes_list non-empty = (%+v, %v)", res, err)
	}

	// nodes_rename Call + invalid
	if res, err := toolList[2].Call(t.Context(), json.RawMessage(`{"name":"kukhnya","title":"Спальня"}`)); err != nil || !strings.Contains(res.Content, "Спальня") {
		t.Fatalf("rename Call = (%+v, %v)", res, err)
	}
	if res, err := toolList[2].Call(t.Context(), json.RawMessage(`{"name":"bad name","title":"X"}`)); err != nil || !res.IsError {
		t.Fatalf("rename invalid = (%+v, %v)", res, err)
	}

	// nodes_upgrade (no approval) / nodes_remove Card validation
	if toolList[3].Consequences {
		t.Fatal("nodes_upgrade must have Consequences=false")
	}
	if res, err := toolList[3].Call(t.Context(), json.RawMessage(`{"name":"bad name"}`)); err != nil || !res.IsError {
		t.Fatalf("upgrade Call invalid = (%+v, %v)", res, err)
	}
	if msg, _, wrong, err := toolList[4].Card(t.Context(), json.RawMessage(`{"name":"kukhnya"}`)); err != nil || wrong != "" || !strings.Contains(msg, "kukhnya") {
		t.Fatalf("remove Card = (%q, %q, %v)", msg, wrong, err)
	}
}

func TestManagerEdgeCasesAndErrors(t *testing.T) {
	t.Parallel()
	db := newMemNodes()
	keys := secretstest.New()
	ctrl := &fakeControl{}
	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)
	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		Revision:     "rev-new",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
		Now:          func() time.Time { return now },
	})

	// Slug collision and fallback to "node".
	o1, err := mgr.Invite(t.Context(), "", "Кухня", "")
	if err != nil || o1.Name != "kukhnya" {
		t.Fatalf("Invite 1 = (%+v, %v)", o1, err)
	}
	kukhnya, err := nodes.ParseName("kukhnya")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert(t.Context(), nodes.Record{Name: kukhnya, Title: "Кухня"}); err != nil {
		t.Fatal(err)
	}
	o2, err := mgr.Invite(t.Context(), "", "Кухня", "")
	if err != nil || o2.Name != "kukhnya-2" {
		t.Fatalf("Invite 2 = (%+v, %v)", o2, err)
	}
	o3, err := mgr.Invite(t.Context(), "", "!!!", "")
	if err != nil || o3.Name != "node" {
		t.Fatalf("Invite 3 = (%+v, %v)", o3, err)
	}
	if _, err := mgr.Invite(t.Context(), "Bad Name", "X", ""); err == nil {
		t.Fatal("expected invalid explicit name error")
	}
	if _, ok, err := mgr.Script(t.Context(), "missing"); err != nil || ok {
		t.Fatalf("Script(missing) = (%v, %v)", ok, err)
	}
	if ok, err := mgr.ValidInvite(t.Context(), "missing"); err != nil || ok {
		t.Fatalf("ValidInvite(missing) = (%v, %v)", ok, err)
	}
	if _, ok, err := mgr.Claim(t.Context(), "missing"); err != nil || ok {
		t.Fatalf("Claim(missing) = (%v, %v)", ok, err)
	}
	if _, err := mgr.Rename(t.Context(), "Bad Name", "X", nil); err == nil {
		t.Fatal("expected invalid rename node name error")
	}
	if _, err := mgr.Upgrade(t.Context(), "Bad Name", "r1"); err == nil {
		t.Fatal("expected invalid node name upgrade error")
	}
	if err := mgr.Remove(t.Context(), "Bad Name"); err == nil {
		t.Fatal("expected invalid remove name error")
	}

	toolList, err := mgr.Tools()
	if err != nil {
		t.Fatal(err)
	}
	if res, err := toolList[1].Call(t.Context(), json.RawMessage(`{invalid`)); err != nil || !res.IsError {
		t.Fatalf("nodes_invite invalid json = (%+v, %v)", res, err)
	}
	if res, err := toolList[1].Call(t.Context(), json.RawMessage(`{"name":"Bad Name"}`)); err != nil || !res.IsError {
		t.Fatalf("nodes_invite bad name = (%+v, %v)", res, err)
	}
	if res, err := toolList[3].Call(t.Context(), json.RawMessage(`{invalid`)); err != nil || !res.IsError {
		t.Fatalf("nodes_upgrade invalid json = (%+v, %v)", res, err)
	}
	if res, err := toolList[4].Call(t.Context(), json.RawMessage(`{invalid`)); err != nil || !res.IsError {
		t.Fatalf("nodes_remove invalid json = (%+v, %v)", res, err)
	}

	// Cover compareStatus across connected and disconnected nodes.
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := nodes.ParseName("beta")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []nodes.Name{alpha, beta} {
		if err := db.Upsert(t.Context(), nodes.Record{Name: n, Title: n.String()}); err != nil {
			t.Fatal(err)
		}
	}
	mgr2 := manager.New(manager.Dependencies{
		Store:     db,
		Invites:   db,
		Keys:      keys,
		Control:   ctrl,
		Connected: func() map[string]bool { return map[string]bool{"alpha": true} },
		Revision:  "rev-new",
	})
	sorted, err := mgr2.List(t.Context())
	if err != nil || len(sorted) < 2 || !sorted[0].Connected || sorted[1].Connected {
		t.Fatalf("sorted List() = (%+v, %v)", sorted, err)
	}

	// Cover decodeArgs wrong-type and tool/control error paths.
	if res, err := toolList[2].Call(t.Context(), json.RawMessage(`{"name":123,"title":"X"}`)); err != nil || !res.IsError {
		t.Fatalf("nodes_rename wrong schema = (%+v, %v)", res, err)
	}
	if _, _, wrong, err := toolList[1].Card(t.Context(), json.RawMessage(`{"name":123}`)); err != nil || wrong == "" {
		t.Fatalf("nodes_invite Card wrong schema = (%q, %v)", wrong, err)
	}
	if res, err := toolList[3].Call(t.Context(), json.RawMessage(`{"name":123}`)); err != nil || !res.IsError {
		t.Fatalf("nodes_upgrade Call wrong schema = (%+v, %v)", res, err)
	}
	mgrErr := manager.New(manager.Dependencies{
		Store:     db,
		Invites:   db,
		Keys:      failKeys{Store: keys, err: errors.New("keys boom")},
		Control:   failControl{err: errors.New("upgrade boom")},
		Connected: func() map[string]bool { return map[string]bool{"alpha": true} },
		TLSPin:    func(context.Context) (string, error) { return "", errors.New("pin boom") },
		Now:       func() time.Time { return now },
	})
	if _, err := mgrErr.Upgrade(t.Context(), "alpha", "r1"); err == nil {
		t.Fatal("expected control upgrade error")
	}
	if err := mgrErr.Remove(t.Context(), "alpha"); err == nil {
		t.Fatal("expected keys delete error")
	}
	tok := strings.TrimPrefix(o1.InstallCommand, "curl -fsSL https://duq.example/node-install/")
	tok, _, _ = strings.Cut(tok, " ")
	if _, _, err := mgrErr.Claim(t.Context(), tok); err == nil {
		t.Fatal("expected claim error on failing key store / tls pin")
	}
}

type failControl struct{ err error }

func (f failControl) Upgrade(context.Context, nodes.Name, string) error { return f.err }
func (failControl) Disconnect(nodes.Name)                               {}

type failKeys struct {
	secrets.Store
	err error
}

func (f failKeys) Put(context.Context, secrets.Name, string) error { return f.err }
func (f failKeys) Delete(context.Context, secrets.Name) error      { return f.err }

// Pipeline: Node invite generates immutable UUID, persists description, and resolves by ID or name
func TestPipelineNodeInviteGeneratesImmutableUUIDPersistsDescriptionAndResolvesByIDOrName(t *testing.T) {
	t.Parallel()
	db := newMemNodes()
	keys := secretstest.New()
	ctrl := &fakeControl{}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		Revision:     "rev-new",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
		Now:          func() time.Time { return now },
	})

	offer, err := mgr.Invite(t.Context(), "", "Кабинет", "Рабочий ноутбук Дениса на Ubuntu X11")
	if err != nil {
		t.Fatalf("Invite() error = %v", err)
	}
	if _, err := nodes.ParseID(offer.ID); err != nil {
		t.Fatalf("Invite().ID = %q, err = %v; want valid UUID", offer.ID, err)
	}
	if offer.Description != "Рабочий ноутбук Дениса на Ubuntu X11" {
		t.Fatalf("Invite().Description = %q", offer.Description)
	}
	_, tok, _ := strings.Cut(offer.InstallCommand, "/node-install/")
	tok, _, _ = strings.Cut(tok, " ")

	script, ok, err := mgr.Script(t.Context(), tok)
	if err != nil || !ok || !strings.Contains(script, "DUQ_CLIENT_ORIGIN") || !strings.Contains(script, "DUQ_NODE_ID") {
		t.Fatalf("Script() missing DUQ_CLIENT_ORIGIN or DUQ_NODE_ID")
	}

	payload, ok, err := mgr.Claim(t.Context(), tok)
	if err != nil || !ok {
		t.Fatalf("Claim() = (%v, %v)", ok, err)
	}
	lines := strings.Split(strings.TrimSpace(payload), "\n")
	if len(lines) < 7 || lines[5] != "https://duq.example" || lines[6] != offer.ID {
		t.Fatalf("Claim() lines = %q, want clientOrigin and node ID on lines 6-7", lines)
	}

	// Reinstall invite preserves the existing node UUID.
	reinstall, err := mgr.Invite(t.Context(), offer.ID, "Кабинет 2", "")
	if err != nil {
		t.Fatalf("Invite(by UUID) error = %v", err)
	}
	if reinstall.ID != offer.ID || reinstall.Name != offer.Name {
		t.Fatalf("reinstall preserved ID/Name = (%q, %q), want (%q, %q)", reinstall.ID, reinstall.Name, offer.ID, offer.Name)
	}

	// Rename by UUID updates title & description.
	newDesc := "Перенесли в гостиную"
	st, err := mgr.Rename(t.Context(), offer.ID, "Гостиная", &newDesc)
	if err != nil || st.ID != offer.ID || st.Title != "Гостиная" || st.Description != newDesc {
		t.Fatalf("Rename(by UUID) = (%+v, %v)", st, err)
	}

	// Upgrade by UUID resolves to node name.
	if ver, err := mgr.Upgrade(t.Context(), offer.ID, "req-uuid"); err != nil || ver != "rev-new" {
		t.Fatalf("Upgrade(by UUID) = (%q, %v)", ver, err)
	}
	if resolved, err := mgr.ResolveName(t.Context(), "  "+offer.ID+"  "); err != nil || resolved.String() != offer.Name {
		t.Fatalf("ResolveName(by UUID) = (%q, %v), want %q", resolved, err, offer.Name)
	}
	if resolved, err := mgr.ResolveName(t.Context(), offer.Name); err != nil || resolved.String() != offer.Name {
		t.Fatalf("ResolveName(by slug) = (%q, %v), want %q", resolved, err, offer.Name)
	}
	if _, err := mgr.ResolveName(t.Context(), "Invalid.Name!"); err == nil {
		t.Fatal("ResolveName(invalid) = nil, want error")
	}
	if len(ctrl.upgraded) != 1 || ctrl.upgraded[0] != offer.Name {
		t.Fatalf("upgraded = %v, want [%s]", ctrl.upgraded, offer.Name)
	}

	// nodes_list includes id, title, and description.
	toolList, err := mgr.Tools()
	if err != nil {
		t.Fatal(err)
	}
	res, err := toolList[0].Call(t.Context(), json.RawMessage(`{}`))
	if err != nil || !strings.Contains(res.Content, offer.ID) || !strings.Contains(res.Content, newDesc) {
		t.Fatalf("nodes_list = %q, want ID and description", res.Content)
	}

	// nodes_invite accepts description and outputs id=, Windows PowerShell command, and Android link.
	invRes, err := toolList[1].Call(t.Context(), json.RawMessage(`{"title":"Тест","description":"Описание для Дака"}`))
	if err != nil || invRes.IsError || !strings.Contains(invRes.Content, "id=") || !strings.Contains(invRes.Content, "windows (PowerShell): irm ") || !strings.Contains(invRes.Content, "android: https://") {
		t.Fatalf("nodes_invite = (%+v, %v)", invRes, err)
	}

	// Pipeline: Windows PowerShell node installer provisions SHA-256 verified ONNX Runtime, Opus DLL, and wake models
	// WindowsScript renders PowerShell installer without consuming the invite.
	winOffer, err := mgr.Invite(t.Context(), "win-pc", "Windows ПК", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(winOffer.WindowsInstallCommand, "irm https://") || !strings.HasSuffix(winOffer.WindowsInstallCommand, "/install.ps1 | iex") {
		t.Fatalf("WindowsInstallCommand = %q", winOffer.WindowsInstallCommand)
	}
	_, winTok, _ := strings.Cut(winOffer.WindowsInstallCommand, "/node-install/")
	winTok, _, _ = strings.Cut(winTok, "/")
	psScript, ok, err := mgr.WindowsScript(t.Context(), winTok)
	if err != nil || !ok {
		t.Fatalf("WindowsScript() = (%v, %v)", ok, err)
	}
	for _, want := range []string{
		"os=windows&arch=amd64",
		"/claim",
		"Start-Process -FilePath $bin",
		`'install', '--env-file', $envFile`,
		`duq-node.exe.old`,
		`cmd.exe /c "schtasks.exe /End`,
		`Stop-Process -Name 'duq-node'`,
		`$proc.ExitCode -ne 0`,
		`Duq\voice`,
		`/voice-assets.tar.gz`,
		`tar.exe -xzf $voiceTar -C $dataDir wake`,
		`https://www.nuget.org/api/v2/package/Microsoft.ML.OnnxRuntime/1.20.1`,
		`runtimes/win-x64/native/onnxruntime.dll`,
		`4cb41e89b8bf30578e1dd95e9c40292d61974a4bfcd666409302c4f0c5aa8ce0`,
		`https://www.nuget.org/api/v2/package/DSharpPlus.Natives.Opus/1.6.1.34`,
		`runtimes/win-x64/native/opus.dll`,
		`dbb2197d6bff666bf2c1ae24da8a028eefb74ce7b28e2a0abce27a4827ac82f4`,
		`DUQ_NODE_WAKE_DIR=$wakeDir`,
		`DUQ_NODE_WAKE_THRESHOLD=0.5`,
		`DUQ_NODE_ONNX_LIB=$onnxDll`,
	} {
		if !strings.Contains(psScript, want) {
			t.Fatalf("WindowsScript missing %q", want)
		}
	}
	if _, ok, err := mgr.WindowsScript(t.Context(), "missing-tok"); err != nil || ok {
		t.Fatalf("WindowsScript(missing) = (%v, %v), want (false, nil)", ok, err)
	}

	// AndroidPage renders onboarding HTML without consuming the invite, and android-* nodes are not marked Upgradable.
	if !strings.HasPrefix(winOffer.AndroidInstallURL, "https://") || !strings.HasSuffix(winOffer.AndroidInstallURL, "/android") {
		t.Fatalf("AndroidInstallURL = %q", winOffer.AndroidInstallURL)
	}
	if !strings.HasPrefix(winOffer.AndroidPairURL, "duq://pair?") {
		t.Fatalf("AndroidPairURL = %q", winOffer.AndroidPairURL)
	}
	androidHTML, ok, err := mgr.AndroidPage(t.Context(), winTok)
	if err != nil || !ok {
		t.Fatalf("AndroidPage() = (%v, %v)", ok, err)
	}
	for _, want := range []string{nodes.AndroidApkURL, "duq://pair?origin="} {
		if !strings.Contains(androidHTML, want) {
			t.Fatalf("AndroidPage missing %q", want)
		}
	}
	if _, ok, err := mgr.AndroidPage(t.Context(), "missing-tok"); err != nil || ok {
		t.Fatalf("AndroidPage(missing) = (%v, %v), want (false, nil)", ok, err)
	}
	phoneName, err := nodes.ParseName("phone")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert(t.Context(), nodes.Record{Name: phoneName, Version: "android-rev1"}); err != nil {
		t.Fatal(err)
	}
	mgrLive := manager.New(manager.Dependencies{Store: db, Invites: db, Keys: keys, Revision: "rev2", Connected: func() map[string]bool { return map[string]bool{"phone": true} }})
	listed, err := mgrLive.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range listed {
		if item.Name == "phone" && item.Upgradable {
			t.Fatalf("android node should not be marked Upgradable: %+v", item)
		}
	}

	// nodes_rename accepts UUID and description.
	renRes, err := toolList[2].Call(t.Context(), json.RawMessage(`{"name":"`+offer.ID+`","title":"Новое","description":"Обновлено"}`))
	if err != nil || renRes.IsError || !strings.Contains(renRes.Content, "Новое") {
		t.Fatalf("nodes_rename = (%+v, %v)", renRes, err)
	}

	// Remove by UUID deletes the node.
	if err := mgr.Remove(t.Context(), offer.ID); err != nil {
		t.Fatalf("Remove(by UUID) error = %v", err)
	}
}

func TestManagerResolveName(t *testing.T) {
	t.Parallel()
	db := newMemNodes()
	keys := secretstest.New()
	mgr := manager.New(manager.Dependencies{
		Store:   db,
		Invites: db,
		Keys:    keys,
	})
	phoneName, err := nodes.ParseName("phone")
	if err != nil {
		t.Fatal(err)
	}
	const phoneID = "11111111-2222-3333-4444-555555555555"
	if err := db.Upsert(t.Context(), nodes.Record{ID: phoneID, Name: phoneName}); err != nil {
		t.Fatal(err)
	}

	got, err := mgr.ResolveName(t.Context(), " "+phoneID+" ")
	if err != nil || got.String() != "phone" {
		t.Fatalf("ResolveName(UUID) = (%q, %v), want (\"phone\", nil)", got, err)
	}
	got, err = mgr.ResolveName(t.Context(), "phone")
	if err != nil || got.String() != "phone" {
		t.Fatalf("ResolveName(slug) = (%q, %v), want (\"phone\", nil)", got, err)
	}
	if _, err := mgr.ResolveName(t.Context(), "Invalid Node!"); err == nil {
		t.Fatal("ResolveName(invalid) = nil error, want error")
	}
}

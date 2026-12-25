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

func (m *memNodes) SetTitle(_ context.Context, name nodes.Name, title string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.records[name.String()]
	rec.Name = name
	rec.Title = title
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
	upgraded     []string
	disconnected []string
}

func (f *fakeControl) Upgrade(_ context.Context, name nodes.Name, _ string) error {
	f.upgraded = append(f.upgraded, name.String())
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
	serverName, err := nodes.ParseName("server")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)

	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{"server": true} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		LocalNode:    serverName,
		Revision:     "rev-new",
		Arch:         "amd64",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
		Now:          func() time.Time { return now },
	})

	offer, err := mgr.Invite(t.Context(), "", "ПК в гостиной")
	if err != nil {
		t.Fatalf("Invite() error = %v", err)
	}
	if offer.Name != "pk-v-gostinoy" || offer.Title != "ПК в гостиной" {
		t.Fatalf("Invite() = %+v, unexpected slug/title", offer)
	}
	token := strings.TrimSuffix(strings.TrimPrefix(offer.InstallCommand, "curl -fsSL https://duq.example/node-install/"), " | sh")

	for i := range 2 {
		script, ok, err := mgr.Script(t.Context(), token)
		if err != nil || !ok || !strings.Contains(script, token) {
			t.Fatalf("GET Script #%d = (%v, %v), want valid script", i+1, ok, err)
		}
	}

	payload, ok, err := mgr.Claim(t.Context(), token)
	if err != nil || !ok {
		t.Fatalf("first Claim() = (%v, %v), want ok", ok, err)
	}
	lines := strings.Split(strings.TrimSpace(payload), "\n")
	if len(lines) != 5 || lines[0] != "pk-v-gostinoy" || lines[1] != "duq.example:9090" || lines[3] != "pin==" || lines[4] != "ПК в гостиной" {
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
	serverName, err := nodes.ParseName("server")
	if err != nil {
		t.Fatal(err)
	}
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
		LocalNode:    serverName,
		Revision:     "rev-new",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
	})

	list, err := mgr.List(t.Context())
	if err != nil || len(list) != 1 || !list[0].Upgradable || list[0].Local {
		t.Fatalf("List() = (%+v, %v), want upgradable non-local laptop", list, err)
	}
	if _, err := mgr.Rename(t.Context(), "laptop", "Гостиная"); err != nil {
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
	if err != nil || len(toolList) != 5 {
		t.Fatalf("Tools() = (%d, %v), want 5 tools", len(toolList), err)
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
	if err := mgr.Remove(t.Context(), "server"); err == nil {
		t.Fatal("expected error removing local server node")
	}
}

func TestManagerToolsAndCards(t *testing.T) {
	t.Parallel()
	db := newMemNodes()
	keys := secretstest.New()
	ctrl := &fakeControl{}
	serverName, err := nodes.ParseName("server")
	if err != nil {
		t.Fatal(err)
	}
	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		LocalNode:    serverName,
		Revision:     "rev-new",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
	})
	toolList, err := mgr.Tools()
	if err != nil || len(toolList) != 5 {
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

	// nodes_upgrade / nodes_remove Card validation
	if _, _, wrong, err := toolList[3].Card(t.Context(), json.RawMessage(`{"name":"bad name"}`)); err != nil || wrong == "" {
		t.Fatalf("upgrade Card invalid = (%q, %v)", wrong, err)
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
	serverName, err := nodes.ParseName("server")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)
	mgr := manager.New(manager.Dependencies{
		Store:        db,
		Invites:      db,
		Keys:         keys,
		Control:      ctrl,
		Connected:    func() map[string]bool { return map[string]bool{} },
		TLSPin:       func(context.Context) (string, error) { return "pin==", nil },
		LocalNode:    serverName,
		Revision:     "rev-new",
		ClientOrigin: "https://duq.example",
		CoreAddr:     "duq.example:9090",
		Now:          func() time.Time { return now },
	})

	// Slug collision and fallback to "node".
	o1, err := mgr.Invite(t.Context(), "", "Кухня")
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
	o2, err := mgr.Invite(t.Context(), "", "Кухня")
	if err != nil || o2.Name != "kukhnya-2" {
		t.Fatalf("Invite 2 = (%+v, %v)", o2, err)
	}
	o3, err := mgr.Invite(t.Context(), "", "!!!")
	if err != nil || o3.Name != "node" {
		t.Fatalf("Invite 3 = (%+v, %v)", o3, err)
	}
	if _, err := mgr.Invite(t.Context(), "Bad Name", "X"); err == nil {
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
	if _, err := mgr.Rename(t.Context(), "Bad Name", "X"); err == nil {
		t.Fatal("expected invalid rename node name error")
	}
	if _, err := mgr.Upgrade(t.Context(), "server", "r1"); err == nil {
		t.Fatal("expected local node upgrade error")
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
	if res, err := toolList[3].Call(t.Context(), json.RawMessage(`{"name":"server"}`)); err != nil || !res.IsError {
		t.Fatalf("nodes_upgrade offline = (%+v, %v)", res, err)
	}
	if res, err := toolList[4].Call(t.Context(), json.RawMessage(`{invalid`)); err != nil || !res.IsError {
		t.Fatalf("nodes_remove invalid json = (%+v, %v)", res, err)
	}
	if res, err := toolList[4].Call(t.Context(), json.RawMessage(`{"name":"server"}`)); err != nil || !res.IsError {
		t.Fatalf("nodes_remove local = (%+v, %v)", res, err)
	}

	// Cover compareStatus across local, connected, and disconnected nodes.
	alpha, err := nodes.ParseName("alpha")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := nodes.ParseName("beta")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []nodes.Name{serverName, alpha, beta} {
		if err := db.Upsert(t.Context(), nodes.Record{Name: n, Title: n.String()}); err != nil {
			t.Fatal(err)
		}
	}
	mgr2 := manager.New(manager.Dependencies{
		Store:     db,
		Invites:   db,
		Keys:      keys,
		Control:   ctrl,
		Connected: func() map[string]bool { return map[string]bool{"alpha": true, "server": true} },
		LocalNode: serverName,
		Revision:  "rev-new",
	})
	sorted, err := mgr2.List(t.Context())
	if err != nil || len(sorted) < 4 || !sorted[0].Connected || !sorted[1].Connected || sorted[2].Connected {
		t.Fatalf("sorted List() = (%+v, %v)", sorted, err)
	}

	// Cover decodeArgs wrong-type and tool/control error paths.
	if res, err := toolList[2].Call(t.Context(), json.RawMessage(`{"name":123,"title":"X"}`)); err != nil || !res.IsError {
		t.Fatalf("nodes_rename wrong schema = (%+v, %v)", res, err)
	}
	if _, _, wrong, err := toolList[1].Card(t.Context(), json.RawMessage(`{"name":123}`)); err != nil || wrong == "" {
		t.Fatalf("nodes_invite Card wrong schema = (%q, %v)", wrong, err)
	}
	if _, _, wrong, err := toolList[3].Card(t.Context(), json.RawMessage(`{"name":123}`)); err != nil || wrong == "" {
		t.Fatalf("nodes_upgrade Card wrong schema = (%q, %v)", wrong, err)
	}
	mgrErr := manager.New(manager.Dependencies{
		Store:     db,
		Invites:   db,
		Keys:      failKeys{Store: keys, err: errors.New("keys boom")},
		Control:   failControl{err: errors.New("upgrade boom")},
		Connected: func() map[string]bool { return map[string]bool{"alpha": true} },
		TLSPin:    func(context.Context) (string, error) { return "", errors.New("pin boom") },
		LocalNode: serverName,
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

package main

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/adapter"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes"
	nodesmanager "github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
)

// Pipeline: ClientService accepts valid paired-node key and rejects wrong or revoked keys
func TestPipelineClientServiceAcceptsValidPairedNodeKeyAndRejectsWrongOrRevokedKeys(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	sec := secretstest.New()
	rawKey := strings.Repeat("ab", 32)
	key, err := nodes.ParseKey(rawKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.Put(ctx, secrets.Node("laptop"), key.Hash()); err != nil {
		t.Fatal(err)
	}
	uuid := "11111111-1111-4111-8111-111111111111"
	laptopName := mustNodeName(t, "laptop")
	nodeStore := stubNodesStore{records: []nodes.Record{{
		ID:          uuid,
		Name:        laptopName,
		Title:       "Ноутбук",
		Description: "В кабинете",
	}}}

	cfg := setup{
		channel:  "telegram",
		channels: map[string]adapter.Adapter{"telegram": {}},
	}
	cfg.ClientLaunchAge.Positive = 300
	db := database{secrets: sec, nodes: nodeStore}
	check, err := launchValidator(ctx, cfg, db)
	if err != nil {
		t.Fatalf("launchValidator: %v", err)
	}

	if err := check(ctx, "node laptop:"+rawKey); err != nil {
		t.Fatalf("check(node by name) = %v, want nil", err)
	}
	if err := check(ctx, "node "+uuid+":"+rawKey); err != nil {
		t.Fatalf("check(node by uuid) = %v, want nil", err)
	}
	if err := check(ctx, "node laptop:"+strings.Repeat("cd", 32)); err == nil {
		t.Fatal("check(wrong key) = nil, want error")
	}
	if err := check(ctx, "node bad"); err == nil {
		t.Fatal("check(malformed) = nil, want error")
	}
	if err := check(ctx, "node 22222222-2222-4222-8222-222222222222:"+rawKey); err == nil {
		t.Fatal("check(unknown uuid) = nil, want error")
	}
	if err := sec.Delete(ctx, secrets.Node("laptop")); err != nil {
		t.Fatal(err)
	}
	if err := check(ctx, "node laptop:"+rawKey); err == nil {
		t.Fatal("check(revoked key) = nil, want error")
	}

	mgr := nodesmanager.New(nodesmanager.Dependencies{Store: nodeStore, Now: time.Now})
	label := nodeLabeler(ctx, mgr)
	if label == nil || label("laptop") != "Ноутбук — В кабинете" {
		t.Fatalf("nodeLabeler(laptop) = %q, want %q", func() string {
			if label == nil {
				return "<nil>"
			}
			return label("laptop")
		}(), "Ноутбук — В кабинете")
	}
}

func TestCoreBuildWiresNodeLabelIntoAgent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	open := listening(t)
	db, err := open.database(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	db.nodes = stubNodesStore{records: []nodes.Record{{
		ID:          "11111111-1111-4111-8111-111111111111",
		Name:        mustNodeName(t, "laptop"),
		Title:       "Ноутбук",
		Description: "В кабинете",
	}}}
	p := coreProgram(t, open, "", "rev", coreEnvironment(t))
	cfg, err := p.coreSetup(slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("coreSetup: %v", err)
	}
	t.Cleanup(func() {
		if cErr := cfg.packages.Close(); cErr != nil {
			t.Error(cErr)
		}
	})
	engines, err := openEngines(cfg.engines, db.secrets)
	if err != nil {
		t.Fatalf("openEngines: %v", err)
	}

	if err := db.journal.Append(ctx,
		journal.Event{Type: "input.received", Origin: "voice:lbl", Data: json.RawMessage(`{"kind":"talk","channel":"node","node":"laptop","modality":"voice","message":{"role":"user","parts":[{"text":"привет"}]}}`)},
		journal.Event{Turn: 1, Type: "turn.started", Data: json.RawMessage(`{}`)},
		journal.Event{Turn: 1, Type: "model.replied", Data: json.RawMessage(`{"message":{"role":"assistant","parts":[{"text":"ответ"}]}}`)},
		journal.Event{Turn: 1, Type: "turn.finished", Data: json.RawMessage(`{}`)},
		journal.Event{Turn: 1, Type: "answer.delivered", Data: json.RawMessage(`{}`)},
	); err != nil {
		t.Fatalf("journal.Append: %v", err)
	}

	nodesMgr := nodesmanager.New(nodesmanager.Dependencies{Store: db.nodes, Now: time.Now})
	s := &server{log: slog.New(slog.DiscardHandler)}
	if err := s.build(ctx, cfg, db, open, "rev", []channel.Channel{channeltest.New(channelName)}, nil, nodesMgr, engines[models.Default], engines[models.Cheap], ""); err != nil {
		t.Fatalf("s.build: %v", err)
	}
	if err := s.agent.Start(ctx); err != nil {
		t.Fatalf("agent.Start: %v", err)
	}
	snap := s.agent.Snapshot()
	var buf strings.Builder
	for _, m := range snap.Messages {
		buf.WriteString(m.Text())
	}
	if !strings.Contains(buf.String(), "[channel: node/laptop (Ноутбук — В кабинете), modality: voice]") {
		t.Fatalf("snapshot missing node label metadata:\n%s", buf.String())
	}
}

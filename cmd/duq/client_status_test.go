package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type stubNodesStore struct {
	records []nodes.Record
	err     error
	titles  map[string]string
}

func (s stubNodesStore) Upsert(context.Context, nodes.Record) error { return nil }
func (s stubNodesStore) SetMeta(_ context.Context, name nodes.Name, _ string, title string, _ *string) error {
	if s.titles != nil {
		s.titles[name.String()] = title
	}
	return nil
}
func (s stubNodesStore) Touch(context.Context, nodes.Name, time.Time) error { return nil }
func (s stubNodesStore) List(context.Context) ([]nodes.Record, error)       { return s.records, s.err }
func (s stubNodesStore) Delete(context.Context, nodes.Name) error           { return nil }

type stubRecords struct {
	turns []journal.Turn
	err   error
}

func (r stubRecords) Turns(_ context.Context, _ journal.Query) ([]journal.Turn, error) {
	return r.turns, r.err
}

func TestClientStatusAndActivity(t *testing.T) {
	t.Parallel()
	table, err := models.Load()
	if err != nil {
		t.Fatalf("models.Load: %v", err)
	}
	engines := enginecommand.NewEngines("native", []string{"native", "claude"}, nil)
	cs := clientStatus{
		version:      "0.3.7.0",
		engines:      engines,
		table:        table,
		channels:     []string{"telegram", "voice"},
		voiceEnabled: true,
		nodesStore: stubNodesStore{records: []nodes.Record{{
			ID:          "11111111-1111-4111-8111-111111111111",
			Name:        mustNodeName(t, "laptop"),
			Title:       "Ноутбук",
			Description: "В кабинете",
		}}},
		records: stubRecords{turns: []journal.Turn{{
			Events: []journal.Recorded{
				{
					Event: journal.Event{
						Seq:  42,
						Type: "input.received",
						Data: json.RawMessage(`{"kind":"message","message":{"role":"user","parts":[{"type":"text","content":"hi duq"}]}}`),
					},
					At: time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC),
				},
				{
					Event: journal.Event{
						Seq:  43,
						Turn: 42,
						Type: "turn.finished",
						Data: json.RawMessage(`{"error":"boom"}`),
					},
					At: time.Date(2026, 12, 24, 15, 0, 1, 0, time.UTC),
				},
			},
		}}},
	}

	st, err := cs.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Version != "0.3.7.0" || st.Engine != "native" || !st.VoiceEnabled || len(st.Models) != 3 || len(st.Channels) != 2 {
		t.Fatalf("Status = %+v", st)
	}
	if len(st.Nodes) != 1 || st.Nodes[0].ID != "11111111-1111-4111-8111-111111111111" || st.Nodes[0].Description != "В кабинете" {
		t.Fatalf("Status.Nodes = %+v, want ID and Description", st.Nodes)
	}

	items, err := cs.Activity(t.Context(), 10)
	if err != nil {
		t.Fatalf("Activity: %v", err)
	}
	if len(items) != 1 || items[0].Turn != 42 || items[0].Error != "boom" || items[0].Input != "hi duq" {
		t.Fatalf("Activity = %+v", items)
	}

	nilRecords := clientStatus{engines: engines}
	empty, err := nilRecords.Activity(t.Context(), 10)
	if err != nil || len(empty) != 0 {
		t.Fatalf("nil records Activity = (%+v, %v)", empty, err)
	}
}

func mustNodeName(t *testing.T, s string) nodes.Name {
	t.Helper()
	n, err := nodes.ParseName(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Pipeline: GetStatus reports live voice health and paired nodes
// Pipeline: GetStatus expands voice nodes as node/<name> channels
// Pipeline: GetStatus expands voice nodes by user title or name
func TestPipelineGetStatusReportsLiveVoiceHealthAndPairedNodes(t *testing.T) {
	t.Parallel()
	table, err := models.Load()
	if err != nil {
		t.Fatalf("models.Load: %v", err)
	}
	engines := enginecommand.NewEngines("native", []string{"native"}, nil)
	healthy := true
	mustName := func(raw string) nodes.Name {
		n, parseErr := nodes.ParseName(raw)
		if parseErr != nil {
			t.Fatalf("ParseName(%q): %v", raw, parseErr)
		}
		return n
	}
	cs := clientStatus{
		version:      "0.5.0.2",
		engines:      engines,
		table:        table,
		channels:     []string{"telegram", "node"},
		voiceEnabled: true,
		voiceHealth:  func(context.Context) bool { return healthy },
		nestStatus:   func() (bool, string) { return true, "0.5.0.2" },
		nodesStore: stubNodesStore{records: []nodes.Record{
			{Name: mustName("server"), Version: "0.5.0.2"},
			{Name: mustName("kitchen"), AudioIn: true, AudioOut: true, Version: "0.5.0.1"},
			{Name: mustName("laptop"), Title: "Ноутбук", AudioIn: true, AudioOut: true, Version: "0.5.0.2"},
		}},
		connected: func() map[string]bool {
			return map[string]bool{"laptop": true, "server": true, "ephemeral": true}
		},
	}

	st, err := cs.Status(t.Context())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.VoiceHealthy || !st.Nest.Connected || st.Nest.Version != "0.5.0.2" {
		t.Fatalf("VoiceHealthy/Nest = (%t, %+v), want healthy & connected", st.VoiceHealthy, st.Nest)
	}
	wantChannels := []string{"telegram", "Ноутбук", "kitchen"}
	if len(st.Channels) != len(wantChannels) {
		t.Fatalf("Channels = %v, want %v", st.Channels, wantChannels)
	}
	for i, want := range wantChannels {
		if st.Channels[i] != want {
			t.Fatalf("Channels[%d] = %q, want %q", i, st.Channels[i], want)
		}
	}
	wantNodes := []client.NodeStatus{
		{Name: "laptop", Title: "Ноутбук", Connected: true, Voice: true, Version: "0.5.0.2"},
		{Name: "ephemeral", Connected: true, Voice: false},
		{Name: "server", Connected: true, Voice: false, Version: "0.5.0.2"},
		{Name: "kitchen", Connected: false, Voice: true, Version: "0.5.0.1"},
	}
	if len(st.Nodes) != len(wantNodes) {
		t.Fatalf("Nodes = %+v, want %+v", st.Nodes, wantNodes)
	}
	for i, want := range wantNodes {
		if st.Nodes[i] != want {
			t.Fatalf("Nodes[%d] = %+v, want %+v", i, st.Nodes[i], want)
		}
	}

	healthy = false
	stDown, err := cs.Status(t.Context())
	if err != nil {
		t.Fatalf("Status(down): %v", err)
	}
	if stDown.VoiceHealthy {
		t.Fatal("VoiceHealthy = true when probe returns false, want false")
	}
}

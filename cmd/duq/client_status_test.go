package main

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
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

func (r stubRecords) Turns(_ context.Context, q journal.Query) ([]journal.Turn, error) {
	if r.err != nil {
		return nil, r.err
	}
	var out []journal.Turn
	for _, t := range r.turns {
		if q.Before > 0 && len(t.Events) > 0 && t.Events[0].Seq >= q.Before {
			continue
		}
		out = append(out, t)
		if q.Limit > 0 && len(out) == q.Limit {
			break
		}
	}
	return out, nil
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
		revision:     "2f0b9694",
		engines:      engines,
		table:        table,
		channels:     []string{"telegram", "voice"},
		voiceEnabled: true,
		connected:    func() map[string]bool { return map[string]bool{"laptop": true, "phone": true} },
		nodesStore: stubNodesStore{records: []nodes.Record{
			{
				ID:          "11111111-1111-4111-8111-111111111111",
				Name:        mustLaptopName(t),
				Title:       "Ноутбук",
				Description: "В кабинете",
				Version:     "old-rev",
			},
			{
				ID:      "22222222-2222-4222-8222-222222222222",
				Name:    mustNodeName(t, "phone"),
				Title:   "Xiaomi 17",
				Version: "android-375421ba",
			},
		}},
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
	if len(st.Nodes) != 2 || st.Nodes[0].ID != "11111111-1111-4111-8111-111111111111" || st.Nodes[0].Description != "В кабинете" || !st.Nodes[0].Upgradable || st.Nodes[1].Upgradable {
		t.Fatalf("Status.Nodes = %+v, want laptop upgradable=true and android phone upgradable=false", st.Nodes)
	}

	items, err := cs.Activity(t.Context(), 10, false)
	if err != nil {
		t.Fatalf("Activity: %v", err)
	}
	if len(items) != 1 || items[0].Turn != 42 || items[0].Error != "boom" || items[0].Input != "hi duq" {
		t.Fatalf("Activity = %+v", items)
	}

	nilRecords := clientStatus{engines: engines}
	empty, err := nilRecords.Activity(t.Context(), 10, false)
	if err != nil || len(empty) != 0 {
		t.Fatalf("nil records Activity = (%+v, %v)", empty, err)
	}
}

func mustLaptopName(t *testing.T) nodes.Name {
	t.Helper()
	n, err := nodes.ParseName("laptop")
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

// Pipeline: ListActivity filters conversation turns and resolves channel titles
func TestPipelineListActivityFiltersConversationTurnsAndResolvesChannelTitles(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 25, 22, 0, 0, 0, time.UTC)
	makeTurn := func(seq int64, inputJSON string, events ...journal.Recorded) journal.Turn {
		evs := make([]journal.Recorded, 0, 1+len(events))
		evs = append(evs, journal.Recorded{
			At: now,
			Event: journal.Event{
				Seq:  seq,
				Type: "input.received",
				Data: json.RawMessage(inputJSON),
			},
		})
		evs = append(evs, events...)
		return journal.Turn{Events: evs}
	}

	turns := make([]journal.Turn, 0, 49)
	turns = append(turns, makeTurn(100, `{"kind":"message","channel":"telegram","message":{"role":"user","parts":[{"type":"text","content":"Привет"}]}}`,
		journal.Recorded{At: now, Event: journal.Event{Seq: 101, Turn: 100, Type: "model.replied", Data: json.RawMessage(`{"message":{"role":"assistant","parts":[{"type":"text","content":"Привет!"}]}}`)}},
		journal.Recorded{At: now, Event: journal.Event{Seq: 102, Turn: 100, Type: "answer.delivered", Data: json.RawMessage(`{}`)}},
	))
	for i := range 45 {
		seq := int64(99 - i)
		turns = append(turns, makeTurn(seq, `{"kind":"signal","message":{"role":"user","parts":[{"type":"text","content":"{\"items\":[{\"body\":\"silent update\"}]}"}]}}`,
			journal.Recorded{At: now, Event: journal.Event{Seq: seq, Turn: seq, Type: "answer.withheld", Data: json.RawMessage(`{}`)}},
		))
	}
	turns = append(turns,
		makeTurn(50, `{"kind":"message","channel":"telegram","message":{"role":"user","parts":[{"type":"text","content":"joined msg"}]}}`,
			journal.Recorded{At: now, Event: journal.Event{Seq: 51, Turn: 50, Type: "turn.joined", Data: json.RawMessage(`{"into":100}`)}},
		),
		makeTurn(40, `{"kind":"talk","channel":"node","node":"laptop","modality":"voice","message":{"role":"user","parts":[{"type":"text","content":"Который час?"}]}}`,
			journal.Recorded{At: now, Event: journal.Event{Seq: 41, Turn: 40, Type: "model.replied", Data: json.RawMessage(`{"message":{"role":"assistant","parts":[{"type":"text","content":"Полночь."}]}}`)}},
			journal.Recorded{At: now, Event: journal.Event{Seq: 42, Turn: 40, Type: "answer.delivered", Data: json.RawMessage(`{}`)}},
		),
		makeTurn(30, `{"kind":"signal","message":{"role":"user","parts":[{"type":"text","content":"{\"items\":[{\"body\":\"alert\"}]}"}]}}`,
			journal.Recorded{At: now, Event: journal.Event{Seq: 31, Turn: 30, Type: "model.replied", Data: json.RawMessage(`{"message":{"role":"assistant","parts":[{"type":"text","content":"Сборка завершилась."}]}}`)}},
			journal.Recorded{At: now, Event: journal.Event{Seq: 32, Turn: 30, Type: "answer.delivered", Data: json.RawMessage(`{}`)}},
		),
	)

	cs := clientStatus{
		nodesStore: stubNodesStore{records: []nodes.Record{{Name: mustLaptopName(t), Title: "Ноутбук"}}},
		records:    stubRecords{turns: turns},
	}

	got, err := cs.Activity(t.Context(), 10, true)
	if err != nil {
		t.Fatalf("Activity(conversationOnly=true): %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len(got) = %d, want 3: %+v", len(got), got)
	}
	if got[0].Turn != 100 || got[0].Channel != "Telegram" || got[0].Input != "Привет" {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].Turn != 40 || got[1].Channel != "Ноутбук" || got[1].Modality != "voice" || got[1].Answer != "Полночь." {
		t.Fatalf("got[1] = %+v", got[1])
	}
	if got[2].Turn != 30 || got[2].Input != "" || got[2].Answer != "Сборка завершилась." {
		t.Fatalf("got[2] = %+v, want empty Input and delivered Answer", got[2])
	}
}

type fakeLiveJournal struct {
	mu    sync.Mutex
	turns []journal.Turn
	err   error
}

func (f *fakeLiveJournal) Append(_ context.Context, events ...journal.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	recs := make([]journal.Recorded, 0, len(events))
	for _, ev := range events {
		recs = append(recs, journal.Recorded{Event: ev, At: now})
	}
	f.turns = append([]journal.Turn{{Events: recs}}, f.turns...)
	return nil
}

func (f *fakeLiveJournal) Read(context.Context, int64) ([]journal.Event, error) { return nil, nil }

func (f *fakeLiveJournal) Turns(_ context.Context, q journal.Query) ([]journal.Turn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := make([]journal.Turn, 0, len(f.turns))
	for _, t := range f.turns {
		if q.Before > 0 && len(t.Events) > 0 && t.Events[0].Seq >= q.Before {
			continue
		}
		out = append(out, t)
		if q.Limit > 0 && len(out) == q.Limit {
			break
		}
	}
	return out, nil
}

func TestWatchActivityPushesOnConversationAppend(t *testing.T) {
	t.Parallel()
	sig := newActivitySignal()
	base := &fakeLiveJournal{}
	nj := notifyingJournal{Journal: base, sig: sig}
	if err := nj.Append(t.Context(), journal.Event{
		Seq:  1,
		Type: "input.received",
		Data: json.RawMessage(`{"kind":"message","channel":"telegram","message":{"role":"user","parts":[{"type":"text","content":"first"}]}}`),
	}); err != nil {
		t.Fatal(err)
	}

	cs := clientStatus{records: base, watch: sig}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	pushes := make(chan []client.ActivityItem, 8)
	done := make(chan error, 1)
	go func() {
		done <- cs.WatchActivity(ctx, 10, true, func(items []client.ActivityItem) error {
			pushes <- items
			return nil
		})
	}()

	first := <-pushes
	if len(first) != 1 || first[0].Input != "first" {
		t.Fatalf("first push = %+v", first)
	}

	// Silent signal append does not emit a duplicate push.
	if err := nj.Append(t.Context(), journal.Event{
		Seq:  2,
		Type: "input.received",
		Data: json.RawMessage(`{"kind":"signal","message":{"role":"user","parts":[{"type":"text","content":"{}"}]}}`),
	}); err != nil {
		t.Fatal(err)
	}

	// Conversation append triggers an immediate push.
	if err := nj.Append(t.Context(), journal.Event{
		Seq:  3,
		Type: "input.received",
		Data: json.RawMessage(`{"kind":"talk","channel":"node","node":"laptop","modality":"voice","message":{"role":"user","parts":[{"type":"text","content":"second"}]}}`),
	}); err != nil {
		t.Fatal(err)
	}

	second := <-pushes
	if len(second) != 2 || second[0].Input != "second" {
		t.Fatalf("second push = %+v", second)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("WatchActivity exit err = %v", err)
	}

	// Failed journal Append must not notify activitySignal; nil sig Append succeeds cleanly.
	waitCh := sig.Wait()
	base.mu.Lock()
	base.err = errors.New("db err")
	base.mu.Unlock()
	if err := nj.Append(t.Context(), journal.Event{Seq: 4}); err == nil {
		t.Fatal("expected Append error")
	}
	select {
	case <-waitCh:
		t.Fatal("activitySignal notified on failed Append")
	default:
	}

	base.mu.Lock()
	base.err = nil
	base.mu.Unlock()
	if err := (notifyingJournal{Journal: base}).Append(t.Context(), journal.Event{Seq: 4}); err != nil {
		t.Fatalf("nil-sig Append = %v", err)
	}

	// WatchActivity with nil watch sends initial snapshot and exits on context cancel.
	ctxNil, cancelNil := context.WithCancel(t.Context())
	nilDone := make(chan error, 1)
	go func() {
		nilDone <- (clientStatus{records: base, watch: nil}).WatchActivity(ctxNil, 5, true, func([]client.ActivityItem) error {
			cancelNil()
			return nil
		})
	}()
	if err := <-nilDone; err != nil {
		t.Fatalf("nil-watch WatchActivity = %v", err)
	}

	// WatchActivity propagates send error and Activity error.
	sendBoom := errors.New("send boom")
	if err := cs.WatchActivity(t.Context(), 5, true, func([]client.ActivityItem) error { return sendBoom }); !errors.Is(err, sendBoom) {
		t.Fatalf("send error = %v, want %v", err, sendBoom)
	}
	base.mu.Lock()
	base.err = errors.New("turns boom")
	base.mu.Unlock()
	if err := cs.WatchActivity(t.Context(), 5, true, func([]client.ActivityItem) error { return nil }); err == nil {
		t.Fatal("expected WatchActivity error when records fail")
	}
}

func mustNodeName(t *testing.T, raw string) nodes.Name {
	t.Helper()
	n, err := nodes.ParseName(raw)
	if err != nil {
		t.Fatalf("ParseName(%q): %v", raw, err)
	}
	return n
}

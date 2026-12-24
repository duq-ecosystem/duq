package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/channel/voice"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/models"
)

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

	gotCh := messengerChannels([]channel.Channel{channeltest.New("telegram"), voice.New(nil)})
	if len(gotCh) != 1 || gotCh[0] != "telegram" {
		t.Fatalf("messengerChannels = %v, want [telegram]", gotCh)
	}
}

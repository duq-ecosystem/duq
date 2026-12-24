package main

import (
	"context"
	"strings"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/voice"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/models"
)

func messengerChannels(channels []channel.Channel) []string {
	out := make([]string, 0, len(channels))
	for _, ch := range channels {
		if ch.Name() == voice.Name {
			continue
		}
		out = append(out, ch.Name())
	}
	return out
}

type clientStatus struct {
	version      string
	engines      *enginecommand.Engines
	table        models.Table
	channels     []string
	voiceEnabled bool
	records      journal.Records
}

func (s clientStatus) Status(_ context.Context) (client.SystemStatus, error) {
	current, names := s.engines.Current()
	tiers := make([]client.ModelTier, 0, 3)
	for _, lvl := range allLevels() {
		if m := s.table.Levels[lvl][current]; m != "" {
			tiers = append(tiers, client.ModelTier{Level: string(lvl), Model: m})
		}
	}
	return client.SystemStatus{
		Version:      s.version,
		Engine:       current,
		Engines:      names,
		Models:       tiers,
		Channels:     append([]string(nil), s.channels...),
		VoiceEnabled: s.voiceEnabled,
	}, nil
}

func (s clientStatus) Activity(ctx context.Context, limit int) ([]client.ActivityItem, error) {
	if s.records == nil {
		return nil, nil
	}
	turns, err := s.records.Turns(ctx, journal.Query{Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]client.ActivityItem, 0, len(turns))
	for _, t := range turns {
		sum := agent.SummarizeTurn(t)
		out = append(out, client.ActivityItem{
			Turn:    sum.Turn,
			At:      sum.At,
			Kind:    sum.Kind,
			Input:   sum.Input,
			Answer:  sum.Answer,
			Outcome: sum.Outcome,
			Error:   strings.Join(sum.Failures, "; "),
		})
	}
	return out, nil
}

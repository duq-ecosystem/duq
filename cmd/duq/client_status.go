package main

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type clientStatus struct {
	version      string
	revision     string
	engines      *enginecommand.Engines
	table        models.Table
	channels     []string
	voiceEnabled bool
	voiceHealth  func(context.Context) bool
	nestStatus   func() (bool, string)
	nodesStore   nodes.Store
	connected    func() map[string]bool
	records      journal.Records
}

func (s clientStatus) Status(ctx context.Context) (client.SystemStatus, error) {
	current, names := s.engines.Current()
	tiers := make([]client.ModelTier, 0, 3)
	for _, lvl := range allLevels() {
		if m := s.table.Levels[lvl][current]; m != "" {
			tiers = append(tiers, client.ModelTier{Level: string(lvl), Model: m})
		}
	}
	voiceHealthy := s.voiceEnabled && s.voiceHealth != nil && s.voiceHealth(ctx)
	nodeList, err := s.nodeStatuses(ctx)
	if err != nil {
		return client.SystemStatus{}, err
	}
	var nestSt client.NestStatus
	if s.nestStatus != nil {
		nestSt.Connected, nestSt.Version = s.nestStatus()
	}
	return client.SystemStatus{
		Version:      s.version,
		Engine:       current,
		Engines:      names,
		Models:       tiers,
		Channels:     s.expandedChannels(nodeList),
		VoiceEnabled: s.voiceEnabled,
		VoiceHealthy: voiceHealthy,
		Nodes:        nodeList,
		Nest:         nestSt,
	}, nil
}

func (s clientStatus) expandedChannels(nodeList []client.NodeStatus) []string {
	out := make([]string, 0, len(s.channels)+len(nodeList))
	for _, ch := range s.channels {
		if ch != "node" {
			out = append(out, ch)
		}
	}
	for _, n := range nodeList {
		if n.Voice {
			out = append(out, cmp.Or(n.Title, n.Name))
		}
	}
	return out
}

func (s clientStatus) nodeStatuses(ctx context.Context) ([]client.NodeStatus, error) {
	var live map[string]bool
	if s.connected != nil {
		live = s.connected()
	}
	byName := make(map[string]client.NodeStatus, len(live))
	if s.nodesStore != nil {
		records, err := s.nodesStore.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			st := s.recordToNodeStatus(r, live[r.Name.String()])
			byName[st.Name] = st
		}
	}
	for name, ok := range live {
		if ok {
			if _, exists := byName[name]; !exists {
				byName[name] = client.NodeStatus{Name: name, Connected: true}
			}
		}
	}
	out := make([]client.NodeStatus, 0, len(byName))
	for _, n := range byName {
		out = append(out, n)
	}
	slices.SortFunc(out, compareNodeStatus)
	return out, nil
}

func (s clientStatus) recordToNodeStatus(r nodes.Record, conn bool) client.NodeStatus {
	name := r.Name.String()
	return client.NodeStatus{
		ID:          r.ID,
		Name:        name,
		Title:       r.Title,
		Description: r.Description,
		Connected:   conn,
		Voice:       r.AudioIn || r.AudioOut,
		Version:     r.Version,
		Upgradable:  conn && r.Version != "" && s.revision != "" && r.Version != s.revision,
	}
}

func compareNodeStatus(a, b client.NodeStatus) int {
	if a.Connected != b.Connected {
		if a.Connected {
			return -1
		}
		return 1
	}
	if a.Voice != b.Voice {
		if a.Voice {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.Name, b.Name)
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

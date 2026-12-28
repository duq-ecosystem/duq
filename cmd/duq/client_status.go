package main

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/command/enginecommand"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/models"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type activitySignal struct {
	mu sync.Mutex
	ch chan struct{}
}

func newActivitySignal() *activitySignal {
	return &activitySignal{ch: make(chan struct{})}
}

func (s *activitySignal) Notify() {
	s.mu.Lock()
	close(s.ch)
	s.ch = make(chan struct{})
	s.mu.Unlock()
}

func (s *activitySignal) Wait() <-chan struct{} {
	s.mu.Lock()
	ch := s.ch
	s.mu.Unlock()
	return ch
}

type notifyingJournal struct {
	journal.Journal
	sig *activitySignal
}

func (j notifyingJournal) Append(ctx context.Context, events ...journal.Event) error {
	err := j.Journal.Append(ctx, events...)
	if err == nil && j.sig != nil {
		j.sig.Notify()
	}
	return err
}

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
	watch        *activitySignal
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
		Upgradable:  conn && r.Version != "" && !strings.HasPrefix(r.Version, nodes.AndroidRevisionPrefix) && s.revision != "" && r.Version != s.revision,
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

func (s clientStatus) Activity(ctx context.Context, limit int, conversationOnly bool) ([]client.ActivityItem, error) {
	if s.records == nil || limit <= 0 {
		return nil, nil
	}
	titles := s.nodeTitleMap(ctx)
	if !conversationOnly {
		turns, err := s.records.Turns(ctx, journal.Query{Limit: limit})
		if err != nil {
			return nil, err
		}
		out := make([]client.ActivityItem, 0, len(turns))
		for _, t := range turns {
			out = append(out, toActivityItem(agent.SummarizeTurn(t), titles, false))
		}
		return out, nil
	}
	return s.conversationActivity(ctx, limit, titles)
}

func (s clientStatus) conversationActivity(ctx context.Context, limit int, titles map[string]string) ([]client.ActivityItem, error) {
	const maxPages = 10
	batchSize := max(limit*2, 40)
	out := make([]client.ActivityItem, 0, limit)
	var cursor int64
	for range maxPages {
		turns, err := s.records.Turns(ctx, journal.Query{Before: cursor, Limit: batchSize})
		if err != nil {
			return nil, err
		}
		if len(turns) == 0 {
			break
		}
		for _, t := range turns {
			sum := agent.SummarizeTurn(t)
			if !isConversationTurn(sum) {
				continue
			}
			out = append(out, toActivityItem(sum, titles, true))
			if len(out) == limit {
				return out, nil
			}
		}
		if len(turns) < batchSize || len(turns[len(turns)-1].Events) == 0 {
			break
		}
		cursor = turns[len(turns)-1].Events[0].Seq
	}
	return out, nil
}

func (s clientStatus) nodeTitleMap(ctx context.Context) map[string]string {
	if s.nodesStore == nil {
		return nil
	}
	records, err := s.nodesStore.List(ctx)
	if err != nil {
		return nil
	}
	titles := make(map[string]string, len(records))
	for _, r := range records {
		if t := strings.TrimSpace(r.Title); t != "" {
			titles[r.Name.String()] = t
		}
	}
	return titles
}

func isConversationTurn(sum agent.TurnSummary) bool {
	if sum.Outcome == "joined" {
		return false
	}
	switch sum.Kind {
	case "message", "talk", "command":
		return sum.Input != "" || sum.Answer != "" || len(sum.Failures) > 0
	default:
		return sum.Outcome == "answered" && sum.Answer != ""
	}
}

func toActivityItem(sum agent.TurnSummary, titles map[string]string, conversationOnly bool) client.ActivityItem {
	input := sum.Input
	if conversationOnly && sum.Kind != "message" && sum.Kind != "talk" && sum.Kind != "command" {
		input = ""
	}
	media := make([]client.MediaRef, 0, len(sum.Media))
	for _, m := range sum.Media {
		media = append(media, client.MediaRef{
			Index:     int32(m.Index), //nolint:gosec // turn attachment count is bounded by request size.
			Name:      m.Name,
			MimeType:  m.MimeType,
			SizeBytes: m.SizeBytes,
			Role:      m.Role,
		})
	}
	return client.ActivityItem{
		Turn:     sum.Turn,
		At:       sum.At,
		Kind:     sum.Kind,
		Input:    input,
		Answer:   sum.Answer,
		Outcome:  sum.Outcome,
		Error:    strings.Join(sum.Failures, "; "),
		Channel:  resolveActivityChannel(sum, titles),
		Modality: sum.Modality,
		Media:    media,
	}
}

func (s clientStatus) TurnMedia(ctx context.Context, turn int64, index int) (client.MediaBlob, error) {
	if s.records == nil || turn <= 0 || index < 0 {
		return client.MediaBlob{}, client.ErrMediaNotFound
	}
	turns, err := s.records.Turns(ctx, journal.Query{Turn: turn})
	if err != nil {
		return client.MediaBlob{}, err
	}
	if len(turns) == 0 {
		return client.MediaBlob{}, client.ErrMediaNotFound
	}
	blob, ok := agent.ExtractTurnMedia(turns[0], index)
	if !ok {
		return client.MediaBlob{}, client.ErrMediaNotFound
	}
	return client.MediaBlob{Name: blob.Name, MimeType: blob.MimeType, Data: blob.Data}, nil
}

func (s clientStatus) WatchActivity(ctx context.Context, limit int, conversationOnly bool, send func([]client.ActivityItem) error) error {
	var (
		prev []client.ActivityItem
		sent bool
	)
	for {
		var wait <-chan struct{}
		if s.watch != nil {
			wait = s.watch.Wait()
		}
		items, err := s.Activity(ctx, limit, conversationOnly)
		if err != nil {
			return err
		}
		if !sent || !slices.EqualFunc(items, prev, equalActivityItem) {
			if err := send(items); err != nil {
				return err
			}
			prev = slices.Clone(items)
			sent = true
		}
		if wait == nil {
			<-ctx.Done()
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-wait:
		}
	}
}

func equalActivityItem(a, b client.ActivityItem) bool {
	return a.Turn == b.Turn && a.At == b.At && a.Kind == b.Kind &&
		a.Input == b.Input && a.Answer == b.Answer && a.Outcome == b.Outcome &&
		a.Error == b.Error && a.Channel == b.Channel && a.Modality == b.Modality &&
		slices.Equal(a.Media, b.Media)
}

func resolveActivityChannel(sum agent.TurnSummary, titles map[string]string) string {
	if sum.Node != "" {
		return cmp.Or(titles[sum.Node], sum.Node)
	}
	switch strings.ToLower(strings.TrimSpace(sum.Channel)) {
	case "":
		return ""
	case "telegram":
		return "Telegram"
	default:
		return sum.Channel
	}
}

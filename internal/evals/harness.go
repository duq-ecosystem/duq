package evals

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/speech"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type spyEngine struct {
	inner   engine.Engine
	mu      sync.Mutex
	systems []string
}

func newSpyEngine(inner engine.Engine) *spyEngine {
	return &spyEngine{inner: inner}
}

func (s *spyEngine) Step(ctx context.Context, req engine.Request) (engine.Reply, error) {
	s.mu.Lock()
	s.systems = append(s.systems, req.System)
	s.mu.Unlock()
	return s.inner.Step(ctx, req)
}

func (s *spyEngine) Close() error { return nil }

func (s *spyEngine) invariant() (mutated bool, sysBytes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.systems) == 0 {
		return false, 0
	}
	first := s.systems[0]
	for _, cur := range s.systems[1:] {
		if cur != first {
			return true, len(first)
		}
	}
	return false, len(first)
}

type memIdentity struct {
	mu       sync.Mutex
	user     identity.User
	accounts []identity.Account
	paired   bool
}

func newMemIdentity(lang string) *memIdentity {
	return &memIdentity{
		user:     identity.User{ID: "owner", Owner: true, Language: lang},
		accounts: []identity.Account{{Channel: "telegram", ExternalID: "owner", Address: "owner"}},
		paired:   true,
	}
}

func (m *memIdentity) Resolve(_ context.Context, ch, ext string) (identity.User, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.accounts {
		if a.Channel == ch && a.ExternalID == ext {
			return m.user, true, nil
		}
	}
	return identity.User{}, false, nil
}

func (m *memIdentity) Owner(context.Context) (identity.User, []identity.Account, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.user, slices.Clone(m.accounts), m.paired, nil
}

func (m *memIdentity) PairOwner(_ context.Context, acc identity.Account) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.paired = true
	m.accounts = []identity.Account{acc}
	return nil
}

func (m *memIdentity) SetLanguage(_ context.Context, userID, lang string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t := strings.TrimSpace(lang); t != "" && m.user.ID == userID {
		m.user.Language = t
	}
	return nil
}

func (m *memIdentity) SetVoiceprint(_ context.Context, userID string, vp []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.user.ID == userID {
		m.user.Voiceprint = slices.Clone(vp)
	}
	return nil
}

type memJournal struct {
	mu       sync.Mutex
	events   []journal.Event
	origins  map[string]struct{}
	outcomes chan<- outcome
}

func newMemJournal(outcomes chan<- outcome) *memJournal {
	return &memJournal{origins: make(map[string]struct{}), outcomes: outcomes}
}

func (j *memJournal) Append(ctx context.Context, batch ...journal.Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	j.mu.Lock()
	for _, ev := range batch {
		if ev.Origin != "" {
			if _, dup := j.origins[ev.Origin]; dup {
				j.mu.Unlock()
				return journal.ErrDuplicate
			}
		}
	}
	var withheldCount int
	for _, ev := range batch {
		ev.Seq = int64(len(j.events) + 1)
		if ev.Origin != "" {
			j.origins[ev.Origin] = struct{}{}
		}
		if ev.Type == "answer.withheld" {
			withheldCount++
		}
		j.events = append(j.events, ev)
	}
	j.mu.Unlock()
	for range withheldCount {
		j.outcomes <- outcome{kind: "withheld", text: "NO_REPLY"}
	}
	return nil
}

func (j *memJournal) Read(_ context.Context, after int64) ([]journal.Event, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []journal.Event
	for _, ev := range j.events {
		if ev.Seq > after {
			out = append(out, ev)
		}
	}
	return out, nil
}

type outcome struct {
	kind string
	text string
	card channel.ApprovalCard
}

type memChannel struct {
	inbound  chan channel.Inbound
	outcomes chan outcome
	seq      atomic.Int64
}

func newMemChannel() *memChannel {
	return &memChannel{
		inbound:  make(chan channel.Inbound, 16),
		outcomes: make(chan outcome, 32),
	}
}

func (c *memChannel) Name() string { return "telegram" }

func (c *memChannel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-c.inbound:
			if err := accept(ctx, m); err != nil {
				return err
			}
		}
	}
}

func (c *memChannel) Send(_ context.Context, _, text string, part int) (bool, error) {
	if part > 0 {
		return false, channel.ErrRefused
	}
	c.outcomes <- outcome{kind: "message", text: text}
	return false, nil
}

func (c *memChannel) SendApproval(_ context.Context, _ string, card channel.ApprovalCard) (string, error) {
	id := fmt.Sprintf("card-%d", c.seq.Add(1))
	c.outcomes <- outcome{kind: "card", text: card.Text, card: card}
	return id, nil
}

func (c *memChannel) ResolveApproval(context.Context, string, string) error { return nil }

func (c *memChannel) SendPhoto(_ context.Context, _ string, _ channel.Attachment, caption string) error {
	c.outcomes <- outcome{kind: "message", text: caption}
	return nil
}

func (c *memChannel) SendDocument(_ context.Context, _ string, _ channel.Attachment, caption string) error {
	c.outcomes <- outcome{kind: "message", text: caption}
	return nil
}

type memSpeech struct{}

func (memSpeech) Transcribe(context.Context, []byte, string) (string, error) { return "", nil }
func (memSpeech) Synthesize(context.Context, string, string) ([]byte, error) { return nil, nil }
func (memSpeech) Converse(context.Context, string, string) (bool, error)     { return true, nil }
func (memSpeech) Call(context.Context, string, string, string, time.Duration) (speech.CallResult, error) {
	return speech.CallResult{Outcome: speech.CallAccepted, Node: "kitchen"}, nil
}
func (memSpeech) ExtractVoiceprint(context.Context, []byte, string, string) ([]float32, uint32, error) {
	return nil, 0, nil
}
func (memSpeech) SetOwnerVoiceprint(context.Context, []float32, float32) (bool, error) {
	return false, nil
}

type staticTools struct {
	list []tools.Tool
}

func (s staticTools) List(context.Context) ([]tools.Tool, error)    { return s.list, nil }
func (s staticTools) Groups(context.Context) ([]tools.Group, error) { return nil, nil }

func directToolsProvider(src tools.Source) tools.Provider {
	return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) {
		return src.List(ctx)
	})
}

type session struct {
	ag      *agent.Agent
	ch      *memChannel
	journal *memJournal
	spy     *spyEngine
	stop    func()
}

func startSession(ctx context.Context, cfg Config, ownerLang string, tlList []tools.Tool, keepTurns int, customFits func(engine.Request) bool) (*session, error) {
	ch := newMemChannel()
	j := newMemJournal(ch.outcomes)
	spy := newSpyEngine(cfg.Default)
	toolsWrap := cfg.Tools
	if toolsWrap == nil {
		toolsWrap = directToolsProvider
	}
	fitsFn := cfg.Fits
	if fitsFn == nil {
		fitsFn = func(engine.Request) bool { return true }
	}
	if customFits != nil {
		fitsFn = customFits
	}
	log := slog.New(slog.DiscardHandler)
	ag, err := agent.New(agent.Parts{
		Log:        log,
		Engine:     spy,
		EngineName: nonEmpty(cfg.EngineName, "eval"),
		EngineDown: "engine down",
		Gate:       approval.NewGate(staticTools{list: tlList}),
		Tools:      toolsWrap,
		Journal:    j,
		Identity:   newMemIdentity(ownerLang),
		Fits:       fitsFn,
		KeepTurns:  keepTurns,
		Version: agent.Version{Name: "0.6.1.0", Notes: func(string) ([]agent.Note, error) {
			return []agent.Note{{Version: "0.6.1.0", Text: "Behavioural baseline."}}, nil
		}},
		DefaultChannel: "telegram",
		ClientOrigin:   "https://client.example",
		Channels:       []channel.Channel{ch},
		Speech:         memSpeech{},
		NodeLabel:      func(name string) string { return name },
	})
	if err != nil {
		return nil, err
	}
	if err := ag.Start(ctx); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if runErr := ag.Run(runCtx); runErr != nil {
			log.Debug("eval agent stopped", "error", runErr)
		}
	}()
	stop := func() {
		cancel()
		<-done
	}
	select {
	case <-ctx.Done():
		stop()
		return nil, ctx.Err()
	case <-ch.outcomes:
	}
	return &session{ag: ag, ch: ch, journal: j, spy: spy, stop: stop}, nil
}

func (s *session) sendText(ctx context.Context, id, lang, text string) (outcome, error) {
	s.ch.inbound <- channel.Inbound{ID: id, Sender: "owner", Address: "owner", Language: lang, Text: text}
	return s.nextOutcome(ctx)
}

func (s *session) sendApproval(ctx context.Context, id, cardID string, approved bool) (outcome, error) {
	s.ch.inbound <- channel.Inbound{
		ID: id, Sender: "owner", Address: "owner", Language: "ru",
		Press: channel.ApprovalPress{ID: cardID, Approved: approved},
	}
	return s.nextOutcome(ctx)
}

func (s *session) nextOutcome(ctx context.Context) (outcome, error) {
	select {
	case <-ctx.Done():
		return outcome{}, errors.Join(errors.New("timed out waiting for turn outcome"), ctx.Err())
	case out := <-s.ch.outcomes:
		return out, nil
	}
}

package isolated

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/tools"
)

const (
	maxBatchSize      = 64
	batchConcurrency  = 8
	maxSessionMsgs    = 40
	idempotencyWindow = 10 * time.Minute
	maxUsageHours     = 720
)

// Dependencies wires storage, engines, and clock into Service.
type Dependencies struct {
	Configs     map[string]AgentConfig
	Engines     map[string]map[string]engine.Engine
	Sessions    SessionStore
	Idempotency IdempotencyStore
	Usage       UsageStore
	Now         func() time.Time
}

// Service executes turns and batches for isolated agents.
type Service struct {
	configs     map[string]AgentConfig
	engines     map[string]map[string]engine.Engine
	sessions    SessionStore
	idempotency IdempotencyStore
	usage       UsageStore
	now         func() time.Time
}

// New constructs a Service from Dependencies.
func New(deps Dependencies) (*Service, error) {
	if len(deps.Configs) == 0 {
		return nil, errors.New("isolated: at least one agent config is required")
	}
	if deps.Sessions == nil || deps.Idempotency == nil || deps.Usage == nil {
		return nil, errors.New("isolated: stores are required")
	}
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		configs:     maps.Clone(deps.Configs),
		engines:     deps.Engines,
		sessions:    deps.Sessions,
		idempotency: deps.Idempotency,
		usage:       deps.Usage,
		now:         now,
	}, nil
}

// Healthz returns liveness of the isolated subsystem.
func (s *Service) Healthz() HealthzResponse {
	return HealthzResponse{Status: "ok", Agents: len(s.configs)}
}

// Health returns configuration summary for one authenticated agent.
func (s *Service) Health(agent string) (HealthResponse, error) {
	cfg, ok := s.configs[agent]
	if !ok {
		return HealthResponse{}, invalidRequest("unknown agent")
	}
	branches := slices.Collect(maps.Keys(cfg.Branches))
	slices.Sort(branches)
	return HealthResponse{
		Protocol: ProtocolVersion,
		Status:   "ok",
		Agent:    agent,
		Model:    cfg.Model,
		Branches: branches,
	}, nil
}

// DeleteSession deletes persisted session history for (agent, branch, sessionID).
func (s *Service) DeleteSession(ctx context.Context, agent, branch, sessionID string) error {
	if _, ok := s.configs[agent]; !ok {
		return invalidRequest("unknown agent")
	}
	if sessionID == "" {
		return invalidRequest("session_id is required")
	}
	return s.sessions.DeleteSession(ctx, agent, branch, sessionID)
}

// Usage returns aggregated token and latency metrics for agent over the last hours.
func (s *Service) Usage(ctx context.Context, agent string, hours int) (UsageReport, error) {
	if _, ok := s.configs[agent]; !ok {
		return UsageReport{}, invalidRequest("unknown agent")
	}
	if hours <= 0 || hours > maxUsageHours {
		return UsageReport{}, invalidRequest("hours must be between 1 and 720")
	}
	report, err := s.usage.QueryUsage(ctx, agent, s.now().Add(-time.Duration(hours)*time.Hour))
	if err != nil {
		return UsageReport{}, err
	}
	report.Protocol = ProtocolVersion
	report.Hours = hours
	return report, nil
}

// Turn validates, deduplicates, executes, and records a single isolated-agent turn.
func (s *Service) Turn(ctx context.Context, agent string, req TurnRequest) (TurnResponse, error) {
	cfg, eng, model, err := s.resolveTurnTarget(agent, req)
	if err != nil {
		return TurnResponse{}, err
	}
	provider, collector, err := buildToolProvider(cfg.Tools, req.Tools)
	if err != nil {
		return TurnResponse{}, err
	}
	claim, err := s.idempotency.Claim(ctx, agent, req.RequestID, s.now().Add(idempotencyWindow))
	if err != nil {
		return TurnResponse{}, err
	}
	if cached, handled, err := handleClaim(claim); handled || err != nil {
		return cached, err
	}
	resp, err := s.runTurn(ctx, agent, model, eng, req, provider, collector)
	if err != nil {
		if relErr := s.idempotency.Release(context.WithoutCancel(ctx), agent, req.RequestID); relErr != nil {
			return TurnResponse{}, errors.Join(err, relErr)
		}
		return TurnResponse{}, err
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		return TurnResponse{}, err
	}
	if err := s.idempotency.Complete(context.WithoutCancel(ctx), agent, req.RequestID, raw); err != nil {
		return TurnResponse{}, err
	}
	return resp, nil
}

// Batch runs up to 64 turns concurrently with bounded parallelism and returns results in order.
func (s *Service) Batch(ctx context.Context, agent string, req BatchRequest) (BatchResponse, error) {
	if req.RequestID == "" {
		return BatchResponse{}, invalidRequest("request_id is required")
	}
	if len(req.Turns) == 0 || len(req.Turns) > maxBatchSize {
		return BatchResponse{}, invalidRequest("turns must contain between 1 and 64 items")
	}
	results := make([]BatchResult, len(req.Turns))
	sem := make(chan struct{}, batchConcurrency)
	var wg sync.WaitGroup
	for i, turn := range req.Turns {
		wg.Add(1)
		go func(idx int, item TurnRequest) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = s.runBatchItem(ctx, agent, item)
		}(i, turn)
	}
	wg.Wait()
	return BatchResponse{Protocol: ProtocolVersion, RequestID: req.RequestID, Results: results}, nil
}

func (s *Service) runBatchItem(ctx context.Context, agent string, item TurnRequest) BatchResult {
	resp, err := s.Turn(ctx, agent, item)
	if err == nil {
		return BatchResult{Status: 200, TurnResponse: &resp}
	}
	var protoErr *Error
	if errors.As(err, &protoErr) {
		return BatchResult{Status: protoErr.Status, Error: &ErrorBody{Code: protoErr.Code, Message: protoErr.Message}}
	}
	return BatchResult{Status: 503, Error: &ErrorBody{Code: "engine_unavailable", Message: err.Error()}}
}

func (s *Service) resolveTurnTarget(agent string, req TurnRequest) (AgentConfig, engine.Engine, string, error) {
	cfg, ok := s.configs[agent]
	if !ok {
		return AgentConfig{}, nil, "", invalidRequest("unknown agent")
	}
	if err := validateTurnRequest(req); err != nil {
		return AgentConfig{}, nil, "", err
	}
	model := cfg.Model
	if req.Branch != "" {
		br, exists := cfg.Branches[req.Branch]
		if !exists {
			return AgentConfig{}, nil, "", invalidRequest(fmt.Sprintf("unknown branch %q", req.Branch))
		}
		model = br.Model
	}
	eng := s.engines[agent][req.Branch]
	if eng == nil {
		return AgentConfig{}, nil, "", engineUnavailable("engine is not configured")
	}
	return cfg, eng, model, nil
}

func validateTurnRequest(req TurnRequest) error {
	if req.RequestID == "" {
		return invalidRequest("request_id is required")
	}
	if req.DeadlineMS <= 0 {
		return invalidRequest("deadline_ms must be positive")
	}
	if len(req.Messages) == 0 {
		return invalidRequest("messages must not be empty")
	}
	for _, m := range req.Messages {
		if m.Role != string(dialog.User) && m.Role != string(dialog.Assistant) {
			return invalidRequest(fmt.Sprintf("unsupported message role %q", m.Role))
		}
	}
	return nil
}

func handleClaim(claim ClaimResult) (TurnResponse, bool, error) {
	switch claim.State {
	case IdempotencyDone:
		var cached TurnResponse
		if err := json.Unmarshal(claim.Response, &cached); err != nil {
			return TurnResponse{}, true, engineUnavailable("corrupt cached response")
		}
		return cached, true, nil
	case IdempotencyInFlight:
		return TurnResponse{}, true, inFlightError("request_id is already in flight")
	default:
		return TurnResponse{}, false, nil
	}
}

func (s *Service) runTurn(
	ctx context.Context,
	agent, model string,
	eng engine.Engine,
	req TurnRequest,
	provider tools.Provider,
	collector *toolCollector,
) (TurnResponse, error) {
	start := s.now()
	history, err := s.loadHistory(ctx, agent, req.Branch, req.SessionID)
	if err != nil {
		return TurnResponse{}, err
	}
	msgs := appendMessages(history, req.Messages)
	turnCtx, cancel := context.WithTimeout(ctx, time.Duration(req.DeadlineMS)*time.Millisecond)
	defer cancel()
	reply, err := eng.Step(turnCtx, engine.Request{System: req.System, Messages: msgs, Tools: provider})
	if err != nil {
		return TurnResponse{}, mapEngineError(turnCtx, err)
	}
	latency := s.now().Sub(start).Milliseconds()
	if err := s.persistTurn(ctx, agent, model, req, msgs, reply, latency); err != nil {
		return TurnResponse{}, err
	}
	return TurnResponse{
		Protocol:  ProtocolVersion,
		RequestID: req.RequestID,
		SessionID: req.SessionID,
		Branch:    req.Branch,
		Text:      reply.Message.Text(),
		ToolCalls: collector.collected(),
		Usage: Usage{
			Model:        model,
			InputTokens:  reply.Usage.InputTokens,
			OutputTokens: reply.Usage.OutputTokens,
			CacheRead:    reply.Usage.CacheReadInputTokens,
		},
		TimingMS: latency,
	}, nil
}

func (s *Service) loadHistory(ctx context.Context, agent, branch, sessionID string) ([]dialog.Message, error) {
	if sessionID == "" {
		return nil, nil
	}
	return s.sessions.GetSession(ctx, agent, branch, sessionID)
}

func (s *Service) persistTurn(
	ctx context.Context,
	agent, model string,
	req TurnRequest,
	msgs []dialog.Message,
	reply engine.Reply,
	latency int64,
) error {
	if req.SessionID != "" {
		updated := trimSession(append(msgs, dialog.TextMessage(dialog.Assistant, reply.Message.Text())))
		if err := s.sessions.SaveSession(ctx, agent, req.Branch, req.SessionID, updated, reply.Usage.InputTokens); err != nil {
			return err
		}
	}
	return s.usage.RecordUsage(ctx, UsageRecord{
		Agent:           agent,
		Branch:          req.Branch,
		Model:           model,
		InputTokens:     reply.Usage.InputTokens,
		OutputTokens:    reply.Usage.OutputTokens,
		CacheReadTokens: reply.Usage.CacheReadInputTokens,
		LatencyMS:       latency,
	})
}

func appendMessages(history []dialog.Message, incoming []Message) []dialog.Message {
	out := make([]dialog.Message, 0, len(history)+len(incoming))
	out = append(out, history...)
	for _, m := range incoming {
		out = append(out, dialog.TextMessage(dialog.Role(m.Role), m.Content))
	}
	return out
}

func trimSession(msgs []dialog.Message) []dialog.Message {
	if len(msgs) <= maxSessionMsgs {
		return msgs
	}
	return msgs[len(msgs)-maxSessionMsgs:]
}

func mapEngineError(turnCtx context.Context, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(turnCtx.Err(), context.DeadlineExceeded) || errors.Is(err, engine.ErrTimeout) {
		return deadlineExceeded("turn exceeded deadline_ms")
	}
	return engineUnavailable(err.Error())
}

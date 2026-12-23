// Package acpserver serves Duq's internal ACP endpoint for duq-voice dual sessions (cheap speculative talker +
// default agent) over the private voice network.
package acpserver

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	acp "github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/channel/voice"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
)

// Config configures the internal ACP server.
type Config struct {
	EngineName   string
	CheapEngine  engine.Engine
	Snapshot     func() *agent.Snapshot
	CommitTalk   func(ctx context.Context, origin, node, userText, playedText string, interrupted bool, usage dialog.Usage) error
	VoiceChannel *voice.Channel
	Log          *slog.Logger
}

// Server accepts ACP connections from duq-voice (P-7) and routes cheap/default sessions.
type Server struct {
	cfg    Config
	bootID string
	nextID atomic.Uint64
	mu     sync.Mutex
	conns  map[*connHandler]struct{}
}

// New returns a new internal ACP Server.
func New(cfg Config) *Server {
	return &Server{
		cfg:    cfg,
		bootID: rand.Text()[:12],
		conns:  make(map[*connHandler]struct{}),
	}
}

// Serve accepts connections on lis until ctx is canceled.
func (s *Server) Serve(ctx context.Context, lis net.Listener) error {
	go func() {
		<-ctx.Done()
		if err := lis.Close(); err != nil && s.cfg.Log != nil {
			s.cfg.Log.Warn("acpserver listener close", "error", err)
		}
	}()
	for {
		conn, err := lis.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		go func() {
			if err := s.ServeConn(ctx, conn); err != nil && !errors.Is(err, context.Canceled) && s.cfg.Log != nil {
				s.cfg.Log.Warn("acpserver connection ended", "error", err)
			}
		}()
	}
}

// ServeConn serves one ACP connection over conn until it closes or ctx ends.
func (s *Server) ServeConn(ctx context.Context, conn io.ReadWriteCloser) error {
	defer func() {
		if err := conn.Close(); err != nil && s.cfg.Log != nil {
			s.cfg.Log.Warn("acpserver connection close", "error", err)
		}
	}()
	h := &connHandler{
		srv:      s,
		sessions: make(map[string]*sessionState),
	}
	ready := make(chan struct{})
	gated := &gatedReadWriteCloser{ReadWriteCloser: conn, ready: ready}
	h.conn = acp.NewAgentSideConnection(h, gated, gated)
	if s.cfg.Log != nil {
		h.conn.SetLogger(s.cfg.Log)
	}
	close(ready)
	s.mu.Lock()
	s.conns[h] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.conns, h)
		s.mu.Unlock()
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-h.conn.Done():
		return nil
	}
}

// NotifyApprovalDone notifies active cheap voice sessions when a kindApproval turn finishes in DUQ_DEFAULT_CHANNEL.
func (s *Server) NotifyApprovalDone(ctx context.Context, tool string, approved bool, outcome string) {
	s.mu.Lock()
	conns := make([]*connHandler, 0, len(s.conns))
	for h := range s.conns {
		conns = append(conns, h)
	}
	s.mu.Unlock()

	note := fmt.Sprintf("[approval %s: %s (%s)]", tool, outcome, map[bool]string{true: "approved", false: "rejected"}[approved])
	for _, h := range conns {
		h.notifyApproval(ctx, note)
	}
}

type gatedReadWriteCloser struct {
	io.ReadWriteCloser
	ready chan struct{}
	once  sync.Once
}

func (g *gatedReadWriteCloser) Read(p []byte) (int, error) {
	g.once.Do(func() { <-g.ready })
	return g.ReadWriteCloser.Read(p)
}

type sessionState struct {
	id     string
	level  string
	node   string
	mu     sync.Mutex
	cancel context.CancelFunc
}

type connHandler struct {
	srv      *Server
	conn     *acp.AgentSideConnection
	mu       sync.Mutex
	sessions map[string]*sessionState
}

var _ acp.Agent = (*connHandler)(nil)

func (h *connHandler) notifyApproval(ctx context.Context, text string) {
	h.mu.Lock()
	var ids []acp.SessionId
	for _, sess := range h.sessions {
		if sess.level == "cheap" {
			ids = append(ids, acp.SessionId(sess.id))
		}
	}
	h.mu.Unlock()
	for _, id := range ids {
		if err := h.conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: id,
			Update:    acp.UpdateAgentMessageText(text),
		}); err != nil && h.srv.cfg.Log != nil {
			h.srv.cfg.Log.Warn("acpserver notifyApproval", "error", err)
		}
	}
}

func (h *connHandler) Authenticate(context.Context, acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, nil
}

func (h *connHandler) Initialize(_ context.Context, params acp.InitializeRequest) (acp.InitializeResponse, error) {
	duqRaw, err := json.Marshal(map[string]any{
		"eagerPartials": h.srv.cfg.EngineName == "native",
	})
	if err != nil {
		return acp.InitializeResponse{}, err
	}
	return acp.InitializeResponse{
		ProtocolVersion: params.ProtocolVersion,
		AgentInfo:       &acp.Implementation{Name: "duq"},
		Meta: acp.Meta{
			"duq": duqRaw,
		},
	}, nil
}

func (*connHandler) Logout(context.Context, acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, nil
}

func (h *connHandler) NewSession(_ context.Context, params acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	level, node, _, _ := parseDuqMeta(params.Meta)
	if level == "" {
		level = "default"
	}
	id := fmt.Sprintf("voice-%d", h.srv.nextID.Add(1))
	h.mu.Lock()
	h.sessions[id] = &sessionState{id: id, level: level, node: node}
	h.mu.Unlock()
	return acp.NewSessionResponse{SessionId: acp.SessionId(id)}, nil
}

func (h *connHandler) Cancel(_ context.Context, params acp.CancelNotification) error {
	h.mu.Lock()
	sess := h.sessions[string(params.SessionId)]
	h.mu.Unlock()
	if sess == nil {
		return nil
	}
	sess.mu.Lock()
	cancel := sess.cancel
	sess.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (h *connHandler) CloseSession(_ context.Context, params acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	h.mu.Lock()
	sess := h.sessions[string(params.SessionId)]
	delete(h.sessions, string(params.SessionId))
	h.mu.Unlock()
	if sess != nil {
		sess.mu.Lock()
		cancel := sess.cancel
		sess.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
	return acp.CloseSessionResponse{}, nil
}

func (*connHandler) DeleteSession(context.Context, acp.DeleteSessionRequest) (acp.DeleteSessionResponse, error) {
	return acp.DeleteSessionResponse{}, nil
}

func (*connHandler) ListSessions(context.Context, acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, nil
}

func (*connHandler) ResumeSession(context.Context, acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	return acp.ResumeSessionResponse{}, nil
}

func (*connHandler) SetSessionConfigOption(context.Context, acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	return acp.SetSessionConfigOptionResponse{}, nil
}

func (*connHandler) SetSessionMode(context.Context, acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	return acp.SetSessionModeResponse{}, nil
}

func (h *connHandler) Prompt(ctx context.Context, params acp.PromptRequest) (acp.PromptResponse, error) {
	h.mu.Lock()
	sess := h.sessions[string(params.SessionId)]
	h.mu.Unlock()
	if sess == nil {
		return acp.PromptResponse{}, fmt.Errorf("unknown session %q", params.SessionId)
	}
	promptCtx, cancel := context.WithCancel(ctx)
	sess.mu.Lock()
	sess.cancel = cancel
	sess.mu.Unlock()
	defer func() {
		cancel()
		sess.mu.Lock()
		sess.cancel = nil
		sess.mu.Unlock()
	}()

	userText := extractPromptText(params.Prompt)
	if sess.level == "cheap" {
		return h.promptCheap(promptCtx, sess, params, userText)
	}
	return h.promptDefault(promptCtx, sess, userText)
}

func (h *connHandler) promptCheap(ctx context.Context, sess *sessionState, params acp.PromptRequest, userText string) (acp.PromptResponse, error) {
	if h.srv.cfg.CheapEngine == nil {
		return acp.PromptResponse{}, errors.New("acpserver: cheap engine is not configured")
	}
	snap := h.loadSnapshot()
	msgs := append(slices.Clone(snap.Messages), dialog.TextMessage(dialog.User, userText))
	var sentLen int
	req := engine.Request{
		System:   snap.System,
		Summary:  snap.Summary,
		Messages: msgs,
		Watch: func(m dialog.Message) {
			sentLen = h.sendDelta(ctx, params.SessionId, m.Text(), sentLen)
		},
	}
	reply, err := h.srv.cfg.CheapEngine.Step(ctx, req)
	if ctx.Err() != nil {
		// Canceled speculation leaves zero events in the journal.
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil //nolint:nilerr // canceled speculation returns StopReasonCancelled cleanly.
	}
	if err != nil {
		return acp.PromptResponse{}, err
	}
	fullText := reply.Message.Text()
	h.sendDelta(ctx, params.SessionId, fullText, sentLen)
	if err := h.commitCheapTurn(ctx, sess, params.Meta, userText, fullText, reply.Usage); err != nil {
		return acp.PromptResponse{}, err
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func (h *connHandler) loadSnapshot() agent.Snapshot {
	if h.srv.cfg.Snapshot == nil {
		return agent.Snapshot{}
	}
	if loaded := h.srv.cfg.Snapshot(); loaded != nil {
		return *loaded
	}
	return agent.Snapshot{}
}

func (h *connHandler) sendDelta(ctx context.Context, sessionID acp.SessionId, text string, sentLen int) int {
	if len(text) <= sentLen {
		return sentLen
	}
	if err := h.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: sessionID,
		Update:    acp.UpdateAgentMessageText(text[sentLen:]),
	}); err != nil && h.srv.cfg.Log != nil {
		h.srv.cfg.Log.Warn("acpserver stream delta", "error", err)
	}
	return len(text)
}

func (h *connHandler) commitCheapTurn(ctx context.Context, sess *sessionState, meta acp.Meta, userText, fullText string, usage dialog.Usage) error {
	if h.srv.cfg.CommitTalk == nil {
		return nil
	}
	_, metaNode, playedText, interrupted := parseDuqMeta(meta)
	if playedText == "" {
		playedText = fullText
	}
	node := metaNode
	if node == "" {
		node = sess.node
	}
	origin := fmt.Sprintf("voice:%s-%s-%d", h.srv.bootID, sess.id, h.srv.nextID.Add(1))
	return h.srv.cfg.CommitTalk(ctx, origin, node, userText, playedText, interrupted, usage)
}

func (h *connHandler) promptDefault(ctx context.Context, sess *sessionState, userText string) (acp.PromptResponse, error) {
	if h.srv.cfg.VoiceChannel == nil {
		return acp.PromptResponse{}, errors.New("acpserver: voice channel is not configured")
	}
	id := fmt.Sprintf("default-%s-%s-%d", h.srv.bootID, sess.id, h.srv.nextID.Add(1))
	answer, err := h.srv.cfg.VoiceChannel.Ask(ctx, id, userText)
	if ctx.Err() != nil {
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil //nolint:nilerr // canceled prompt returns StopReasonCancelled cleanly.
	}
	if err != nil {
		return acp.PromptResponse{}, err
	}
	if err := h.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: acp.SessionId(sess.id),
		Update:    acp.UpdateAgentMessageText(answer),
	}); err != nil && h.srv.cfg.Log != nil {
		h.srv.cfg.Log.Warn("acpserver default reply update", "error", err)
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil
}

func extractPromptText(blocks []acp.ContentBlock) string {
	var parts []string
	for _, b := range blocks {
		if b.Text != nil {
			parts = append(parts, b.Text.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func parseDuqMeta(meta acp.Meta) (level, node, playedText string, interrupted bool) {
	raw, ok := meta["duq"]
	if !ok || len(raw) == 0 {
		return "", "", "", false
	}
	var duq struct {
		Level       string `json:"level"`
		Node        string `json:"node"`
		PlayedText  string `json:"playedText"`
		Interrupted bool   `json:"interrupted"`
	}
	if err := json.Unmarshal(raw, &duq); err != nil {
		return "", "", "", false
	}
	return duq.Level, duq.Node, duq.PlayedText, duq.Interrupted
}

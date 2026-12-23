package acpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"
	"testing"

	acp "github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/agent"
	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/channel/voice"
	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
	"github.com/duq-ecosystem/duq/internal/voice/acpserver"
)

type testClient struct{}

func (*testClient) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return nil
}
func (*testClient) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{}, nil
}

func (*testClient) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, nil
}
func (*testClient) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, nil
}
func (*testClient) RequestPermission(context.Context, acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	return acp.RequestPermissionResponse{}, nil
}
func (*testClient) SessionUpdate(context.Context, acp.SessionNotification) error {
	return nil
}
func (*testClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, nil
}
func (*testClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, nil
}
func (*testClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, nil
}
func (*testClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, nil
}
func (*testClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, nil
}

// Pipeline: Architecture rules document P-7 and internal ACP boundary
// Pipeline: Talker turn preserves pending Telegram approval card
func TestACPServerCheapCancelAndCommitTalk(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	vch := voice.New(slog.New(slog.DiscardHandler))
	started := make(chan struct{})
	release := make(chan struct{})
	cheapEng := enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
		if req.Messages[len(req.Messages)-1].Text() == "cancel-me" {
			close(started)
			<-ctx.Done()
			return engine.Reply{}, ctx.Err()
		}
		return engine.Reply{Message: dialog.TextMessage(dialog.Assistant, "Полный ответ, который перебили.")}, nil
	})
	_ = release

	ag, err := agent.New(agent.Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.New(enginetest.Answer("default-ok")),
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        agent.Version{Name: "1.0.0", Notes: func(string) ([]agent.Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram"), vch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ag.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	srv := acpserver.New(acpserver.Config{
		EngineName:   "native",
		CheapEngine:  cheapEng,
		Snapshot:     ag.Snapshot,
		CommitTalk:   ag.CommitTalk,
		VoiceChannel: vch,
		Log:          slog.New(slog.DiscardHandler),
	})

	serverConn, clientConn := net.Pipe()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		if err := srv.ServeConn(ctx, serverConn); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()

	client := acp.NewClientSideConnection(&testClient{}, clientConn, clientConn)
	defer func() {
		if err := clientConn.Close(); err != nil {
			t.Error(err)
		}
	}()

	initResp, err := client.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	var duqMeta struct {
		EagerPartials bool `json:"eagerPartials"`
	}
	if err := json.Unmarshal(initResp.Meta["duq"], &duqMeta); err != nil || !duqMeta.EagerPartials {
		t.Fatalf("eagerPartials = (%+v, %v), want true for native engine", duqMeta, err)
	}

	newSessMeta, err := json.Marshal(map[string]any{"level": "cheap", "node": "kitchen"})
	if err != nil {
		t.Fatal(err)
	}
	sessResp, err := client.NewSession(ctx, acp.NewSessionRequest{
		Cwd:        "/",
		McpServers: []acp.McpServer{},
		Meta:       acp.Meta{"duq": newSessMeta},
	})
	if err != nil {
		t.Fatalf("NewSession() error = %v", err)
	}

	// Pipeline: Canceled talker speculation leaves zero events in the journal
	// 1. Canceled speculation leaves zero events in the journal.
	doneCancel := make(chan error, 1)
	go func() {
		_, err := client.Prompt(ctx, acp.PromptRequest{
			SessionId: sessResp.SessionId,
			Prompt:    []acp.ContentBlock{acp.TextBlock("cancel-me")},
		})
		doneCancel <- err
	}()
	<-started
	if err := client.Cancel(ctx, acp.CancelNotification{SessionId: sessResp.SessionId}); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if err := <-doneCancel; err != nil {
		t.Fatalf("canceled Prompt() error = %v", err)
	}
	events, err := j.Read(ctx, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("canceled speculation left %d events in journal, want 0", len(events))
	}

	// Pipeline: Committed talker reply appends atomic kind=talk batch with played_text
	// 2. Completed cheap turn with _meta.duq.playedText commits atomic kind="talk" batch.
	playedMeta, err := json.Marshal(map[string]any{"playedText": "Хорошо, посмотрю.", "interrupted": true})
	if err != nil {
		t.Fatal(err)
	}
	promptResp, err := client.Prompt(ctx, acp.PromptRequest{
		SessionId: sessResp.SessionId,
		Prompt:    []acp.ContentBlock{acp.TextBlock("Проверь")},
		Meta:      acp.Meta{"duq": playedMeta},
	})
	if err != nil {
		t.Fatalf("Prompt() error = %v", err)
	}
	if promptResp.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("StopReason = %v, want EndTurn", promptResp.StopReason)
	}

	events, err = j.Read(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	types := make([]string, 0, len(events))
	for _, ev := range events {
		types = append(types, ev.Type)
	}
	wantTypes := []string{"input.received", "turn.started", "model.replied", "turn.finished", "answer.delivered"}
	if !slices.Equal(types, wantTypes) {
		t.Fatalf("event types = %v, want %v", types, wantTypes)
	}
	var replied struct {
		Level   string         `json:"level"`
		Message dialog.Message `json:"message"`
	}
	if err := json.Unmarshal(events[2].Data, &replied); err != nil {
		t.Fatal(err)
	}
	if replied.Level != "cheap" || replied.Message.Text() != "Хорошо, посмотрю." {
		t.Fatalf("model.replied = %+v, want level=cheap and playedText", replied)
	}
}

type recordingClient struct {
	testClient
	updates chan string
}

func (c *recordingClient) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	if n.Update.AgentMessageChunk != nil && n.Update.AgentMessageChunk.Content.Text != nil {
		c.updates <- n.Update.AgentMessageChunk.Content.Text.Text
	}
	return nil
}

type memListener struct {
	conns  chan net.Conn
	closed chan struct{}
}

func (l *memListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, errors.New("closed")
	}
}

func (l *memListener) Close() error {
	select {
	case <-l.closed:
	default:
		close(l.closed)
	}
	return nil
}

func (l *memListener) Addr() net.Addr { return &net.TCPAddr{} }

func TestServeDefaultSessionAndApprovalNotice(t *testing.T) {
	t.Parallel()
	vch := voice.New(slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go func() {
		if err := vch.Receive(ctx, func(ctx context.Context, in channel.Inbound) error {
			_, err := vch.Send(ctx, in.Address, "default-reply:"+in.Text, 0)
			return err
		}); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()

	srv := acpserver.New(acpserver.Config{
		EngineName:   "antigravity",
		VoiceChannel: vch,
		Log:          slog.New(slog.DiscardHandler),
	})
	lis := &memListener{conns: make(chan net.Conn, 1), closed: make(chan struct{})}
	go func() {
		if err := srv.Serve(ctx, lis); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()

	serverConn, conn := net.Pipe()
	lis.conns <- serverConn
	defer func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}()

	rc := &recordingClient{updates: make(chan string, 8)}
	client := acp.NewClientSideConnection(rc, conn, conn)

	initResp, err := client.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	if err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}
	var duqMeta struct {
		EagerPartials bool `json:"eagerPartials"`
	}
	if err := json.Unmarshal(initResp.Meta["duq"], &duqMeta); err != nil || duqMeta.EagerPartials {
		t.Fatalf("eagerPartials = (%+v, %v), want false for antigravity", duqMeta, err)
	}

	if _, err := client.Authenticate(ctx, acp.AuthenticateRequest{}); err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if _, err := client.Logout(ctx, acp.LogoutRequest{}); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}

	// Default session routes through VoiceChannel.
	defSess, err := client.NewSession(ctx, acp.NewSessionRequest{Cwd: "/", McpServers: []acp.McpServer{}})
	if err != nil {
		t.Fatalf("NewSession(default) error = %v", err)
	}
	resp, err := client.Prompt(ctx, acp.PromptRequest{
		SessionId: defSess.SessionId,
		Prompt:    []acp.ContentBlock{acp.TextBlock("запусти проверку")},
	})
	if err != nil || resp.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("Prompt(default) = (%+v, %v)", resp, err)
	}
	if got := <-rc.updates; got != "default-reply:запусти проверку" {
		t.Fatalf("default update = %q", got)
	}

	// Cheap session receives NotifyApprovalDone.
	cheapMeta, err := json.Marshal(map[string]any{"level": "cheap"})
	if err != nil {
		t.Fatal(err)
	}
	cheapSess, err := client.NewSession(ctx, acp.NewSessionRequest{
		Cwd:        "/",
		McpServers: []acp.McpServer{},
		Meta:       acp.Meta{"duq": cheapMeta},
	})
	if err != nil {
		t.Fatalf("NewSession(cheap) error = %v", err)
	}
	srv.NotifyApprovalDone(ctx, "bash", true, "ok")
	if got := <-rc.updates; got != "[approval bash: ok (approved)]" {
		t.Fatalf("approval update = %q", got)
	}

	// Stubs & session lifecycle.
	if _, err := client.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{
		ValueId: &acp.SetSessionConfigOptionValueId{
			SessionId: cheapSess.SessionId,
			ConfigId:  "level",
			Value:     "cheap",
		},
	}); err != nil {
		t.Fatalf("SetSessionConfigOption() error = %v", err)
	}
	if _, err := client.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: cheapSess.SessionId}); err != nil {
		t.Fatalf("SetSessionMode() error = %v", err)
	}
	if _, err := client.ResumeSession(ctx, acp.ResumeSessionRequest{SessionId: cheapSess.SessionId, Cwd: "/"}); err != nil {
		t.Fatalf("ResumeSession() error = %v", err)
	}
	if _, err := client.ListSessions(ctx, acp.ListSessionsRequest{}); err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}
	if _, err := client.CloseSession(ctx, acp.CloseSessionRequest{SessionId: cheapSess.SessionId}); err != nil {
		t.Fatalf("CloseSession() error = %v", err)
	}
	if _, err := client.DeleteSession(ctx, acp.DeleteSessionRequest{SessionId: cheapSess.SessionId}); err != nil {
		t.Fatalf("DeleteSession() error = %v", err)
	}
	if _, err := client.Prompt(ctx, acp.PromptRequest{
		SessionId: cheapSess.SessionId,
		Prompt:    []acp.ContentBlock{acp.TextBlock("after-close")},
	}); err == nil {
		t.Fatal("Prompt(closed session) expected error")
	}
	if err := client.Cancel(ctx, acp.CancelNotification{SessionId: "missing"}); err != nil {
		t.Fatalf("Cancel(missing) error = %v", err)
	}

	// Default prompt without VoiceChannel returns error.
	noVch := acpserver.New(acpserver.Config{EngineName: "native", Log: slog.New(slog.DiscardHandler)})
	sConn, cConn := net.Pipe()
	go func() {
		if err := noVch.ServeConn(ctx, sConn); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()
	defer func() {
		if err := cConn.Close(); err != nil {
			t.Error(err)
		}
	}()
	c2 := acp.NewClientSideConnection(&testClient{}, cConn, cConn)
	if _, err := c2.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		t.Fatal(err)
	}
	s2, err := c2.NewSession(ctx, acp.NewSessionRequest{Cwd: "/", McpServers: []acp.McpServer{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c2.Prompt(ctx, acp.PromptRequest{
		SessionId: s2.SessionId,
		Prompt:    []acp.ContentBlock{acp.TextBlock("hi")},
	}); err == nil {
		t.Fatal("Prompt without VoiceChannel expected error")
	}
}

func TestACPServerRestartUniqueOrigins(t *testing.T) {
	t.Parallel()
	j := journaltest.New()
	id := identitytest.New()
	if err := id.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	vch := voice.New(slog.New(slog.DiscardHandler))
	ag, err := agent.New(agent.Parts{
		Log:        slog.New(slog.DiscardHandler),
		Engine:     enginetest.New(enginetest.Answer("default-ok")),
		EngineName: "native",
		Gate:       approval.NewGate(toolstest.New()),
		Tools: func(s tools.Source) tools.Provider {
			return tools.ProviderFunc(func(ctx context.Context) ([]tools.Tool, error) { return s.List(ctx) })
		},
		Journal:        j,
		Identity:       id,
		Fits:           func(engine.Request) bool { return true },
		KeepTurns:      2,
		Version:        agent.Version{Name: "1.0.0", Notes: func(string) ([]agent.Note, error) { return nil, nil }},
		DefaultChannel: "telegram",
		Channels:       []channel.Channel{channeltest.New("telegram"), vch},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ag.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	cheapEng := enginetest.New(enginetest.Answer("ок"))
	for range 2 {
		srv := acpserver.New(acpserver.Config{
			EngineName:   "native",
			CheapEngine:  cheapEng,
			Snapshot:     ag.Snapshot,
			CommitTalk:   ag.CommitTalk,
			VoiceChannel: vch,
			Log:          slog.New(slog.DiscardHandler),
		})
		sConn, cConn := net.Pipe()
		ctx, cancel := context.WithCancel(t.Context())
		go func() {
			if err := srv.ServeConn(ctx, sConn); err != nil && !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		}()
		c := acp.NewClientSideConnection(&testClient{}, cConn, cConn)
		if _, err := c.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
			t.Fatal(err)
		}
		meta, err := json.Marshal(map[string]any{"level": "cheap", "node": "server"})
		if err != nil {
			t.Fatal(err)
		}
		sess, err := c.NewSession(ctx, acp.NewSessionRequest{Cwd: "/", McpServers: []acp.McpServer{}, Meta: acp.Meta{"duq": meta}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Prompt(ctx, acp.PromptRequest{SessionId: sess.SessionId, Prompt: []acp.ContentBlock{acp.TextBlock("привет")}}); err != nil {
			t.Fatal(err)
		}
		cancel()
		if err := cConn.Close(); err != nil {
			t.Error(err)
		}
	}

	events, err := j.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 10 {
		t.Fatalf("len(events) = %d, want 10 across two server boots", len(events))
	}
	if events[0].Origin == events[5].Origin {
		t.Fatalf("duplicate Origin %q across server boots", events[0].Origin)
	}
}

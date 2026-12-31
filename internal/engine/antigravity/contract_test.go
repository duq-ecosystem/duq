package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/coder/acp-go-sdk"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
)

// prompted is a prompt with the text, answered once on answer, which has room for it.
type prompted struct {
	text   string
	answer chan prompting
}

// prompting is the answer of a prompt.
type prompting struct {
	resp acp.PromptResponse
	err  error
}

// converse answers a prompt with the script, or gives it to the script being played, which it joins. The context of a
// prompt is not heard: the library's side of an agent ends it at the next prompt of the session, as the runtime does not.
func (a *acpAgent) converse(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	p := prompted{text: req.Prompt[0].Text.Text, answer: make(chan prompting, 1)}
	a.mu.Lock()
	running := a.running
	if running == nil {
		// The script outlives the first prompt, which a later one replaces, and ends with the connection.
		playing, stop := context.WithCancel(context.WithoutCancel(ctx))
		play := &playback{agent: a, session: req.SessionId, open: p, later: make(chan prompted), done: make(chan struct{})}
		a.running = play
		a.playing.Go(func() { play.play(playing) })
		a.playing.Go(func() {
			defer stop()
			select {
			case <-a.conn.Done():
			case <-play.done:
			}
		})
	}
	a.mu.Unlock()
	if running != nil {
		select {
		case running.later <- p:
		case <-running.done:
			return acp.PromptResponse{}, errors.New("the prompt came after the script")
		}
	}
	got := <-p.answer
	return got.resp, got.err
}

// playback is one play of the script.
type playback struct {
	agent   *acpAgent
	session acp.SessionId
	// open is the prompt the runtime works on, and later gives those that replace it.
	open  prompted
	later chan prompted
	// sum holds the counts of the model calls since the runtime last began to count.
	sum acp.Usage
	// done is closed when the script has been played.
	done chan struct{}
}

// play plays the script as the runtime does and answers the last prompt with the counts of the model calls added
// together, unless the script has none.
func (p *playback) play(ctx context.Context) {
	defer close(p.done)
	p.sum = acp.Usage{CachedReadTokens: acp.Ptr[int64](0)}
	var err error
	for i := 0; err == nil && i < len(p.agent.script.Calls); i++ {
		err = p.call(ctx, i)
	}
	p.agent.mu.Lock()
	p.agent.running = nil
	p.agent.mu.Unlock()
	p.open.answer <- prompting{p.ended(true), err}
}

// ended returns the answer of a prompt, with the counts when counted is set and the script has them.
func (p *playback) ended(counted bool) acp.PromptResponse {
	resp := acp.PromptResponse{StopReason: acp.StopReasonEndTurn}
	if counted && !p.agent.script.NoUsage {
		sum := p.sum
		if p.sum.CachedReadTokens != nil {
			sum.CachedReadTokens = acp.Ptr(*p.sum.CachedReadTokens)
		}
		if p.sum.CachedWriteTokens != nil {
			sum.CachedWriteTokens = acp.Ptr(*p.sum.CachedWriteTokens)
		}
		if p.sum.ThoughtTokens != nil {
			sum.ThoughtTokens = acp.Ptr(*p.sum.ThoughtTokens)
		}
		resp.Usage = &sum
	}
	return resp
}

// call plays the model call i: its thought and message chunks, then a usage update that holds, under
// _meta.antigravity.turnUsage, the counts so far, and for each of its tools a permission request of the tool's name
// behind mcp_duq_, then, when it is allowed, the call through the server of the session request. The messages the next
// call reads come, as in the recordings, before the usage update of a call without a tool, and during the tool of
// another.
func (p *playback) call(ctx context.Context, i int) error {
	call := p.agent.script.Calls[i]
	if call.Reasoning != "" {
		if err := p.update(ctx, acp.UpdateAgentThoughtText(call.Reasoning)); err != nil {
			return err
		}
	}
	if call.Text != "" {
		if err := p.update(ctx, acp.UpdateAgentMessageText(call.Text)); err != nil {
			return err
		}
	}
	if len(call.Tools) == 0 {
		if err := p.joined(ctx, i+1, false); err != nil {
			return err
		}
	}
	if err := p.count(ctx, call.Usage); err != nil {
		return err
	}
	if err := p.callTools(ctx, call.Tools); err != nil {
		return err
	}
	if len(call.Tools) > 0 {
		return p.joined(ctx, i+1, true)
	}
	return nil
}

func (p *playback) callTools(ctx context.Context, tools []enginetest.ToolCall) error {
	errs := make([]error, len(tools))
	var wg sync.WaitGroup
	for i, tc := range tools {
		allowed, err := p.agent.ask(ctx, p.session, "mcp_duq_"+tc.Name)
		if err != nil {
			wg.Wait()
			return err
		}
		if !allowed {
			continue
		}
		wg.Add(1)
		go func(i int, tc enginetest.ToolCall) {
			defer wg.Done()
			errs[i] = p.agent.callTool(ctx, tc.Name, tc.Arguments)
		}(i, tc)
	}
	wg.Wait()
	return errors.Join(errs...)
}

// update sends the update.
func (p *playback) update(ctx context.Context, u acp.SessionUpdate) error {
	return p.agent.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: p.session, Update: u})
}

// count adds the counts of a model call and reports the sum, unless the script has none.
func (p *playback) count(ctx context.Context, u dialog.Usage) error {
	if p.agent.script.NoUsage {
		return nil
	}
	p.sum.InputTokens += u.InputTokens - u.CacheReadInputTokens - u.CacheCreationInputTokens
	p.sum.OutputTokens += u.OutputTokens
	*p.sum.CachedReadTokens += u.CacheReadInputTokens
	if u.CacheCreationInputTokens != 0 {
		if p.sum.CachedWriteTokens == nil {
			p.sum.CachedWriteTokens = acp.Ptr[int64](0)
		}
		*p.sum.CachedWriteTokens += u.CacheCreationInputTokens
	}
	if u.ReasoningOutputTokens != 0 {
		if p.sum.ThoughtTokens == nil {
			p.sum.ThoughtTokens = acp.Ptr[int64](0)
		}
		*p.sum.ThoughtTokens += u.ReasoningOutputTokens
	}
	meta, err := acp.NewMeta(map[string]any{"antigravity": map[string]acp.Usage{"turnUsage": p.sum}})
	if err != nil {
		return err
	}
	return p.update(ctx, acp.SessionUpdate{UsageUpdate: &acp.SessionUsageUpdate{Meta: meta}})
}

// joined takes the prompts of the messages the model call i reads. Each replaces the open one, which the runtime
// answers at once: during a tool with the counts so far, after which it counts anew, and during a text without any.
func (p *playback) joined(ctx context.Context, i int, tool bool) error {
	if i == len(p.agent.script.Calls) {
		return nil
	}
	for _, want := range p.agent.script.Calls[i].Joined {
		select {
		case next := <-p.later:
			if next.text != want {
				return fmt.Errorf("the runtime was given the message %q during the prompt; want %q", next.text, want)
			}
			p.open.answer <- prompting{resp: p.ended(tool)}
			p.open = next
			if tool {
				p.sum = acp.Usage{CachedReadTokens: acp.Ptr[int64](0)}
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// ask asks the adapter's permission for a call of the tool named name, and reports whether it was allowed.
func (a *acpAgent) ask(ctx context.Context, session acp.SessionId, name string) (bool, error) {
	resp, err := a.conn.RequestPermission(ctx, acp.RequestPermissionRequest{
		SessionId: session,
		ToolCall:  acp.ToolCallUpdate{ToolCallId: "t1", Name: acp.PatchSet(name)},
		Options: []acp.PermissionOption{
			{OptionId: "allow", Name: "Allow", Kind: acp.PermissionOptionKindAllowOnce},
			{OptionId: "deny", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
		},
	})
	if err != nil {
		return false, err
	}
	a.mu.Lock()
	a.answers = append(a.answers, string(resp.Outcome.Selected.OptionId))
	a.mu.Unlock()
	return resp.Outcome.Selected.OptionId == "allow", nil
}

// callTool calls the tool named name with the arguments through Duq's server as the last session request names it.
func (a *acpAgent) callTool(ctx context.Context, name string, arguments json.RawMessage) error {
	a.mu.Lock()
	servers := a.servers[len(a.servers)-1]
	a.mu.Unlock()
	if len(servers) != 1 || servers[0].Http == nil || len(servers[0].Http.Headers) != 1 {
		return errors.New("the session request names no server of Duq")
	}
	server := servers[0].Http
	session, err := a.bridge.Connect(ctx, server.Url, server.Headers[0].Value)
	if err != nil {
		return err
	}
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	return errors.Join(err, session.Close())
}

// Pipeline: Every implementation of the engine port passes the one suite.
// Pipeline: The Antigravity engine does not join the text around a tool call.
func TestTheAntigravityEngineKeepsTheContract(t *testing.T) {
	t.Parallel()
	enginetest.Contract(t, func(t *testing.T, script enginetest.Script) engine.Engine {
		t.Helper()
		e, _ := served(t, &acpAgent{script: &script})
		return e
	})
}

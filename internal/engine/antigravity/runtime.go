package antigravity

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/coder/acp-go-sdk"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/engine/mcpbridge"
	"github.com/duq-ecosystem/duq/internal/engine/process"
	"github.com/duq-ecosystem/duq/internal/engine/step"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// runtime is one process of the runtime and the connection to it.
type runtime struct {
	cfg    adapter.Config
	system string
	// offer is the offer of the tools when the process started.
	offer mcpbridge.Offer
	proc  *process.Process
	conn  *acp.ClientSideConnection
	// steered is whether the runtime takes a prompt into a running one.
	steered bool
	// sessions holds the sessions this process has created or loaded.
	sessions map[string]bool

	mu sync.Mutex
	// call is the running call. An update outside it, such as the history the runtime replays while it loads a
	// session, is dropped.
	call *call
}

// call is one step: a prompt, with the later prompts of steered tool images and messages that join it. What the runtime
// sends during it goes to written.
type call struct {
	session acp.SessionId
	written *step.Written
	// work receives once whenever the runtime works on the prompt of the call: only after that is another message sent
	// into the running prompt.
	work    chan struct{}
	steered chan steerReq
	done    chan struct{}
	// lastChunk is the text of the latest message chunk. When the runtime's model request fails, the runtime says so in
	// one message chunk that begins with failureMark, and ends the prompt without usage.
	lastChunk string
	// counted are the usages the runtime reported after each model call: that of the model calls so far, added together.
	counted []dialog.Usage
	// replaced are the usages the runtime answered the prompts with that a later one replaced: after each of them it
	// counts the model calls anew, and after an answer without a usage it goes on counting.
	replaced []dialog.Usage
	// replacedCountedLen is len(counted) at the moment the latest replaced prompt was recorded.
	replacedCountedLen int
	// ended is set once a model call has ended, until the next one writes or a tool is asked for.
	ended bool
	// unread is the error of a usage update the counts could not be read from: the library only logs the error of an
	// update, so the call keeps it and the answer fails with it.
	unread error
	// forbidTools rejects every permission request while historical prefix chunks seed a cold session.
	forbidTools bool
}

type steerReq struct {
	blocks []acp.ContentBlock
	ack    chan bool
}

type imageSteerer struct {
	mu sync.Mutex
	rt *runtime
	c  *call
}

func (s *imageSteerer) bind(rt *runtime, c *call) {
	s.mu.Lock()
	s.rt, s.c = rt, c
	s.mu.Unlock()
}

func (s *imageSteerer) steer(ctx context.Context, tool string, blobs []tools.Blob) bool {
	s.mu.Lock()
	rt, c := s.rt, s.c
	s.mu.Unlock()
	if rt == nil || c == nil || !rt.steered {
		return false
	}
	return c.steerImages(ctx, tool, blobs)
}

// failureMark begins, after its white space, the message chunk in which the runtime says its model request failed.
const failureMark = "⚠"

// errNoTurnUsage is the outcome of a prompt in which a usage update of the runtime named no counts of its model calls.
var errNoTurnUsage = errors.New("the Antigravity CLI reported a usage update without its turn usage.")

// Process returns the runtime's process.
func (rt *runtime) Process() *process.Process { return rt.proc }

// start starts the process with the agent file of system already written, and initializes the connection. The
// process outlives ctx: it stops with the engine's Stop or Close.
func (e *Engine) start(ctx context.Context, system string, offer mcpbridge.Offer) (*runtime, error) {
	cfg := e.Config
	cmd := command(context.WithoutCancel(ctx), cfg,
		"acp", "--cli_dir_name="+settingsDir, "--agent", agentName(cfg.Slot), "--include-default-customizations=false")
	proc, err := e.Start(cmd, cfg.Log)
	if err != nil {
		return nil, err
	}
	rt := &runtime{cfg: cfg, system: system, offer: offer, proc: proc, sessions: map[string]bool{}}
	rt.conn = acp.NewClientSideConnection(rt, proc.Stdin, proc.Stdout)
	rt.conn.SetLogger(cfg.Log)
	initialized, err := rt.conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber})
	if err != nil {
		return nil, errors.Join(rt.cause(err), proc.Stop())
	}
	rt.steered = initialized.AgentInfo != nil && steered(initialized.AgentInfo.Version)
	return rt, nil
}

// steered reports whether the runtime of the version takes a prompt into a running one, as it does from 1.5.31 on; it
// declares no capability for it. A version that is not three numbers is not known to.
func steered(version string) bool {
	var major, minor, patch int
	if _, err := fmt.Sscanf(version, "%d.%d.%d", &major, &minor, &patch); err != nil {
		return false
	}
	return slices.Compare([]int{major, minor, patch}, []int{1, 5, 31}) >= 0
}

// serves reports whether the process was started for the system text, the MCP bridge's address and the tools of
// offer, each with its name, description and input schema, so that it is kept for a call of them.
func (rt *runtime) serves(system string, offer mcpbridge.Offer) bool {
	return rt.system == system && rt.offer.URL == offer.URL && slices.EqualFunc(rt.offer.Tools, offer.Tools, func(a, b tools.Tool) bool {
		return a.Name == b.Name && a.Description == b.Description && bytes.Equal(a.InputSchema, b.InputSchema)
	})
}

// cause turns an error of the connection into the error of the call: an error after the process exited says so, with
// its exit status when it has one, and an error the runtime answered carries its text.
func (rt *runtime) cause(err error) error {
	select {
	case <-rt.conn.Done():
		if exited := errors.Join(rt.proc.Kill(), rt.proc.Err()); exited != nil {
			return fmt.Errorf("the engine exited: %w", exited)
		}
		return errors.New("the engine exited")
	default:
	}
	var reqErr *acp.RequestError
	if errors.As(err, &reqErr) {
		if len(reqErr.Data) > 0 {
			return fmt.Errorf("%s: %s", reqErr.Message, reqErr.Data)
		}
		return errors.New(reqErr.Message)
	}
	return err
}

// hasCode reports whether err is an answer of the runtime with the JSON-RPC error code.
func hasCode(err error, code int) bool {
	var reqErr *acp.RequestError
	return errors.As(err, &reqErr) && reqErr.Code == code
}

// mcpServers returns the MCP servers of a session request: Duq's at mcpURL, which the runtime presents authorization
// to, or none without an address.
func mcpServers(mcpURL, authorization string) []acp.McpServer {
	if mcpURL == "" {
		return []acp.McpServer{}
	}
	return []acp.McpServer{{
		Http: &acp.McpServerHttpInline{
			Name:    mcpbridge.ServerName,
			Type:    "http",
			Url:     mcpURL,
			Headers: []acp.HttpHeader{{Name: "Authorization", Value: authorization}},
		},
	}}
}

// sessionMeta returns the _meta of a session request: with Duq's MCP server at mcpURL, it asks the runtime to give
// the model the server's tools whole, each with its description and schema, rather than their names only.
func sessionMeta(mcpURL string) (acp.Meta, error) {
	meta := acp.Meta{}
	if mcpURL == "" {
		return meta, nil
	}
	if err := meta.Set("antigravity", map[string][]string{"eagerMcpServers": {mcpbridge.ServerName}}); err != nil {
		return nil, err
	}
	return meta, nil
}

// open returns the session to prompt in and whether it is fresh, that is, holds none of the earlier messages: the
// named session when this process has it or can load it, otherwise a new one.
func (rt *runtime) open(ctx context.Context, session string) (string, bool, error) {
	if session != "" && rt.sessions[session] {
		return session, false, nil
	}
	servers := mcpServers(rt.offer.URL, rt.offer.Authorization)
	meta, err := sessionMeta(rt.offer.URL)
	if err != nil {
		return "", false, err
	}
	if session != "" {
		_, err = rt.conn.LoadSession(ctx, acp.LoadSessionRequest{
			Meta:       meta,
			SessionId:  acp.SessionId(session),
			Cwd:        rt.cfg.Place.Dir,
			McpServers: servers,
		})
		switch {
		case err == nil:
			return session, false, rt.setModel(ctx, session)
		case !hasCode(err, sessionNotFound):
			return "", false, err
		}
	}
	resp, err := rt.conn.NewSession(ctx, acp.NewSessionRequest{Meta: meta, Cwd: rt.cfg.Place.Dir, McpServers: servers})
	if err != nil {
		return "", false, err
	}
	return string(resp.SessionId), true, rt.setModel(ctx, string(resp.SessionId))
}

// setModel sets the model of a session the process has just opened and records the session as open.
func (rt *runtime) setModel(ctx context.Context, session string) error {
	if _, err := rt.conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: acp.SessionId(session),
		ConfigId:  "model",
		Value:     acp.SessionConfigValueId(rt.cfg.Model),
	}}); err != nil {
		return err
	}
	rt.sessions[session] = true
	return nil
}

// newCall returns a call in the session that gives written what the model writes.
func newCall(session string, written *step.Written) *call {
	return &call{
		session: acp.SessionId(session),
		written: written,
		work:    make(chan struct{}, 1),
		steered: make(chan steerReq),
		done:    make(chan struct{}),
	}
}

func (c *call) steerImages(ctx context.Context, tool string, blobs []tools.Blob) bool {
	req := steerReq{blocks: toolImageBlocks(tool, blobs), ack: make(chan bool, 1)}
	select {
	case c.steered <- req:
	case <-c.done:
		return false
	case <-ctx.Done():
		return false
	}
	select {
	case ok := <-req.ack:
		return ok
	case <-c.done:
		return false
	case <-ctx.Done():
		return false
	}
}

func toolImageBlocks(tool string, blobs []tools.Blob) []acp.ContentBlock {
	blocks := make([]acp.ContentBlock, 0, 2*len(blobs))
	for _, b := range blobs {
		blocks = append(blocks,
			acp.TextBlock(fmt.Sprintf("[tool image from %s]", tool)),
			acp.ImageBlock(base64.StdEncoding.EncodeToString(b.Data), b.MimeType),
		)
	}
	return blocks
}

func mediaBlobs(req engine.Request) []dialog.Part {
	messages := req.Messages
	tail := len(messages)
	for tail > 0 && messages[tail-1].Role != dialog.Assistant {
		tail--
	}
	var blobs []dialog.Part
	for _, m := range messages[tail:] {
		for _, p := range m.Parts {
			if p.IsImage() || p.IsPDF() || p.IsAudio() || p.IsVideo() {
				blobs = append(blobs, p)
			}
		}
	}
	return blobs
}

// promptBlocks builds ACP content blocks for prompt text and native binary blobs.
func promptBlocks(text string, blobs []dialog.Part) []acp.ContentBlock {
	blocks := make([]acp.ContentBlock, 0, len(blobs)+1)
	if text != "" || len(blobs) == 0 {
		blocks = append(blocks, acp.TextBlock(text))
	}
	for _, b := range blobs {
		switch {
		case b.IsImage():
			blocks = append(blocks, acp.ImageBlock(base64.StdEncoding.EncodeToString(b.Data), b.MimeType))
		case b.IsPDF() || b.IsAudio() || b.IsVideo():
			blocks = append(blocks, resourceBlobBlock(b))
		}
	}
	return blocks
}

func resourceBlobBlock(b dialog.Part) acp.ContentBlock {
	name := b.Name
	if name == "" {
		name = "attachment"
		if b.IsPDF() {
			name = "document.pdf"
		}
	}
	mimeType := b.MimeType
	if mimeType == "" && b.IsPDF() {
		mimeType = "application/pdf"
	}
	return acp.ResourceBlock(acp.EmbeddedResourceResource{
		BlobResourceContents: &acp.BlobResourceContents{
			Uri:      "attachment://" + name,
			MimeType: &mimeType,
			Blob:     base64.StdEncoding.EncodeToString(b.Data),
		},
	})
}

// messageBlocks builds ACP content blocks for one joining dialog.Message.
func messageBlocks(m dialog.Message) []acp.ContentBlock {
	var texts []string
	if t := m.Text(); t != "" {
		texts = append(texts, t)
	}
	var blobs []dialog.Part
	for _, p := range m.Parts {
		if p.Type != dialog.Blob {
			continue
		}
		if p.IsImage() || p.IsPDF() || p.IsAudio() || p.IsVideo() {
			blobs = append(blobs, p)
		} else {
			texts = append(texts, p.InlineText())
		}
	}
	return promptBlocks(strings.Join(texts, "\n\n"), blobs)
}

// seedHistoryChunks streams historical prefix chunks into a fresh session with tools disabled before the active prompt
// and returns the accumulated usage reported across those seeding prompts.
func (rt *runtime) seedHistoryChunks(ctx context.Context, session string, chunks []string) (dialog.Usage, error) {
	total := dialog.Usage{UsageState: dialog.UsageUnavailable}
	for _, chunk := range chunks {
		c := newCall(session, step.NewWritten(nil))
		c.forbidTools = true
		ans, err := rt.prompt(ctx, c, promptBlocks(chunk, nil), nil)
		total = total.Add(ans.Usage)
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// prompt has the runtime answer the blocks in the call, with the messages of joining as later prompts, and returns the
// answer; an error of the connection says what caused it and preserves any usage already reported during the call.
func (rt *runtime) prompt(ctx context.Context, c *call, blocks []acp.ContentBlock, joining <-chan dialog.Message) (process.Answer, error) {
	rt.mu.Lock()
	rt.call = c
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.call = nil
		rt.mu.Unlock()
	}()
	if !rt.steered {
		joining = nil
	}
	resp, joined, err := rt.converse(ctx, c, blocks, joining)
	if err != nil {
		rt.mu.Lock()
		spent := c.total(nil)
		rt.mu.Unlock()
		return process.Answer{Usage: spent}, rt.cause(err)
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return c.answer(resp, joined)
}

// answered is what the runtime answered the n-th prompt of a call, counted from zero, with.
type answered struct {
	n    int
	resp acp.PromptResponse
	err  error
}

// converse sends blocks into the session of the call, and each steered tool image or message of joining as one more
// prompt while the one before it is open: the runtime then answers the one before and goes on with the work, so that
// the answer of the last prompt ends the call. It returns that answer and how many messages of joining the runtime
// took. Each follow-up prompt is sent once the runtime works on the open prompt. A later joining prompt that fails
// without replacing the open one was not taken: no more are sent, and the call ends with the open one. When the call
// ends with a prompt still unanswered, that prompt is cancelled.
func (rt *runtime) converse(ctx context.Context, c *call, blocks []acp.ContentBlock, joining <-chan dialog.Message) (acp.PromptResponse, int, error) {
	defer close(c.done)
	ctx, cancel := context.WithCancel(ctx)
	var sending sync.WaitGroup
	defer sending.Wait()
	defer cancel()
	answers := make(chan answered, 2)
	send := func(n int, prompt []acp.ContentBlock) {
		sending.Go(func() {
			resp, err := rt.conn.Prompt(ctx, acp.PromptRequest{SessionId: c.session, Prompt: prompt})
			answers <- answered{n, resp, err}
		})
	}
	send(0, blocks)
	var p prompts
	defer p.replyAck(false)
	var in nextInput
	var work <-chan struct{} = c.work
	for {
		select {
		case <-work:
			if p.prev != nil {
				rt.replacedAt(c, p.prev.resp.Usage, p.prevCountedLen)
				p.prev = nil
			}
			work = nil
			in.arm(c, rt, joining)
		case sr := <-in.steered:
			in.disarm()
			p.beginSteer(sr.ack)
			send(p.open+1, sr.blocks)
		case m, more := <-in.joining:
			if !more {
				joining, in.joining = nil, nil
				continue
			}
			in.disarm()
			p.beginJoin()
			send(p.open+1, messageBlocks(m))
		case a := <-answers:
			last, joined, done := rt.stepAnswer(c, &p, a, joining, &work, &in)
			if done {
				return last.resp, joined, last.err
			}
		}
	}
}

type nextInput struct {
	steered <-chan steerReq
	joining <-chan dialog.Message
}

func (in *nextInput) arm(c *call, rt *runtime, joining <-chan dialog.Message) {
	if rt.steered {
		in.steered = c.steered
	}
	in.joining = joining
}

func (in *nextInput) disarm() {
	in.steered, in.joining = nil, nil
}

// prompts is where a call stands: the number of the prompt the runtime works on, how many joining messages were taken
// up through it, whether the one after it is sent and not yet answered, an optional ack for a steered tool image, an
// answer of that later one read before the answer of the open one, and the answer of the prompt before open while open
// has not yet worked.
type prompts struct {
	open           int
	joined         int
	laterJoined    int
	prevJoined     int
	later          bool
	ack            chan<- bool
	early          *answered
	prev           *answered
	prevCountedLen int
}

func (p *prompts) beginSteer(ack chan<- bool) {
	p.later = true
	p.laterJoined = p.joined
	p.ack = ack
}

func (p *prompts) beginJoin() {
	p.later = true
	p.laterJoined = p.joined + 1
	p.ack = nil
}

func (p *prompts) replyAck(ok bool) {
	if p.ack != nil {
		p.ack <- ok
		p.ack = nil
	}
}

// stepAnswer records the answer a of a prompt and reports the answer that ends the call, how many joining messages
// were taken, and whether the call is done.
func (rt *runtime) stepAnswer(
	c *call, p *prompts, a answered, joining <-chan dialog.Message, work *<-chan struct{}, in *nextInput,
) (answered, int, bool) {
	if a.n != p.open {
		if a.err != nil {
			wasSteer := p.ack != nil
			p.replyAck(false)
			p.later = false
			if wasSteer && !rt.ended(c) {
				in.arm(c, rt, joining)
			}
		} else {
			p.replyAck(true)
			p.early = &a
		}
		return answered{}, 0, false
	}
	if p.later {
		return rt.openAnswered(c, p, a, joining, work, in)
	}
	if a.err != nil && p.prev != nil && rt.alive() {
		return *p.prev, p.prevJoined, true
	}
	if a.err == nil && p.prev != nil {
		rt.replacedAt(c, p.prev.resp.Usage, p.prevCountedLen)
	}
	return a, p.joined, true
}

// alive reports whether the connection to the runtime is still open.
func (rt *runtime) alive() bool {
	select {
	case <-rt.conn.Done():
		return false
	default:
		return true
	}
}

// ended reports whether the last model call of c ended without starting another or asking for a tool.
func (rt *runtime) ended(c *call) bool {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return c.ended
}

// openAnswered handles the answer of p.open while a later prompt p.open+1 is already sent.
func (rt *runtime) openAnswered(
	c *call, p *prompts, a answered, joining <-chan dialog.Message, work *<-chan struct{}, in *nextInput,
) (answered, int, bool) {
	if a.err != nil {
		p.replyAck(false)
		return a, 0, true
	}
	p.replyAck(true)
	if p.early != nil {
		rt.replacedAt(c, a.resp.Usage, rt.countedLen(c))
		return *p.early, p.laterJoined, true
	}
	p.open, p.later = p.open+1, false
	p.prevJoined, p.joined = p.joined, p.laterJoined
	if !rt.ended(c) {
		rt.replacedAt(c, a.resp.Usage, rt.countedLen(c))
		in.arm(c, rt, joining)
		return answered{}, 0, false
	}
	clearWork(c.work)
	p.prev = &a
	p.prevCountedLen = rt.countedLen(c)
	*work = c.work
	return answered{}, 0, false
}

// clearWork drops any pending work signal from ch so it fires only on later work.
func clearWork(ch <-chan struct{}) {
	select {
	case <-ch:
	default:
	}
}

func (rt *runtime) countedLen(c *call) int {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return len(c.counted)
}

// replacedAt records the usage, nil for none, with which the runtime answered a prompt of the call that a later one
// replaced, along with the len(c.counted) boundary when that prompt ended; that answer ends nothing, whatever its stop
// reason.
func (rt *runtime) replacedAt(c *call, reported *acp.Usage, countedLen int) {
	if reported == nil {
		return
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	c.replaced = append(c.replaced, usage(reported))
	c.replacedCountedLen = countedLen
}

// answer returns the answer of the call that the runtime ended with resp, joined messages after its first prompt.
// Usage accumulates every replaced prompt whose counter reset plus the final prompt's cumulative usage (without
// subtracting earlier model calls in the step). Errors preserve any usage already reported in the step.
func (c *call) answer(resp acp.PromptResponse, joined int) (process.Answer, error) {
	spent := c.total(resp.Usage)
	switch {
	case resp.StopReason == acp.StopReasonMaxTokens:
		return process.Answer{Usage: spent}, engine.ErrCutOff
	case resp.StopReason == acp.StopReasonRefusal:
		return process.Answer{Usage: spent}, engine.ErrRefused
	case resp.Usage == nil && strings.HasPrefix(strings.TrimSpace(c.lastChunk), failureMark):
		return process.Answer{Usage: spent}, fmt.Errorf("%w The Antigravity CLI said: %s", engine.ErrNoUsage, strings.TrimSpace(c.lastChunk))
	case resp.Usage == nil:
		return process.Answer{Usage: spent}, engine.ErrNoUsage
	case c.unread != nil:
		return process.Answer{Usage: spent}, c.unread
	}
	return process.Answer{Joined: joined, Usage: spent}, nil
}

// total sums all replaced prompts whose counters reset plus final (when non-nil) or the latest unflushed turnUsage
// snapshot (when final is nil, e.g. on a late failure). Returns dialog.UsageUnavailable when no usage was reported.
func (c *call) total(final *acp.Usage) dialog.Usage {
	sum := dialog.Usage{UsageState: dialog.UsageUnavailable}
	for _, r := range c.replaced {
		sum = sum.Add(r)
	}
	if final != nil {
		sum = sum.Add(usage(final))
	} else if u, ok := c.unflushedCounted(); ok {
		sum = sum.Add(u)
	}
	return sum
}

// unflushedCounted returns the latest turnUsage snapshot recorded after c.replacedCountedLen, so a failed final prompt
// still preserves tokens from completed model calls without double-counting replaced prompts.
func (c *call) unflushedCounted() (dialog.Usage, bool) {
	if len(c.counted) <= c.replacedCountedLen {
		return dialog.Usage{}, false
	}
	return c.counted[len(c.counted)-1], true
}

// usage returns the usage the runtime reports: its input tokens leave out what it read from and wrote to its cache, so
// InputTokens is the three together; ThoughtTokens is a subset of OutputTokens and is never added to it again.
func usage(u *acp.Usage) dialog.Usage {
	if u == nil {
		return dialog.Usage{UsageState: dialog.UsageUnavailable}
	}
	got := dialog.Usage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens}
	if u.CachedReadTokens != nil {
		got.CacheReadInputTokens = *u.CachedReadTokens
	}
	if u.CachedWriteTokens != nil {
		got.CacheCreationInputTokens = *u.CachedWriteTokens
	}
	if u.ThoughtTokens != nil {
		got.ReasoningOutputTokens = *u.ThoughtTokens
	}
	got.InputTokens += got.CacheReadInputTokens + got.CacheCreationInputTokens
	return got
}

// SessionUpdate gives the call what the thought and text chunks of the running prompt write and the usage the runtime
// reports after each of its model calls, under _meta.antigravity.turnUsage of a usage update; every other update is
// dropped.
func (rt *runtime) SessionUpdate(_ context.Context, params acp.SessionNotification) error {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	c := rt.call
	if c == nil || c.session != params.SessionId {
		return nil
	}
	u := params.Update
	switch {
	case u.AgentThoughtChunk != nil && u.AgentThoughtChunk.Content.Text != nil:
		c.goesOn()
		c.written.Reasoning(u.AgentThoughtChunk.Content.Text.Text)
	case u.AgentMessageChunk != nil && u.AgentMessageChunk.Content.Text != nil:
		c.goesOn()
		c.lastChunk = u.AgentMessageChunk.Content.Text.Text
		c.written.Text(c.lastChunk)
	case u.UsageUpdate != nil && u.UsageUpdate.Meta["antigravity"] != nil:
		var reported struct {
			TurnUsage *acp.Usage `json:"turnUsage"`
		}
		if c.unread = u.UsageUpdate.Meta.Get("antigravity", &reported); c.unread == nil && reported.TurnUsage == nil {
			c.unread = errNoTurnUsage
		}
		if c.unread != nil {
			return c.unread
		}
		c.works()
		c.counted, c.ended = append(c.counted, usage(reported.TurnUsage)), true
	}
	return nil
}

// works signals that the runtime has worked on the running prompt of c.
func (c *call) works() {
	select {
	case c.work <- struct{}{}:
	default:
	}
}

// goesOn records that the model writes: when its call before ended without asking for a tool, that was an answer, and
// it goes on because of a message that joined the step.
func (c *call) goesOn() {
	c.works()
	if c.ended {
		c.ended = false
		c.written.Answered()
	}
}

// RequestPermission allows only offered tools originating from Duq's MCP server and rejects every other tool (A-12),
// logging the name of the call it rejects. A request of the running prompt drops the text its model call wrote: the
// runtime asks for every tool call.
func (rt *runtime) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	allowed := false
	rt.mu.Lock()
	if c := rt.call; c != nil && c.session == params.SessionId {
		c.works()
		c.ended = false
		if !c.forbidTools {
			c.written.ToolCalled()
			allowed = allowsTool(rt.offer.Tools, params.ToolCall)
		}
	}
	rt.mu.Unlock()
	if allowed {
		return selectOption(params.Options, acp.PermissionOptionKindAllowOnce)
	}
	name, _ := params.ToolCall.Name.Value()
	rt.cfg.Log.Warn("tool rejected", "tool", name)
	return selectOption(params.Options, acp.PermissionOptionKindRejectOnce)
}

// allowsTool reports whether the tool call is of a tool offered by Duq's MCP server: its name is the tool's behind
// mcp_duq_, the form in which the runtime names a tool of Duq's server.
func allowsTool(offered []tools.Tool, tc acp.ToolCallUpdate) bool {
	name, _ := tc.Name.Value()
	tool, ok := strings.CutPrefix(name, "mcp_"+mcpbridge.ServerName+"_")
	return ok && slices.ContainsFunc(offered, func(t tools.Tool) bool { return t.Name == tool })
}

// selectOption answers a permission request with its option of the kind.
func selectOption(options []acp.PermissionOption, kind acp.PermissionOptionKind) (acp.RequestPermissionResponse, error) {
	for _, option := range options {
		if option.Kind == kind {
			return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(option.OptionId)}, nil
		}
	}
	return acp.RequestPermissionResponse{}, acp.NewInvalidParams(map[string]any{"error": "no option of kind " + string(kind)})
}

// errNoCapability answers the client methods this adapter declares no capability for.
var errNoCapability = errors.New("the client offers no such capability")

func (rt *runtime) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, errNoCapability
}

func (rt *runtime) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, errNoCapability
}

func (rt *runtime) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, errNoCapability
}

func (rt *runtime) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, errNoCapability
}

func (rt *runtime) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, errNoCapability
}

func (rt *runtime) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, errNoCapability
}

func (rt *runtime) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, errNoCapability
}

func (rt *runtime) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{}, errNoCapability
}

func (rt *runtime) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return errNoCapability
}

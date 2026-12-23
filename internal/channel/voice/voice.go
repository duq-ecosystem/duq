// Package voice is the internal "voice" channel adapter used by duq-voice's default ACP session (A-23, A-24).
package voice

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/adapter"
)

// Name is the channel name of the internal live-voice channel.
const Name = "voice"

type inboundReq struct {
	in   channel.Inbound
	done chan error
}

type waiter struct {
	mu    sync.Mutex
	parts []string
	done  chan error
}

// Channel routes default-session voice prompts from acpserver into agent.intake and returns completed answers.
type Channel struct {
	log     *slog.Logger
	inbox   chan inboundReq
	mu      sync.Mutex
	waiters map[string]*waiter
}

var _ channel.Channel = (*Channel)(nil)
var _ adapter.Checked = (*Channel)(nil)

// New returns a new internal voice Channel.
func New(log *slog.Logger) *Channel {
	return &Channel{
		log:     log,
		inbox:   make(chan inboundReq, 16),
		waiters: make(map[string]*waiter),
	}
}

// Adapter returns the channel adapter for the internal voice channel.
func Adapter() adapter.Adapter {
	return adapter.Adapter{
		New: func(_ func(string) (string, bool), _ string, log *slog.Logger) (adapter.Checked, error) {
			return New(log), nil
		},
	}
}

// Name returns "voice".
func (*Channel) Name() string { return Name }

// Check verifies the internal channel is ready (always nil).
func (*Channel) Check(context.Context) error { return nil }

// Link is unused for the internal voice channel.
func (*Channel) Link(context.Context, string) (string, error) { return "", nil }

// Paired is unused for the internal voice channel.
func (*Channel) Paired(context.Context, string) (channel.Peer, error) {
	return channel.Peer{}, errors.New("voice channel does not pair")
}

// Receive hands inbound voice prompts to accept until ctx is canceled.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case req := <-c.inbox:
			err := accept(ctx, req.in)
			req.done <- err
			if err != nil {
				return err
			}
		}
	}
}

// Send delivers an answer part to the waiting Ask call for address.
func (c *Channel) Send(_ context.Context, address, text string, part int) (bool, error) {
	c.mu.Lock()
	w := c.waiters[address]
	c.mu.Unlock()
	if w == nil {
		return false, nil
	}
	w.mu.Lock()
	if part == 0 {
		w.parts = nil
	}
	w.parts = append(w.parts, text)
	w.mu.Unlock()
	select {
	case w.done <- nil:
	default:
	}
	return false, nil
}

// Ask submits a prompt from duq-voice's default session into the agent's intake and waits for the delivered answer.
func (c *Channel) Ask(ctx context.Context, id, text string) (string, error) {
	w := &waiter{done: make(chan error, 1)}
	c.mu.Lock()
	c.waiters[id] = w
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiters, id)
		c.mu.Unlock()
	}()

	req := inboundReq{
		in: channel.Inbound{
			ID:      id,
			Sender:  "owner",
			Address: id,
			Text:    text,
		},
		done: make(chan error, 1),
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case c.inbox <- req:
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err := <-req.done:
		if err != nil {
			return "", err
		}
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err := <-w.done:
		if err != nil {
			return "", err
		}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.parts) == 0 {
		return "", errors.New("voice channel: empty answer")
	}
	return strings.Join(w.parts, "\n"), nil
}

// Package node implements the "node" channel for delegated voice tasks and proactive node speech.
package node

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/speech"
)

// Name is the channel name of the paired-node voice channel.
const Name = "node"

type inboundReq struct {
	in   channel.Inbound
	done chan error
}

// Channel routes delegated voice tasks into agent.intake and delivers completed answers to paired nodes via Speech.Converse.
type Channel struct {
	speech     speech.Speech
	log        *slog.Logger
	inbox      chan inboundReq
	mu         sync.Mutex
	suppressed map[string]bool
}

var (
	_ channel.Channel     = (*Channel)(nil)
	_ channel.MediaSender = (*Channel)(nil)
)

// New returns a new node Channel backed by sp for proactive node speech delivery.
func New(sp speech.Speech, log *slog.Logger) *Channel {
	return &Channel{
		speech:     sp,
		log:        log,
		inbox:      make(chan inboundReq, 16),
		suppressed: make(map[string]bool),
	}
}

// SuppressVoice suppresses proactive Speech.Converse delivery to nodeName after the user hangs up an active call.
func (c *Channel) SuppressVoice(nodeName string) {
	if c == nil || nodeName == "" {
		return
	}
	c.mu.Lock()
	c.suppressed[nodeName] = true
	c.mu.Unlock()
}

// ResumeVoice clears post-hang-up Speech.Converse suppression on nodeName when a new voice call begins.
func (c *Channel) ResumeVoice(nodeName string) {
	if c == nil || nodeName == "" {
		return
	}
	c.mu.Lock()
	delete(c.suppressed, nodeName)
	c.mu.Unlock()
}

func (c *Channel) isVoiceSuppressed(nodeName string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.suppressed[nodeName]
}

// Name returns "node".
func (*Channel) Name() string { return Name }

// Receive hands inbound delegated tasks to accept until ctx ends.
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

// Enqueue submits a delegated voice task for nodeName into Receive and waits until accept handles it.
func (c *Channel) Enqueue(ctx context.Context, id, nodeName, text string) error {
	return c.EnqueueInbound(ctx, channel.Inbound{
		ID:        id,
		Sender:    "owner",
		Address:   nodeName,
		Text:      text,
		Modality:  "voice",
		Delegated: true,
	})
}

// EnqueueInbound submits an inbound message (text, voice, or attachments) for a paired node into Receive.
func (c *Channel) EnqueueInbound(ctx context.Context, in channel.Inbound) error {
	if in.Sender == "" {
		in.Sender = "owner"
	}
	req := inboundReq{in: in, done: make(chan error, 1)}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case c.inbox <- req:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-req.done:
		return err
	}
}

// SendPhoto satisfies channel.MediaSender; HUD clients render turn media directly from ClientService.
func (*Channel) SendPhoto(context.Context, string, channel.Attachment, string) error { return nil }

// SendDocument satisfies channel.MediaSender; HUD clients render turn media directly from ClientService.
func (*Channel) SendDocument(context.Context, string, channel.Attachment, string) error {
	return nil
}

// Send delivers text to the paired node address via Speech.Converse.
// When voice is suppressed, speech is nil, or the node is offline/unreachable, Send returns (false, error)
// so the core records send.failed and wakes the agent to decide next steps.
func (c *Channel) Send(ctx context.Context, address, text string, part int) (bool, error) {
	if part > 0 {
		return false, nil
	}
	if c.isVoiceSuppressed(address) {
		if c.log != nil {
			c.log.Info("node send speech suppressed after hang up", "node", address)
		}
		return false, fmt.Errorf("node %s: voice delivery suppressed after hang up", address)
	}
	if c.speech == nil {
		if c.log != nil {
			c.log.Debug("node send skipped: speech not configured", "node", address)
		}
		return false, fmt.Errorf("node %s: speech not configured", address)
	}
	started, err := c.speech.Converse(ctx, address, text)
	if err != nil {
		if ctx.Err() != nil {
			return false, err
		}
		if c.log != nil {
			c.log.Warn("node send failed", "node", address, "error", err)
		}
		return false, fmt.Errorf("node %s: %w", address, err)
	}
	if !started {
		if c.log != nil {
			c.log.Debug("node offline, proactive speech skipped", "node", address)
		}
		return false, fmt.Errorf("node %s is offline", address)
	}
	return false, nil
}

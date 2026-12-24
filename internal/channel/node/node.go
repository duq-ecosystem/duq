// Package node implements the "node" channel for delegated voice tasks and proactive node speech.
package node

import (
	"context"
	"log/slog"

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
	speech speech.Speech
	log    *slog.Logger
	inbox  chan inboundReq
}

var _ channel.Channel = (*Channel)(nil)

// New returns a new node Channel backed by sp for proactive node speech delivery.
func New(sp speech.Speech, log *slog.Logger) *Channel {
	return &Channel{
		speech: sp,
		log:    log,
		inbox:  make(chan inboundReq, 16),
	}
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

// Enqueue submits a delegated task for nodeName into Receive and waits until accept handles it.
func (c *Channel) Enqueue(ctx context.Context, id, nodeName, text string) error {
	req := inboundReq{
		in: channel.Inbound{
			ID:      id,
			Sender:  "owner",
			Address: nodeName,
			Text:    text,
		},
		done: make(chan error, 1),
	}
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

// Send delivers text to the paired node address via Speech.Converse.
// When speech is nil or the node is offline (!started or non-context error), Send logs and returns (false, nil)
// so an offline node never causes sendFailed.
func (c *Channel) Send(ctx context.Context, address, text string, part int) (bool, error) {
	if part > 0 {
		return false, nil
	}
	if c.speech == nil {
		if c.log != nil {
			c.log.Debug("node send skipped: speech not configured", "node", address)
		}
		return false, nil
	}
	started, err := c.speech.Converse(ctx, address, text)
	if err != nil {
		if ctx.Err() != nil {
			return false, err
		}
		if c.log != nil {
			c.log.Warn("node send failed", "node", address, "error", err)
		}
		return false, nil
	}
	if !started && c.log != nil {
		c.log.Debug("node offline, proactive speech skipped", "node", address)
	}
	return false, nil
}

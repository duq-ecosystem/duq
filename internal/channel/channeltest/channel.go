// Package channeltest holds a channel in memory that records every call to its platform. It is imported by tests only.
package channeltest

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Channel is a channel in memory: its Receive hands the callback what the test hands it, and every call to the
// platform is recorded as one line, in order. It offers approvals, choices and drafts through the views a test asks
// for.
type Channel struct {
	name   string
	handed chan handed
	mu     sync.Mutex
	calls  []string
	cards  int
	err    error
	hold   chan struct{}
}

// handed is a message handed to Receive and the place of what the callback returned for it.
type handed struct {
	message  channel.Inbound
	accepted chan error
}

// New returns the channel of the name, without a call.
func New(name string) *Channel {
	return &Channel{name: name, handed: make(chan handed)}
}

// Plain returns the channel without approvals, choices and drafts.
func (c *Channel) Plain() channel.Channel {
	return struct{ channel.Channel }{c}
}

// Approvals returns the channel with approval cards.
func (c *Channel) Approvals() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
	}{c, c}
}

// Choices returns the channel with approval cards and choices.
func (c *Channel) Choices() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.Choices
	}{c, c, c}
}

// Drafts returns the channel with approval cards and drafts.
func (c *Channel) Drafts() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.Drafts
	}{c, c, c}
}

// Hand hands the message m to the running Receive and returns what its callback returned.
func (c *Channel) Hand(m channel.Inbound) error {
	accepted := make(chan error, 1)
	c.handed <- handed{message: m, accepted: accepted}
	return <-accepted
}

// Fail makes every later call to the platform fail with err; nil makes them succeed again.
func (c *Channel) Fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

// Hold makes every later call to the platform wait until the returned release is called.
func (c *Channel) Hold() (release func()) {
	hold := make(chan struct{})
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hold = hold
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.hold = nil
		close(hold)
	}
}

// Calls returns the line of every call to the platform, in order.
func (c *Channel) Calls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.calls)
}

// call records the line of a call, waits while the calls are held, and returns the failure of every call.
func (c *Channel) call(format string, args ...any) error {
	c.mu.Lock()
	c.calls = append(c.calls, fmt.Sprintf(format, args...))
	hold := c.hold
	c.mu.Unlock()
	if hold != nil {
		<-hold
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Name returns the name of the channel.
func (c *Channel) Name() string { return c.name }

// Receive hands every message the test hands to accept until ctx ends; an error of accept ends it.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case h := <-c.handed:
			err := accept(ctx, h.message)
			h.accepted <- err
			if err != nil {
				return err
			}
		}
	}
}

// Send records "send <address>: <text>".
func (c *Channel) Send(_ context.Context, address, text string) error {
	return c.call("send %s: %s", address, text)
}

// Check records "check".
func (c *Channel) Check(context.Context) error {
	return c.call("check")
}

// SendApproval records "card <address>: <id> <tool> <arguments>" and returns the message m<n> of the n-th card.
func (c *Channel) SendApproval(_ context.Context, address string, card channel.ApprovalCard) (string, error) {
	c.mu.Lock()
	c.cards++
	id := fmt.Sprintf("m%d", c.cards)
	c.mu.Unlock()
	return id, c.call("card %s: %s %s %s", address, card.ID, card.Tool, card.Arguments)
}

// ResolveApproval records "resolve <address> <message>: <status>".
func (c *Channel) ResolveApproval(_ context.Context, address, messageID string, status channel.ApprovalStatus) error {
	return c.call("resolve %s %s: %s", address, messageID, status)
}

// SendChoices records "choices <address>: <text> <choices>".
func (c *Channel) SendChoices(_ context.Context, address, text string, choices []channel.Choice) error {
	return c.call("choices %s: %s %v", address, text, choices)
}

// Draft records "draft <address> <id>: <text> | <thinking>".
func (c *Channel) Draft(_ context.Context, address string, id int64, d channel.Draft) error {
	return c.call("draft %s %d: %s | %s", address, id, d.Text, d.Thinking)
}

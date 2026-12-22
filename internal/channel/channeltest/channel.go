// Package channeltest holds a channel in memory that records every call to its platform. It is imported by tests only.
package channeltest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"

	"github.com/duq-ecosystem/duq/internal/channel"
)

// Channel is a channel in memory: its Receive hands the callback what the test hands it, and every call to the
// platform is recorded as one line, in order. It offers approvals, choices and drafts through the views a test asks
// for, and the pairing and the check of its credential through Pairing.
type Channel struct {
	name   string
	handed chan handed
	mu     sync.Mutex
	calls  []string
	cards  int
	// arrivals are how many arrivals Deliver named.
	arrivals int
	err      error
	hold     chan struct{}
	peers    map[string]channel.Peer
	// messages are how many messages Send shows a text as, by the text; one for a text not named.
	messages map[string]int
	// posted is the number of messages the platform took.
	posted int
}

// handed is a message handed to Receive and the place of what the callback returned for it.
type handed struct {
	message  channel.Inbound
	accepted chan error
}

// New returns the channel of the name, without a call.
func New(name string) *Channel {
	return &Channel{name: name, handed: make(chan handed), peers: map[string]channel.Peer{}, messages: map[string]int{}}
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

// Paired is the channel as a composition root builds it: it pairs the owner and its credential can be checked.
type Paired interface {
	channel.Channel
	channel.Pairing
	Check(ctx context.Context) error
}

// Pairing returns the channel with the pairing and the check of its credential.
func (c *Channel) Pairing() Paired {
	return struct {
		channel.Channel
		channel.Pairing
		checks
	}{c, c, c}
}

// checks is the check of a channel's credential.
type checks interface {
	Check(ctx context.Context) error
}

// Check records "check" and returns the failure of every call.
func (c *Channel) Check(context.Context) error { return c.call("check") }

// Pair makes Paired of the code return peer, the person who sent it.
func (c *Channel) Pair(code string, peer channel.Peer) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.peers[code] = peer
}

// Link records "link <code>" and returns "link <code>".
func (c *Channel) Link(_ context.Context, code string) (string, error) {
	return "link " + code, c.call("link %s", code)
}

// Paired records "paired <code>" and returns the peer the test paired with the code; a code nobody was paired with is
// an error that names it.
func (c *Channel) Paired(_ context.Context, code string) (channel.Peer, error) {
	if err := c.call("paired %s", code); err != nil {
		return channel.Peer{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	peer, ok := c.peers[code]
	if !ok {
		return channel.Peer{}, fmt.Errorf("nobody sent the code %s", code)
	}
	return peer, nil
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
	return <-c.hand(m)
}

// hand hands the message m to the running Receive and returns the place of what its callback returns.
func (c *Channel) hand(m channel.Inbound) <-chan error {
	accepted := make(chan error, 1)
	c.handed <- handed{message: m, accepted: accepted}
	return accepted
}

// Deliver hands arrival to the running Receive under the number of the arrival, from 1, as its identifier, waits for
// its callback, and returns the arrival as handed.
func (c *Channel) Deliver(arrival channel.Inbound) channel.Inbound {
	c.mu.Lock()
	c.arrivals++
	arrival.ID = strconv.Itoa(c.arrivals)
	c.mu.Unlock()
	<-c.hand(arrival)
	return arrival
}

// Fail makes every later call to the platform fail with err; nil makes them succeed again. A send that fails with an
// error that is channel.ErrRefused was refused for good; one that fails with any other error did not arrive.
func (c *Channel) Fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

// Refuse makes every later call to the platform fail as a send refused for good with text.
func (c *Channel) Refuse(text string) {
	c.Fail(fmt.Errorf("%w: %s", channel.ErrRefused, text))
}

// Lose makes every later call to the platform fail as a send that did not arrive.
func (c *Channel) Lose() {
	c.Fail(errors.New("the message did not arrive"))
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
	c.record(format, args...)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// post records the line of a call that posts a message, waits while the calls are held, and returns the failure of
// every call; the platform takes the message of a call that does not fail.
func (c *Channel) post(format string, args ...any) error {
	c.record(format, args...)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.posted++
	}
	return c.err
}

// Posted returns the number of messages the platform took.
func (c *Channel) Posted() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.posted
}

// twoMessages is the text TwoMessages makes Send show as two messages.
const twoMessages = "a text of two messages"

// TwoMessages makes Send show a text as two messages and returns it.
func (c *Channel) TwoMessages() string {
	c.Messages(twoMessages, 2)
	return twoMessages
}

// record records the line of a call and waits while the calls are held.
func (c *Channel) record(format string, args ...any) {
	c.mu.Lock()
	c.calls = append(c.calls, fmt.Sprintf(format, args...))
	hold := c.hold
	c.mu.Unlock()
	if hold != nil {
		<-hold
	}
}

// Name returns the name of the channel.
func (c *Channel) Name() string { return c.name }

// Receive hands every message the test hands to accept until ctx ends, and then returns the error of ctx; an error of
// accept ends it.
func (c *Channel) Receive(ctx context.Context, accept func(context.Context, channel.Inbound) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case h := <-c.handed:
			err := accept(ctx, h.message)
			h.accepted <- err
			if err != nil {
				return err
			}
		}
	}
}

// Messages makes Send show text as n messages.
func (c *Channel) Messages(text string, n int) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.messages[text] = n
}

// Send records "send <address>: <text>" for a text of one message, and "send <address> <part>: <text>" for the message
// part of a text of more, and reports whether the text has a later message. A part that is not a message of the text
// is channel.ErrRefused, and nothing is recorded.
func (c *Channel) Send(_ context.Context, address, text string, part int) (bool, error) {
	c.mu.Lock()
	n := max(c.messages[text], 1)
	c.mu.Unlock()

	if part < 0 || part >= n {
		return false, fmt.Errorf("%w: part %d is not a message of a text of %d", channel.ErrRefused, part, n)
	}
	if n == 1 {
		return false, c.post("send %s: %s", address, text)
	}
	return part+1 < n, c.post("send %s %d: %s", address, part, text)
}

// SendApproval records "card <address>: <id> <tool> <arguments>" and returns the message m<n> of the n-th card.
func (c *Channel) SendApproval(_ context.Context, address string, card channel.ApprovalCard) (string, error) {
	c.mu.Lock()
	c.cards++
	id := fmt.Sprintf("m%d", c.cards)
	c.mu.Unlock()
	return id, c.call("card %s: %s %s %s", address, card.ID, card.Tool, card.Arguments)
}

// ResolveApproval records "resolve <address> <message>".
func (c *Channel) ResolveApproval(_ context.Context, address, messageID string) error {
	return c.call("resolve %s %s", address, messageID)
}

// SendChoices records "choices <address>: <text> <choices>".
func (c *Channel) SendChoices(_ context.Context, address, text string, choices []channel.Choice) error {
	return c.call("choices %s: %s %v", address, text, choices)
}

// Draft records "draft <address> <id>: <text> | <thinking>"; a draft has no outcome, so the failure of every call is
// not returned.
func (c *Channel) Draft(_ context.Context, address string, id int64, d channel.Draft) {
	c.record("draft %s %d: %s | %s", address, id, d.Text, d.Thinking)
}

// Package channeltest holds the contract of the channel port as one suite of tests, and the channel in memory that
// passes it and records every call to its platform. It is imported by tests only.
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
// platform is recorded as one line, in order. It is the platform's side of itself, the Platform of the contract. It
// offers approvals, choices, drafts and the menu of commands through the views a test asks for, and the pairing and
// the check of its credential through Pairing.
type Channel struct {
	name      string
	handed    chan handed
	recovered chan struct{}
	mu        sync.Mutex
	calls     []string
	cards     int
	// arrivals are how many arrivals Deliver named.
	arrivals int
	err      error
	failPoll bool
	hold     chan struct{}
	peers    map[string]channel.Peer
	// messages are how many messages Send shows a text as, by the text; one for a text not named.
	messages map[string]int
	// posted are the messages the platform took, in order.
	posted []message
	// offered are the commands the platform offers people.
	offered []channel.Command
	// progress holds the active and finished progress messages by ID.
	progress map[string]*progressState
	// leftChats records addresses passed to LeaveChat in order.
	leftChats []string
	// rich holds configured sticker sets and recorded rich-interface calls.
	rich richState
}

var _ channel.GroupLeaver = (*Channel)(nil)

type progressState struct {
	address string
	text    string
	pinned  bool
	closed  bool
}

type progressHandle struct {
	ch    *Channel
	id    string
	title string
}

// message is a message the platform took: its identifier, of a card alone, and the labels of the buttons under it.
type message struct {
	id      string
	buttons []string
}

// handed is a message handed to Receive and the place of what the callback returned for it.
type handed struct {
	message  channel.Inbound
	accepted chan error
}

// New returns the channel of the name, without a call.
func New(name string) *Channel {
	return &Channel{
		name:      name,
		handed:    make(chan handed),
		recovered: make(chan struct{}, 1),
		peers:     map[string]channel.Peer{},
		messages:  map[string]int{},
		progress:  map[string]*progressState{},
	}
}

// Recovered returns the channel that receives when the platform answers after a failed poll.
func (c *Channel) Recovered() <-chan struct{} { return c.recovered }

// Recover sends one recovery signal without blocking.
func (c *Channel) Recover() {
	select {
	case c.recovered <- struct{}{}:
	default:
	}
}

// FailPoll makes the next poll fail before the following one succeeds and signals recovery.
func (c *Channel) FailPoll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failPoll = true
}

// Plain returns the channel without approvals, choices, drafts and a menu.
func (c *Channel) Plain() channel.Channel {
	return struct{ channel.Channel }{c}
}

// Approvals returns the channel with approval cards and GroupLeaver support.
func (c *Channel) Approvals() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.GroupLeaver
	}{c, c, c}
}

// Choices returns the channel with approval cards, choices, and GroupLeaver support.
func (c *Channel) Choices() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.Choices
		channel.GroupLeaver
	}{c, c, c, c}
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

// Menu returns the channel with approval cards and the menu of commands.
func (c *Channel) Menu() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.Menu
	}{c, c, c}
}

// SetMenu records "menu <commands>" and makes the commands all the platform offers.
func (c *Channel) SetMenu(_ context.Context, commands []channel.Command) error {
	if err := c.call("menu %v", commands); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offered = slices.Clone(commands)
	return nil
}

// Offered returns the commands the platform offers people, in order.
func (c *Channel) Offered() []channel.Command {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.offered)
}

// Hand hands the message m to the running Receive and returns what its callback returned.
func (c *Channel) Hand(m channel.Inbound) error {
	accepted := make(chan error, 1)
	c.handed <- handed{message: m, accepted: accepted}
	return <-accepted
}

// Deliver hands arrival to the running Receive under the number of the arrival, from 1, as its identifier, and
// returns the arrival as handed; it does not wait for the callback.
func (c *Channel) Deliver(arrival channel.Inbound) channel.Inbound {
	c.mu.Lock()
	c.arrivals++
	arrival.ID = strconv.Itoa(c.arrivals)
	c.mu.Unlock()
	c.handed <- handed{message: arrival, accepted: make(chan error, 1)}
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

// post records the line of a call that posts m, waits while the calls are held, and returns the failure of every call;
// the platform takes the message of a call that does not fail.
func (c *Channel) post(m message, format string, args ...any) error {
	c.record(format, args...)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.posted = append(c.posted, m)
	}
	return c.err
}

// Posted returns the number of messages the platform took.
func (c *Channel) Posted() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.posted)
}

// Buttons returns the labels of the buttons under the message the platform took as the one numbered n, from zero.
func (c *Channel) Buttons(n int) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.posted[n].buttons)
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
			c.mu.Lock()
			recovered := c.failPoll
			c.failPoll = false
			c.mu.Unlock()
			if recovered {
				c.Recover()
			}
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
		return false, c.post(message{}, "send %s: %s", address, text)
	}
	return part+1 < n, c.post(message{}, "send %s %d: %s", address, part, text)
}

// SendApproval records "card <address>: <id> <tool> <arguments>", with " | <text>" after it for a card with a text, and
// returns the message m<n> of the n-th card, which has the buttons Approve and Reject.
func (c *Channel) SendApproval(_ context.Context, address string, card channel.ApprovalCard) (string, error) {
	c.mu.Lock()
	c.cards++
	id := fmt.Sprintf("m%d", c.cards)
	c.mu.Unlock()
	said := ""
	if card.Text != "" {
		said = " | " + card.Text
	}
	return id, c.post(message{id: id, buttons: []string{"Approve", "Reject"}}, "card %s: %s %s %s%s", address, card.ID, card.Tool, card.Arguments, said)
}

// ResolveApproval records "resolve <address> <message>" and takes the buttons from under the message.
func (c *Channel) ResolveApproval(_ context.Context, address, messageID string) error {
	if err := c.call("resolve %s %s", address, messageID); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.posted {
		if c.posted[i].id == messageID {
			c.posted[i].buttons = nil
		}
	}
	return nil
}

// SendChoices records "choices <address>: <text> <choices>"; its message has one button per choice, of its label.
func (c *Channel) SendChoices(_ context.Context, address, text string, choices []channel.Choice) error {
	labels := make([]string, 0, len(choices))
	for _, choice := range choices {
		labels = append(labels, choice.Label)
	}
	return c.post(message{buttons: labels}, "choices %s: %s %v", address, text, choices)
}

// Draft records "draft <address> <id>: <text> | <thinking>", or "draft <address> <id> compacting: <thinking>" while
// d.Compacting is true; a draft has no outcome, so the failure of every call is not returned.
func (c *Channel) Draft(_ context.Context, address string, id int64, d channel.Draft) {
	if d.Compacting {
		c.record("draft %s %d compacting: %s", address, id, d.Thinking)
		return
	}
	c.record("draft %s %d: %s | %s", address, id, d.Text, d.Thinking)
}

// Media returns the channel with approval cards and MediaSender support.
func (c *Channel) Media() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.MediaSender
	}{c, c, c}
}

// SendPhoto records "photo <address>: <name> (<mime>, <len> bytes) | <caption>".
func (c *Channel) SendPhoto(ctx context.Context, address string, photo channel.Attachment, caption string) error {
	return c.SendPhotoOptions(ctx, address, photo, channel.PhotoOptions{Caption: caption})
}

// SendDocument records "document <address>: <name> (<mime>, <len> bytes) | <caption>".
func (c *Channel) SendDocument(ctx context.Context, address string, doc channel.Attachment, caption string) error {
	return c.SendDocumentOptions(ctx, address, doc, channel.DocumentOptions{Caption: caption})
}

// Progress returns the channel with approval cards and ProgressReporter support.
func (c *Channel) Progress() channel.Channel {
	return struct {
		channel.Channel
		channel.Approvals
		channel.ProgressReporter
	}{c, c, c}
}

// StartProgress records "progress start <address>: <title>", marks the message pinned, and returns its handle.
func (c *Channel) StartProgress(_ context.Context, address, title string) (channel.ProgressHandle, error) {
	c.mu.Lock()
	c.cards++
	id := fmt.Sprintf("p%d", c.cards)
	c.mu.Unlock()
	text := channel.FormatProgress(title, channel.Progress{})
	if err := c.post(message{id: id}, "progress start %s: %s", address, title); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.progress[id] = &progressState{address: address, text: text, pinned: true}
	c.mu.Unlock()
	return &progressHandle{ch: c, id: id, title: title}, nil
}

// ProgressState returns the rendered text, pinned flag, and closed flag of progress message n (from 0), or ok=false.
func (c *Channel) ProgressState(n int) (text string, pinned, closed, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n < 0 || n >= len(c.posted) {
		return "", false, false, false
	}
	st, found := c.progress[c.posted[n].id]
	if !found {
		return "", false, false, false
	}
	return st.text, st.pinned, st.closed, true
}

func (h *progressHandle) Update(_ context.Context, p channel.Progress) error {
	text := channel.FormatProgress(h.title, p)
	h.ch.mu.Lock()
	st, ok := h.ch.progress[h.id]
	if !ok || st.closed || st.text == text {
		h.ch.mu.Unlock()
		return nil
	}
	addr := st.address
	h.ch.mu.Unlock()
	if err := h.ch.call("progress update %s %s: %s", addr, h.id, text); err != nil {
		return err
	}
	h.ch.mu.Lock()
	st.text = text
	h.ch.mu.Unlock()
	return nil
}

func (h *progressHandle) Done(_ context.Context, summary string) error {
	return h.finish("done", channel.FormatProgressDone(h.title, summary))
}

func (h *progressHandle) Fail(_ context.Context, reason string) error {
	return h.finish("fail", channel.FormatProgressFail(h.title, reason))
}

func (h *progressHandle) finish(kind, text string) error {
	h.ch.mu.Lock()
	st, ok := h.ch.progress[h.id]
	if !ok || st.closed {
		h.ch.mu.Unlock()
		return nil
	}
	addr := st.address
	h.ch.mu.Unlock()
	err := h.ch.call("progress %s %s %s: %s", kind, addr, h.id, text)
	h.ch.mu.Lock()
	if err == nil {
		st.text = text
	}
	st.pinned = false
	st.closed = true
	h.ch.mu.Unlock()
	return err
}

// LeaveChat records "leave <address>" and appends address to LeftChats when it succeeds.
func (c *Channel) LeaveChat(_ context.Context, address string) error {
	if address == "" {
		return fmt.Errorf("%w: address is required", channel.ErrRefused)
	}
	if err := c.call("leave %s", address); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.leftChats = append(c.leftChats, address)
	return nil
}

// LeftChats returns the chat addresses passed to LeaveChat, in order.
func (c *Channel) LeftChats() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.leftChats)
}

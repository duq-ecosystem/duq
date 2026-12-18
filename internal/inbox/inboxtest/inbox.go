package inboxtest

import (
	"context"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/inbox"
)

// Inbox is the inbox in memory.
type Inbox struct {
	mu     sync.Mutex
	inputs []inbox.Input
	// origins are the origins of every input put, so that an origin put again is not stored again.
	origins map[string]bool
	// put receives a value when an input is put, so that a waiting Consume looks again.
	put chan struct{}
}

var _ inbox.Inbox = (*Inbox)(nil)

// New returns an empty inbox in memory.
func New() *Inbox {
	return &Inbox{origins: map[string]bool{}, put: make(chan struct{}, 1)}
}

// Put stores the input, unless an input of its origin was put before.
func (b *Inbox) Put(_ context.Context, in inbox.Input) error {
	b.mu.Lock()
	if !b.origins[in.Origin] {
		b.origins[in.Origin] = true
		b.inputs = append(b.inputs, in)
	}
	b.mu.Unlock()
	select {
	case b.put <- struct{}{}:
	default:
	}
	return nil
}

// Consume hands every stored input to handle, one at a time and in order, until ctx ends, and removes it once handle
// returned nil. An input without an origin, or that handle refuses with inbox.ErrInvalid, is removed; any other error
// of handle ends Consume with it and leaves the input stored.
func (b *Inbox) Consume(ctx context.Context, handle func(context.Context, inbox.Input) error) error {
	for {
		in, ok := b.first()
		if !ok {
			select {
			case <-ctx.Done():
				return nil
			case <-b.put:
				continue
			}
		}
		if in.Origin != "" {
			if err := handle(ctx, in); err != nil && !errors.Is(err, inbox.ErrInvalid) {
				return err
			}
		}
		b.remove()
		if ctx.Err() != nil {
			return nil
		}
	}
}

// first returns the first stored input, and whether there is one.
func (b *Inbox) first() (inbox.Input, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.inputs) == 0 {
		return inbox.Input{}, false
	}
	return b.inputs[0], true
}

// remove removes the first stored input.
func (b *Inbox) remove() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.inputs = b.inputs[1:]
}

// Stored returns the inputs the inbox holds, in order.
func (b *Inbox) Stored() []inbox.Input {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]inbox.Input(nil), b.inputs...)
}

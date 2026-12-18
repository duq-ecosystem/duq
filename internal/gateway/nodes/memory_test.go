package nodes_test

import (
	"context"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/gateway/nodes"
)

// memoryStore keeps values by name in memory: the kept hashes of the tests.
type memoryStore struct {
	mu     sync.Mutex
	values map[string]string
}

func newMemoryStore() *memoryStore {
	return &memoryStore{values: map[string]string{}}
}

func (s *memoryStore) Put(_ context.Context, name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[name] = value
	return nil
}

func (s *memoryStore) Lookup(_ context.Context, name string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.values[name]
	return value, ok, nil
}

func (s *memoryStore) snapshot() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for name, value := range s.values {
		out[name] = value
	}
	return out
}

var errNoResponders = errors.New("no responders")

// memoryBus holds at most one responder per subject in memory and reports every subscription and its removal on
// events.
type memoryBus struct {
	mu         sync.Mutex
	responders map[string]nodes.Responder
	events     chan string
}

func newMemoryBus() *memoryBus {
	return &memoryBus{responders: map[string]nodes.Responder{}, events: make(chan string, 16)}
}

type memorySubscription struct {
	bus     *memoryBus
	subject string
}

func (b *memoryBus) Subscribe(subject string, respond nodes.Responder) (nodes.Subscription, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.responders[subject]; ok {
		return nil, errors.New("a second responder on " + subject)
	}
	b.responders[subject] = respond
	b.events <- "subscribe " + subject
	return &memorySubscription{bus: b, subject: subject}, nil
}

func (s *memorySubscription) Unsubscribe() error {
	s.bus.mu.Lock()
	defer s.bus.mu.Unlock()
	delete(s.bus.responders, s.subject)
	s.bus.events <- "unsubscribe " + s.subject
	return nil
}

// request hands a request to the responder of subject, as the bus does, or fails with errNoResponders.
func (b *memoryBus) request(subject, requestID string, payload []byte) ([]byte, error) {
	b.mu.Lock()
	respond, ok := b.responders[subject]
	b.mu.Unlock()
	if !ok {
		return nil, errNoResponders
	}
	return respond(requestID, payload)
}

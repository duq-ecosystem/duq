// Package memory is the port of long-term memory (A-20). It has no adapter yet.
package memory

import "context"

// Fact is one thing memory recalls.
type Fact struct {
	Text string
}

// Memory keeps what was said for later.
type Memory interface {
	// Retain stores what was said for later recall.
	Retain(ctx context.Context, content string) error
	// Recall returns the facts that bear on the query.
	Recall(ctx context.Context, query string) ([]Fact, error)
}

// Package nodestest holds the in-memory nodes and the contract of the port nodes, for tests.
package nodestest

import (
	"context"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

// Memory is nodes in memory.
type Memory struct{}

var _ nodes.Nodes = (*Memory)(nil)

// NewMemory returns nodes with no node connected.
func NewMemory() *Memory {
	return &Memory{}
}

// Info returns nodes.ErrNotConnected.
func (m *Memory) Info(context.Context, string, string) (nodes.Info, error) {
	return nodes.Info{}, nodes.ErrNotConnected
}

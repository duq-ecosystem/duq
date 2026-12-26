package node

import (
	"log/slog"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// NewFileServiceForTest returns a NodeServiceServer backed by store for unit testing ReadFile/WriteFile directly.
func NewFileServiceForTest(store FileStore, log *slog.Logger) nodev1.NodeServiceServer {
	return &service{node: Node{Files: store, Log: log}}
}

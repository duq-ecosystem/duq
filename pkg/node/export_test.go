package node

import (
	"log/slog"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// NewFileServiceForTest returns a NodeServiceServer backed by store for unit testing ReadFile/WriteFile directly.
func NewFileServiceForTest(store FileStore, log *slog.Logger) nodev1.NodeServiceServer {
	return &service{node: Node{Files: store, Log: log}}
}

// NewActionServiceForTest returns a NodeServiceServer backed by actions for unit testing ListDir/ExecCommand directly.
func NewActionServiceForTest(actions ActionRunner, log *slog.Logger) nodev1.NodeServiceServer {
	return &service{node: Node{Actions: actions, Log: log}}
}

// NewDirectServiceForTest returns a NodeServiceServer backed by direct for unit testing OpenDirectRead/PullDirect directly.
func NewDirectServiceForTest(direct DirectTransfer, log *slog.Logger) nodev1.NodeServiceServer {
	return &service{node: Node{Direct: direct, Log: log}}
}

// NewUIServiceForTest returns a NodeServiceServer backed by browser and screen for unit testing Browser*/Screen* directly.
func NewUIServiceForTest(browser BrowserRunner, screen ScreenRunner, log *slog.Logger) nodev1.NodeServiceServer {
	return &service{node: Node{Browser: browser, Screen: screen, Log: log}}
}

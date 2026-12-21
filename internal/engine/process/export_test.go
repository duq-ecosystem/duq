package process

import (
	"io"
	"log/slog"
)

// Stderr gives the tests of the package process_test the standard error of a runtime that writes to log.
func Stderr(log *slog.Logger) io.Writer {
	return &lines{log: log}
}

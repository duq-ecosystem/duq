package process

import (
	"io"
	"log/slog"
)

// Stderr gives the tests of the package process_test the standard error of a runtime that writes to log, and the
// writing of its last line, which the wait of a started runtime does after the runtime has exited.
func Stderr(log *slog.Logger) (io.Writer, func()) {
	l := &lines{log: log}
	return l, l.flush
}

// Package processtest holds the process of the tests of the engine adapters of a vendor's runtime; imported by tests
// only.
package processtest

import (
	"errors"
	"io"
	"log/slog"
	"sync"

	"github.com/duq-ecosystem/duq/internal/engine/process"
)

// ErrKilled is the error of the wait of a process the test killed.
var ErrKilled = errors.New("signal: killed")

// Awaiting returns a process that runs until its input is closed or it is killed, and the writer of its output, which
// is closed when it exits; log gets what the process logs.
func Awaiting(log *slog.Logger) (*process.Process, *io.PipeWriter) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	killed := make(chan struct{})
	var kill sync.Once
	return process.New(inW, outR,
		func() error {
			kill.Do(func() { close(killed) })
			return nil
		},
		func() error {
			read := make(chan error, 1)
			go func() {
				_, err := io.Copy(io.Discard, inR)
				read <- err
			}()
			select {
			case err := <-read:
				return errors.Join(err, outW.Close())
			case <-killed:
				return errors.Join(inR.Close(), <-read, outW.Close(), ErrKilled)
			}
		}, log), outW
}

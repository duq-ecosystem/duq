package connectorstest

import (
	"context"
	"io"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// Packages runs the packages in memory: a function that returns the input and output of a package's program.
type Packages func(p connectors.Package, variables map[string]string) (io.ReadWriteCloser, error)

var _ connectors.Packages = Packages(nil)

// Run returns what the function does.
func (f Packages) Run(_ context.Context, p connectors.Package, variables map[string]string) (io.ReadWriteCloser, error) {
	return f(p, variables)
}

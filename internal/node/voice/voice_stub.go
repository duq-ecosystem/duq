//go:build (!linux || !cgo) && !(windows && amd64)

package voice

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/pkg/node"
)

// Open reports that native voice audio is not available on this target.
func Open(context.Context, Config) (*node.Voice, func() error, error) {
	return nil, nil, errors.New("voice: native audio requires (linux and cgo) or (windows and amd64)")
}

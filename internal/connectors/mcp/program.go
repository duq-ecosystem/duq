package mcp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync/atomic"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// run runs the package of the server and opens, in ctx, a session of a client of the options with it. The program
// runs until the session is closed.
func (c *Client) run(ctx context.Context, s connectors.Server, options *sdk.ClientOptions) (opened, error) {
	said := noted(ctx)
	said.note(false, nil)
	streams, err := c.packages.Run(ctx, *s.Package, s.Headers)
	if err != nil {
		return opened{}, err
	}
	p := &program{ReadWriteCloser: streams, limit: c.Body}
	o, err := c.begin(ctx, &sdk.IOTransport{Reader: p, Writer: p, MaxLineLength: -1}, options, "package", s.Package.Identifier)
	if err != nil {
		if ctx.Err() == nil {
			// Past the bound of an opening the SDK closes the program, and what its output then ends with is no cause.
			p.note(said)
		}
		return opened{}, errors.Join(err, p.Close())
	}
	o.program = p
	return o, nil
}

// program is the input and output of the program of a package. A message of the program, a line, is bounded by limit
// bytes: the SDK's own bound of one has no error to tell it by.
type program struct {
	io.ReadWriteCloser
	limit int64
	// line is the bytes read of the line under way.
	line int64
	// failed is what ended the reading of the output.
	failed atomic.Pointer[error]
}

func (p *program) Read(b []byte) (int, error) {
	n, err := p.ReadWriteCloser.Read(b)
	longest := p.line + int64(n)
	if end := bytes.IndexByte(b[:n], '\n'); end >= 0 {
		longest = p.line + int64(end)
		p.line = int64(n - bytes.LastIndexByte(b[:n], '\n') - 1)
	} else {
		p.line = longest
	}
	if err == nil && max(longest, p.line) > p.limit {
		n, err = 0, connectors.TooLargeError{Limit: p.limit}
	}
	if err != nil {
		p.failed.CompareAndSwap(nil, &err)
	}
	return n, err
}

// note notes that the request of said was made of the program, with what ended the program's output, if anything
// did. A nil program is that of a server with an address, whose exchanges note themselves.
func (p *program) note(said *said) {
	if p == nil {
		return
	}
	said.note(false, nil)
	if failed := p.failed.Load(); failed != nil && !errors.Is(*failed, io.EOF) {
		said.note(false, *failed)
	}
}

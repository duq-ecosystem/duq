package mcp

import (
	"context"
	"io"
	"net/http"
	"sync"
	"testing"
)

// handlerTransport is an http.RoundTripper that serves each request with a handler in the test's process. The
// response is returned when the handler writes its header, and its body streams what the handler writes after, so
// that a stream of server-sent events works as over a network.
type handlerTransport struct {
	t       *testing.T
	handler http.Handler
}

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancel(req.Context())
	body, out := io.Pipe()
	w := &pipeWriter{header: http.Header{}, out: out, started: make(chan struct{})}
	go func() {
		defer func() {
			w.start(http.StatusOK)
			if err := out.Close(); err != nil {
				h.t.Error(err)
			}
		}()
		h.handler.ServeHTTP(w, req.Clone(ctx))
	}()
	select {
	case <-w.started:
	case <-req.Context().Done():
		cancel()
		return nil, req.Context().Err()
	}
	return &http.Response{
		StatusCode: w.status,
		Status:     http.StatusText(w.status),
		Header:     w.sent,
		Body:       cancelingBody{ReadCloser: body, cancel: cancel},
		Request:    req,
	}, nil
}

// cancelingBody ends the handler's request when the client closes the body.
type cancelingBody struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (b cancelingBody) Close() error {
	b.cancel()
	return b.ReadCloser.Close()
}

// pipeWriter is an http.ResponseWriter that writes the body into a pipe.
type pipeWriter struct {
	header  http.Header
	sent    http.Header
	out     *io.PipeWriter
	once    sync.Once
	status  int
	started chan struct{}
}

func (w *pipeWriter) Header() http.Header { return w.header }

func (w *pipeWriter) WriteHeader(status int) { w.start(status) }

func (w *pipeWriter) Write(p []byte) (int, error) {
	w.start(http.StatusOK)
	return w.out.Write(p)
}

func (w *pipeWriter) Flush() {}

func (w *pipeWriter) start(status int) {
	w.once.Do(func() {
		w.status = status
		w.sent = w.header.Clone()
		close(w.started)
	})
}

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// notes is the server of a package.
var notes = connectors.Server{
	Transport: connectors.Stdio, Headers: map[string]string{"NOTES_KEY": "k"},
	Package: &connectors.Package{Type: connectors.NPM, Identifier: "@example/notes", Version: "1.2.0"},
}

// packaged returns a client of 100 seconds for a start and 10 for a request, whose packages run gives.
func packaged(t *testing.T, body int64, run connectorstest.Packages) *Client {
	t.Helper()
	c, err := New(handlerTransport{t: t}, run, Limits{Start: 100 * time.Second, Timeout: 10 * time.Second, Result: resultLimit, Body: body}, discard)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// ran is the program of a package in memory: an SDK server at the other end of its input and output.
type ran struct {
	net.Conn
	end func()
}

func (r ran) Close() error {
	r.end()
	return r.Conn.Close()
}

// Pipeline: The requests of a server share one process.
func TestPipelineTheRequestsOfAPackageServerShareOneProcess(t *testing.T) {
	t.Parallel()
	server := counting()
	runs := 0
	ended := make(chan struct{})
	client := packaged(t, bodyLimit, func(p connectors.Package, variables map[string]string) (io.ReadWriteCloser, error) {
		runs++
		if p.Identifier != "@example/notes" || !maps.Equal(variables, notes.Headers) {
			t.Errorf("Run(%+v, %v); want the package and the variables of the server", p, variables)
		}
		near, far := net.Pipe()
		go func() {
			// The run ends with the connection.
			_ = server.Run(context.WithoutCancel(t.Context()), &sdk.IOTransport{Reader: far, Writer: far}) //nolint:errcheck // see above
		}()
		return ran{near, sync.OnceFunc(func() { close(ended) })}, nil
	})
	session, failed, err := client.Open(t.Context(), notes)
	if failed.Occurred() || err != nil {
		t.Fatalf("Open() = %+v, %v; want a session", failed, err)
	}

	listed, _, listErr := session.Tools(t.Context())
	first, _, firstErr := session.Call(t.Context(), "count", json.RawMessage(`{}`))
	second, _, secondErr := session.Call(t.Context(), "count", json.RawMessage(`{}`))

	if listErr != nil || firstErr != nil || secondErr != nil || len(listed) != 1 ||
		!first.Equal(tools.Result{Content: "1"}) || !second.Equal(tools.Result{Content: "2"}) || runs != 1 {
		t.Errorf("Tools(), Call(count), Call(count) = %+v, %+v, %+v (%v, %v, %v) in %d runs; want the one tool, then 1, then 2 in one run",
			listed, first, second, listErr, firstErr, secondErr, runs)
	}
	session.Close()
	<-ended
	<-session.Ended()
}

// says is the program of a package that takes any input, and writes output and then fails its reader with err.
type says struct {
	io.Reader
	err error
}

func (s says) Read(b []byte) (int, error) {
	n, err := s.Reader.Read(b)
	if errors.Is(err, io.EOF) {
		err = s.err
	}
	return n, err
}

func (says) Write(b []byte) (int, error) { return len(b), nil }

func (says) Close() error { return nil }

// Pipeline: A package that does not start is told; so is one that says what is not MCP, or a line past the bound.
func TestPipelineAPackageThatFailsIsTheServersFailure(t *testing.T) {
	t.Parallel()
	gone := connectors.PackageEndedError{Output: "no such package"}
	for _, tt := range []struct {
		name string
		run  func() (io.ReadWriteCloser, error)
		want string
	}{
		{"ended", func() (io.ReadWriteCloser, error) { return says{strings.NewReader(""), gone}, nil }, gone.Error()},
		{"not run", func() (io.ReadWriteCloser, error) { return nil, errors.New("no service") }, "no service"},
		{"long", func() (io.ReadWriteCloser, error) {
			return says{strings.NewReader(`{"jsonrpc":"` + strings.Repeat("x", 2000)), gone}, nil
		}, connectors.TooLargeError{Limit: 1000}.Error()},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := packaged(t, 1000, func(connectors.Package, map[string]string) (io.ReadWriteCloser, error) { return tt.run() })
			_, failed, err := client.Open(t.Context(), notes)
			if err != nil || !failed.Occurred() || failed.Refused || failed.Cause.Error() != tt.want {
				t.Errorf("Open() = %+v, %v; want a failure that is no refusal with the cause %q", failed, err, tt.want)
			}
		})
	}
}

// A package that ends in a session fails the request with its end, and ends the session.
func TestAPackageThatEndsInASessionEndsIt(t *testing.T) {
	t.Parallel()
	near, far := io.Pipe()
	server := counting()
	inR, inW := io.Pipe()
	client := packaged(t, bodyLimit, func(connectors.Package, map[string]string) (io.ReadWriteCloser, error) {
		go func() {
			_ = server.Run(context.WithoutCancel(t.Context()), &sdk.IOTransport{Reader: inR, Writer: far}) //nolint:errcheck // its end is the test's
		}()
		return struct {
			io.Reader
			io.WriteCloser
		}{near, inW}, nil
	})
	session, failed, err := client.Open(t.Context(), notes)
	if failed.Occurred() || err != nil {
		t.Fatalf("Open() = %+v, %v; want a session", failed, err)
	}
	gone := connectors.PackageEndedError{Output: "out of memory"}
	if err := far.CloseWithError(gone); err != nil {
		t.Fatal(err)
	}

	<-session.Ended()
	_, failed, err = session.Call(t.Context(), "count", json.RawMessage(`{}`))

	if err != nil || !errors.Is(failed.Cause, gone) {
		t.Errorf("Call(count) = %+v, %v; want the failure %v", failed, err, gone)
	}
	session.Close()
}

// The start of a package has its own bound.
func TestAPackageThatSaysNothingIsToldAfterTheBoundOfAStart(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client := packaged(t, bodyLimit, func(connectors.Package, map[string]string) (io.ReadWriteCloser, error) {
			near, _ := net.Pipe()
			return struct {
				io.Reader
				io.Writer
				io.Closer
			}{near, io.Discard, near}, nil
		})
		start := time.Now()

		_, failed, err := client.Open(t.Context(), notes)

		if err != nil || !errors.Is(failed.Cause, context.DeadlineExceeded) || time.Since(start) != 100*time.Second {
			t.Errorf("Open() = %+v, %v after %v; want the deadline after 100s", failed, err, time.Since(start))
		}
	})
}

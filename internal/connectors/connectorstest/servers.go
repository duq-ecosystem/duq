package connectorstest

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Server is an MCP server in memory.
type Server struct {
	Tools []connectors.Definition
	// Result is the result of every call of a tool.
	Result tools.Result
	// Err fails every request but a sign-in.
	Err error
	// Renews renews the grant of the server's OAuth, as it was kept, at every request but a sign-in, and fails the
	// request with the renewal's error.
	Renews bool
	// SignInErr ends a sign-in before its link; a sign-in of a server with Stalls waits for the end of its context
	// instead.
	SignInErr error
	Stalls    bool
	// SignInEnd ends a sign-in, once its fetch returned the authorization, as a token endpoint that refuses it does.
	SignInEnd error
}

// Request is what a server was sent: the server as Duq reaches it, and for a call the tool and its arguments.
type Request struct {
	Server    connectors.Server
	Tool      string
	Arguments json.RawMessage
}

// Servers are the MCP servers in memory by their address, and the requests they were sent.
type Servers struct {
	mu       sync.Mutex
	servers  map[string]Server
	requests []Request
	signIns  int
}

var _ connectors.Servers = (*Servers)(nil)

// NewServers returns servers in memory with none at any address.
func NewServers() *Servers {
	return &Servers{servers: map[string]Server{}}
}

// Serve has the address answer as the server.
func (s *Servers) Serve(address string, server Server) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.servers[address] = server
}

// Requests returns the requests to the address.
func (s *Servers) Requests(address string) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(s.requests), func(r Request) bool { return r.Server.URL != address })
}

// request keeps the request r and returns the server at its address.
func (s *Servers) request(r Request) (Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
	server, ok := s.servers[r.Server.URL]
	if !ok {
		return Server{}, fmt.Errorf("no server at %s", r.Server.URL)
	}
	return server, nil
}

// answer keeps the request r and returns the server at its address, or the error of the server or of its renewal.
func (s *Servers) answer(ctx context.Context, r Request) (Server, error) {
	server, err := s.request(r)
	switch {
	case err != nil:
		return Server{}, err
	case server.Err != nil:
		return Server{}, server.Err
	case server.Renews:
		return server, r.Server.OAuth.Grants.Renew(ctx, func(kept json.RawMessage) (json.RawMessage, error) { return kept, nil })
	}
	return server, nil
}

// Tools returns the tools of the server, or its error.
func (s *Servers) Tools(ctx context.Context, srv connectors.Server) ([]connectors.Definition, error) {
	server, err := s.answer(ctx, Request{Server: srv})
	if err != nil {
		return nil, err
	}
	return server.Tools, nil
}

// Call returns the result of the server, or its error.
func (s *Servers) Call(ctx context.Context, srv connectors.Server, tool string, arguments json.RawMessage) (tools.Result, error) {
	server, err := s.answer(ctx, Request{Server: srv, Tool: tool, Arguments: arguments})
	if err != nil {
		return tools.Result{}, err
	}
	return server.Result, nil
}

// SignIn gives fetch the link <address>/authorize?state=<n> of a new state n, keeps the grant {"code":<code>} of the
// code it returns by the server's OAuth, and returns the tools of the server; a server with SignInEnd returns it once
// fetch returned, and keeps no grant.
func (s *Servers) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, error) {
	if srv.Transport != connectors.StreamableHTTP {
		return nil, connectors.ErrNoSignIn
	}
	server, err := s.request(Request{Server: srv})
	switch {
	case err != nil:
		return nil, err
	case server.SignInErr != nil:
		return nil, server.SignInErr
	case server.Stalls:
		<-ctx.Done()
		return nil, ctx.Err()
	}
	s.mu.Lock()
	s.signIns++
	state := strconv.Itoa(s.signIns)
	s.mu.Unlock()
	a, err := fetch(ctx, strings.TrimSuffix(srv.URL, "/")+"/authorize?state="+state, state)
	switch {
	case err != nil:
		return nil, err
	case server.SignInEnd != nil:
		return nil, server.SignInEnd
	}
	grant, err := json.Marshal(map[string]string{"code": a.Code})
	if err != nil {
		return nil, err
	}
	if err := srv.OAuth.Grants.Keep(ctx, grant); err != nil {
		return nil, err
	}
	return server.Tools, nil
}

// Registry is the registry in memory, for one goroutine: its active entries, the error of every request when it is
// not nil, and the number of the requests it was sent.
type Registry struct {
	Entries []connectors.Entry
	Err     error
	Asked   int
}

var _ connectors.Registry = (*Registry)(nil)

// Search returns the entries whose name has the words.
func (r *Registry) Search(_ context.Context, words string) ([]connectors.Entry, error) {
	r.Asked++
	return slices.DeleteFunc(slices.Clone(r.Entries), func(e connectors.Entry) bool { return !strings.Contains(e.Name, words) }), r.Err
}

// Get returns the entry of the name.
func (r *Registry) Get(_ context.Context, name string) (connectors.Entry, error) {
	r.Asked++
	i := slices.IndexFunc(r.Entries, func(e connectors.Entry) bool { return e.Name == name })
	switch {
	case r.Err != nil:
		return connectors.Entry{}, r.Err
	case i < 0:
		return connectors.Entry{}, fmt.Errorf("the registry has no %s", name)
	}
	return r.Entries[i], nil
}

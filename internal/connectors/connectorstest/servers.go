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
	// SignInErr ends a sign-in before its link; a sign-in of a server with Stalls waits for the end of its context
	// instead.
	SignInErr error
	Stalls    bool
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

// Tools returns the tools of the server, or its error.
func (s *Servers) Tools(_ context.Context, srv connectors.Server) ([]connectors.Definition, error) {
	server, err := s.request(Request{Server: srv})
	if err == nil {
		err = server.Err
	}
	if err != nil {
		return nil, err
	}
	return server.Tools, nil
}

// Call returns the result of the server, or its error.
func (s *Servers) Call(_ context.Context, srv connectors.Server, tool string, arguments json.RawMessage) (tools.Result, error) {
	server, err := s.request(Request{Server: srv, Tool: tool, Arguments: arguments})
	if err == nil {
		err = server.Err
	}
	if err != nil {
		return tools.Result{}, err
	}
	return server.Result, nil
}

// SignIn gives fetch the link <address>/authorize?state=<n> of a new state n, keeps the grant {"code":<code>} of the
// code it returns by the server's OAuth, and returns the tools of the server.
func (s *Servers) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, error) {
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
	if err != nil {
		return nil, err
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

// Registry is the registry in memory.
type Registry struct {
	mu      sync.Mutex
	entries []connectors.Entry
	err     error
	asked   int
}

var _ connectors.Registry = (*Registry)(nil)

// NewRegistry returns the registry in memory of the active entries, which fails every request with err when it is not
// nil.
func NewRegistry(err error, entries ...connectors.Entry) *Registry {
	return &Registry{entries: entries, err: err}
}

// Asked returns the number of the requests the registry was sent.
func (r *Registry) Asked() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked
}

// Set replaces the entries of the registry.
func (r *Registry) Set(entries ...connectors.Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = entries
}

// Search returns the entries whose name has the words.
func (r *Registry) Search(_ context.Context, words string) ([]connectors.Entry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked++
	if r.err != nil {
		return nil, r.err
	}
	return slices.DeleteFunc(slices.Clone(r.entries), func(e connectors.Entry) bool { return !strings.Contains(e.Name, words) }), nil
}

// Get returns the entry of the name.
func (r *Registry) Get(_ context.Context, name string) (connectors.Entry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked++
	i := slices.IndexFunc(r.entries, func(e connectors.Entry) bool { return e.Name == name })
	switch {
	case r.err != nil:
		return connectors.Entry{}, r.err
	case i < 0:
		return connectors.Entry{}, fmt.Errorf("the registry has no %s", name)
	}
	return r.entries[i], nil
}

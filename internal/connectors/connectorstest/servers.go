package connectorstest

import (
	"context"
	"encoding/json"
	"errors"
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
	// Failure is what the server does instead of answering every request but a sign-in.
	Failure connectors.Failure
	// Renews renews the grant of the server's OAuth, as it was kept, at every request but a sign-in, and fails the
	// request with the renewal's error.
	Renews bool
	// SignInFailure ends a sign-in before its link; a sign-in of a server with Stalls waits for the end of its context
	// instead.
	SignInFailure connectors.Failure
	Stalls        bool
	// SignInEnd ends a sign-in, once its fetch returned the authorization, as a token endpoint that refuses it does.
	SignInEnd connectors.Failure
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

// request keeps the request r and returns the server at its address, or the failure of an address without one.
func (s *Servers) request(r Request) (Server, connectors.Failure) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r)
	server, ok := s.servers[r.Server.URL]
	if !ok {
		return Server{}, connectors.Failure{Kind: connectors.Unreachable, Cause: fmt.Errorf("no server at %s", r.Server.URL)}
	}
	return server, connectors.Failure{}
}

// answer keeps the request r and returns the server at its address, or its failure, or the error of its renewal.
func (s *Servers) answer(ctx context.Context, r Request) (Server, connectors.Failure, error) {
	server, failed := s.request(r)
	if failed.Kind == 0 {
		failed = server.Failure
	}
	if failed.Kind != 0 {
		return Server{}, failed, nil
	}
	if server.Renews {
		err := r.Server.OAuth.Grants.Renew(ctx, func(kept json.RawMessage) (json.RawMessage, error) { return kept, nil })
		return server, failed, err
	}
	return server, failed, nil
}

// Tools returns the first limit tools of the server and how many more it has, or its failure or error.
func (s *Servers) Tools(ctx context.Context, srv connectors.Server, limit int) (connectors.Listing, connectors.Failure, error) {
	server, failed, err := s.answer(ctx, Request{Server: srv})
	return listed(server.Tools, limit), failed, err
}

// listed returns the first limit of the tools and the number of the others.
func listed(tools []connectors.Definition, limit int) connectors.Listing {
	first := min(len(tools), limit)
	return connectors.Listing{Definitions: tools[:first:first], More: len(tools) - first}
}

// Call returns the result of the server, or its failure or error.
func (s *Servers) Call(ctx context.Context, srv connectors.Server, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	server, failed, err := s.answer(ctx, Request{Server: srv, Tool: tool, Arguments: arguments})
	return server.Result, failed, err
}

// SignIn gives fetch the link <address>/authorize?state=<n> of a new state n, keeps the grant {"code":<code>} of the
// code it returns by the server's OAuth, and returns the first limit tools of the server and how many more it has; a
// server with SignInEnd returns it once fetch returned, and keeps no grant.
func (s *Servers) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch, limit int) (connectors.Listing, connectors.Failure, error) {
	if srv.Transport != connectors.StreamableHTTP {
		return connectors.Listing{}, connectors.Failure{Kind: connectors.Refused, Cause: connectors.ErrNoSignIn}, nil
	}
	server, failed := s.request(Request{Server: srv})
	if failed.Kind == 0 {
		failed = server.SignInFailure
	}
	switch {
	case failed.Kind != 0:
		return connectors.Listing{}, failed, nil
	case server.Stalls:
		<-ctx.Done()
		return connectors.Listing{}, connectors.Failure{Kind: connectors.Unreachable, Cause: ctx.Err()}, nil
	}
	s.mu.Lock()
	s.signIns++
	state := strconv.Itoa(s.signIns)
	s.mu.Unlock()
	a, err := fetch(ctx, strings.TrimSuffix(srv.URL, "/")+"/authorize?state="+state, state)
	if _, refused := errors.AsType[connectors.RefusalError](err); refused {
		return connectors.Listing{}, connectors.Failure{Kind: connectors.Answered, Cause: err}, nil
	}
	if err != nil || server.SignInEnd.Kind != 0 {
		return connectors.Listing{}, server.SignInEnd, err
	}
	grant, err := json.Marshal(map[string]string{"code": a.Code})
	if err != nil {
		return connectors.Listing{}, connectors.Failure{}, err
	}
	if err := srv.OAuth.Grants.Keep(ctx, grant); err != nil {
		return connectors.Listing{}, connectors.Failure{}, err
	}
	return listed(server.Tools, limit), connectors.Failure{}, nil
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

package connectorstest

import (
	"cmp"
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
	// Name and Title are who the server says it is.
	Name, Title string
	// Instructions are the usage or workflow instructions the server gives at initialization.
	Instructions string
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
	// Silent is a server whose list changes cannot be heard: its sessions return nil from Changed.
	Silent bool
}

// Request is what a server was sent: the server as Duq reaches it, and for a call the tool and its arguments.
type Request struct {
	Server    connectors.Server
	Tool      string
	Arguments json.RawMessage
}

// Servers are the MCP servers in memory by their address, the requests they were sent, a refused opening among them,
// and the sessions of each: those that are open, and the number opened.
type Servers struct {
	mu       sync.Mutex
	servers  map[string]Server
	requests []Request
	signIns  int
	open     map[string][]*session
	opened   map[string]int
}

var _ connectors.Servers = (*Servers)(nil)

// NewServers returns servers in memory with none at any address.
func NewServers() *Servers {
	return &Servers{servers: map[string]Server{}, open: map[string][]*session{}, opened: map[string]int{}}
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
	return s.at(r.Server.URL)
}

// at returns the server at the address, or the failure of an address without one. The caller holds mu.
func (s *Servers) at(address string) (Server, connectors.Failure) {
	server, ok := s.servers[address]
	if !ok {
		return Server{}, connectors.Failure{Cause: fmt.Errorf("no server at %s", address)}
	}
	return server, connectors.Failure{}
}

// Open opens a session with the server at the address of srv. A server that fails, and an address without a server,
// fail the opening, which is kept as a request without a tool; an opening that is answered is no request.
func (s *Servers) Open(_ context.Context, srv connectors.Server) (connectors.Session, connectors.Failure, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	server, failed := s.at(srv.URL)
	if !failed.Occurred() {
		failed = server.Failure
	}
	if failed.Occurred() {
		s.requests = append(s.requests, Request{Server: srv})
		return nil, failed, nil
	}
	var changed chan struct{}
	if !server.Silent {
		changed = make(chan struct{})
	}
	out := &session{servers: s, server: srv, changed: changed, ended: make(chan struct{})}
	s.open[srv.URL] = append(s.open[srv.URL], out)
	s.opened[srv.URL]++
	return out, connectors.Failure{}, nil
}

// Change has the server at the address say, in every open session of it, that its list changed.
func (s *Servers) Change(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.open[address] {
		if o.changed == nil {
			continue
		}
		close(o.changed)
		o.changed = make(chan struct{})
	}
}

// End has the server at the address end every open session of it.
func (s *Servers) End(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.open[address] {
		o.end()
	}
}

// Sessions returns the number of the sessions of the address that are open: opened and not closed.
func (s *Servers) Sessions(address string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.open[address])
}

// Opened returns the number of the sessions of the address that were opened.
func (s *Servers) Opened(address string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opened[address]
}

// session is a session with a server in memory, as Duq reaches it. The mu of its servers guards changed.
type session struct {
	servers *Servers
	server  connectors.Server
	changed chan struct{}
	ended   chan struct{}
	once    sync.Once
}

var (
	_ connectors.Session    = (*session)(nil)
	_ connectors.Instructed = (*session)(nil)
)

// Introduction returns who the server says it is.
func (o *session) Introduction() (name, title string) {
	o.servers.mu.Lock()
	defer o.servers.mu.Unlock()
	server := o.servers.servers[o.server.URL]
	return server.Name, cmp.Or(server.Title, server.Name)
}

// Instructions returns the usage or workflow instructions the server gives, or empty.
func (o *session) Instructions() string {
	o.servers.mu.Lock()
	defer o.servers.mu.Unlock()
	return strings.TrimSpace(o.servers.servers[o.server.URL].Instructions)
}

// errEnded is the cause of the failure of a request in a session that ended.
var errEnded = errors.New("the session ended")

// answer keeps the request of the tool, or of the list for none, and returns the server at the session's address, or
// its failure, or the error of its renewal. An ended session answers none, and a refusal ends the session.
func (o *session) answer(ctx context.Context, tool string, arguments json.RawMessage) (Server, connectors.Failure, error) {
	server, failed := o.servers.request(Request{Server: o.server, Tool: tool, Arguments: arguments})
	select {
	case <-o.ended:
		return Server{}, connectors.Failure{Cause: errEnded}, nil
	default:
	}
	if !failed.Occurred() {
		failed = server.Failure
	}
	switch {
	case failed.Refused:
		o.end()
		return Server{}, failed, nil
	case failed.Occurred():
		return Server{}, failed, nil
	case server.Renews:
		err := o.server.OAuth.Grants.Renew(ctx, func(kept json.RawMessage) (json.RawMessage, error) { return kept, nil })
		return server, failed, err
	}
	return server, failed, nil
}

// Tools returns the tools of the server, or the server's failure or error.
func (o *session) Tools(ctx context.Context) ([]connectors.Definition, connectors.Failure, error) {
	server, failed, err := o.answer(ctx, "", nil)
	return server.Tools, failed, err
}

// Call returns the result of the server, or its failure or error.
func (o *session) Call(ctx context.Context, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	server, failed, err := o.answer(ctx, tool, arguments)
	return server.Result, failed, err
}

// Changed returns the channel the server's next word that its list changed closes.
func (o *session) Changed() <-chan struct{} {
	o.servers.mu.Lock()
	defer o.servers.mu.Unlock()
	return o.changed
}

// Ended returns the channel the end of the session closes.
func (o *session) Ended() <-chan struct{} { return o.ended }

// end ends the session.
func (o *session) end() { o.once.Do(func() { close(o.ended) }) }

// Close ends the session, which is open no more.
func (o *session) Close() {
	o.servers.mu.Lock()
	defer o.servers.mu.Unlock()
	o.end()
	o.servers.open[o.server.URL] = slices.DeleteFunc(o.servers.open[o.server.URL], func(other *session) bool { return other == o })
}

// SignIn gives fetch the link <address>/authorize?state=<n> of a new state n, keeps the grant {"code":<code>} of the
// code it returns by the server's OAuth, and returns the tools of the server; a server with SignInEnd returns it once
// fetch returned, and keeps no grant.
func (s *Servers) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	if srv.Transport != connectors.StreamableHTTP {
		return nil, connectors.Failure{Refused: true, Cause: connectors.ErrNoSignIn}, nil
	}
	server, failed := s.request(Request{Server: srv})
	if !failed.Occurred() {
		failed = server.SignInFailure
	}
	switch {
	case failed.Occurred():
		return nil, failed, nil
	case server.Stalls:
		<-ctx.Done()
		return nil, connectors.Failure{Cause: ctx.Err()}, nil
	}
	s.mu.Lock()
	s.signIns++
	state := strconv.Itoa(s.signIns)
	s.mu.Unlock()
	a, err := fetch(ctx, strings.TrimSuffix(srv.URL, "/")+"/authorize?state="+state, state)
	if _, refused := errors.AsType[connectors.RefusalError](err); refused {
		return nil, connectors.Failure{Cause: err}, nil
	}
	if err != nil || server.SignInEnd.Occurred() {
		return nil, server.SignInEnd, err
	}
	grant, err := json.Marshal(map[string]string{"code": a.Code})
	if err != nil {
		return nil, connectors.Failure{}, err
	}
	if err := srv.OAuth.Grants.Keep(ctx, grant); err != nil {
		return nil, connectors.Failure{}, err
	}
	return server.Tools, connectors.Failure{}, nil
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

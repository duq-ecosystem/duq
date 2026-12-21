package manager

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// SignIns are the sign-ins to MCP servers under way, kept in memory only, and what a sign-in needs: the public
// address of Duq, the time a sign-in may take to give its link and in all, and tell, which sends the owner a text in
// the default channel.
type SignIns struct {
	publicURL string
	start     time.Duration
	timeout   time.Duration
	tell      func(ctx context.Context, text string)

	mu sync.Mutex
	// states holds, by the state of its link, where the callback of a sign-in under way gives what it was sent.
	states map[string]chan callback
	// under holds the sign-in under way of a connector, by the connector's name.
	under map[string]*signIn
}

// callback is what the authorization server sent to the redirect address: an authorization, or the error it gave.
type callback struct {
	authorization connectors.Authorization
	err           error
}

// NewSignIns returns the sign-ins of Duq at the public address publicURL, or of an installation without one when it
// is empty, each ended when it gave no link after start or did not end after timeout, that tell the owner their end
// by tell.
func NewSignIns(publicURL string, start, timeout time.Duration, tell func(ctx context.Context, text string)) *SignIns {
	return &SignIns{
		publicURL: publicURL, start: start, timeout: timeout, tell: tell, states: map[string]chan callback{},
		under: map[string]*signIn{},
	}
}

// signIn is one sign-in under way.
type signIn struct {
	// stop ends the sign-in.
	stop context.CancelFunc
	once sync.Once
	// ready is closed when the sign-in gave its link, or ended before one with the answer.
	ready  chan struct{}
	link   string
	answer string
	// states are the states of its links, and failed the error its fetch ended with, guarded by the SignIns' mu.
	states []string
	failed error
}

// give sets the link or the answer of the sign-in once.
func (p *signIn) give(link, answer string) {
	p.once.Do(func() {
		p.link, p.answer = link, answer
		close(p.ready)
	})
}

// ended reports whether the sign-in p ends before it gave a link.
func (p *signIn) ended() bool {
	select {
	case <-p.ready:
		return false
	default:
		return true
	}
}

// fetch returns the fetch of the sign-in p: it keeps the state of the link, gives p the link, and waits for the
// callback of the state or the end of ctx. The SDK asks again within the same session after a fetch that failed, as
// it falls back from server/discover to initialize: a fetch after one that failed fails with its error at once.
func (s *SignIns) fetch(p *signIn) connectors.Fetch {
	return func(ctx context.Context, link string) (connectors.Authorization, error) {
		u, err := url.Parse(link)
		if err != nil {
			return connectors.Authorization{}, err
		}
		state := u.Query().Get("state")
		got := make(chan callback, 1)
		s.mu.Lock()
		failed := p.failed
		if failed == nil {
			s.states[state] = got
			p.states = append(p.states, state)
		}
		s.mu.Unlock()
		if failed != nil {
			return connectors.Authorization{}, failed
		}
		p.give(link, "")
		var c callback
		select {
		case c = <-got:
		case <-ctx.Done():
			c.err = ctx.Err()
		}
		s.mu.Lock()
		p.failed = c.err
		s.mu.Unlock()
		return c.authorization, c.err
	}
}

// join returns the sign-in under way of the connector name, or a new one with the context it runs in, made of ctx
// without its end, and reports whether it is new.
func (s *SignIns) join(ctx context.Context, name string) (*signIn, context.Context, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.under[name]; ok {
		return p, nil, false
	}
	signing, stop := context.WithCancel(context.WithoutCancel(ctx))
	p := &signIn{stop: stop, ready: make(chan struct{})}
	s.under[name] = p
	return p, signing, true
}

// forget ends the sign-in under way of the connector name, if there is one.
func (s *SignIns) forget(name string) {
	s.mu.Lock()
	p, ok := s.under[name]
	s.mu.Unlock()
	if ok {
		p.stop()
		s.end(name, p)
	}
}

// end forgets the sign-in p of the connector name and its states.
func (s *SignIns) end(name string, p *signIn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.under[name] == p {
		delete(s.under, name)
	}
	for _, state := range p.states {
		delete(s.states, state)
	}
}

// begin starts a sign-in to the server of c, at its connection or, again, at a call of a tool, or joins the one under
// way, and returns the answer of the request that asked for it: the link, or the end of a sign-in that ended before
// one.
func (m *Manager) begin(ctx context.Context, c connectors.Connector, again bool) (string, error) {
	p, signing, started := m.signIns.join(ctx, c.Name)
	if started {
		go m.signIn(signing, c, again, p)
	}
	select {
	case <-p.ready:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if p.link == "" {
		return p.answer, nil
	}
	asks := " asks for a sign-in. The owner opens: "
	if again {
		asks = " asks for a sign-in again. The owner opens: "
	}
	return c.Title + asks + p.link, nil
}

// errLate is the end of a sign-in that gave no link within the sign-ins' start.
var errLate = errors.New("its sign-in did not start in time")

// signIn runs the sign-in p to the server of c within the sign-in's time, ending it with errLate when it gave no link
// within the start. It tells the owner its end when it gave a link, and otherwise gives its end to the request that
// started it, dropping a connection that did not sign in.
func (m *Manager) signIn(ctx context.Context, c connectors.Connector, again bool, p *signIn) {
	started, late := context.WithCancelCause(ctx)
	defer late(nil)
	starting, stop := context.WithTimeout(started, m.signIns.start)
	defer stop()
	context.AfterFunc(starting, func() {
		if p.ended() {
			late(errLate)
		}
	})
	signing, cancel := context.WithTimeout(started, m.signIns.timeout)
	defer cancel()
	text, err := m.signedIn(signing, c, again, p)
	m.signIns.end(c.Name, p)
	linked := !p.ended()
	var refused refusal
	switch {
	case errors.As(err, &refused):
		text = c.Title + " did not sign in: " + refused.Error()
	case errors.Is(context.Cause(signing), errLate):
		text = c.Title + " did not sign in: " + errLate.Error()
	case err != nil && linked && signing.Err() != nil:
		text = c.Title + " was not signed in to: the link is no longer good. Ask Duq to connect it again."
	case err != nil:
		text = c.Title + " did not sign in: " + err.Error()
	}
	if linked {
		m.signIns.tell(ctx, text)
		return
	}
	if err != nil && !again {
		if err := m.drop(ctx, c.Name); err != nil {
			text = c.Title + " did not sign in: " + err.Error()
		}
	}
	p.give("", text)
}

// signedIn signs in to the server of c by p and returns the text of its end.
func (m *Manager) signedIn(ctx context.Context, c connectors.Connector, again bool, p *signIn) (string, error) {
	s, err := m.vault.server(ctx, c)
	if err != nil {
		return "", err
	}
	s.OAuth = m.vault.oauth(c.Name, nil)
	definitions, err := m.client.SignIn(ctx, s, m.signIns.fetch(p))
	switch {
	case err != nil:
		return "", err
	case again:
		return c.Title + " is signed in.", nil
	default:
		return m.connected(ctx, c, definitions)
	}
}

// ServeHTTP serves the callback of the sign-ins: it gives the sign-in of the state, once, what the authorization
// server sent, and tells the owner's browser where to go on.
func (s *SignIns) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	s.mu.Lock()
	got, ok := s.states[state]
	delete(s.states, state)
	s.mu.Unlock()
	if !ok {
		page(w, http.StatusNotFound, "This sign-in link is no longer good. Ask Duq to connect the server again.")
		return
	}
	if e := q.Get("error"); e != "" {
		// The error codes of RFC 6749 §4.1.2.1; another error is not repeated to the owner.
		if !slices.Contains([]string{
			"invalid_request", "unauthorized_client", "access_denied", "unsupported_response_type", "invalid_scope",
			"server_error", "temporarily_unavailable",
		}, e) {
			e = "invalid_request"
		}
		err := refusal(e)
		got <- callback{err: err}
		page(w, http.StatusOK, "Not signed in: "+err.Error()+". Return to the chat with Duq.")
		return
	}
	got <- callback{authorization: connectors.Authorization{Code: q.Get("code"), State: state, Iss: q.Get("iss")}}
	page(w, http.StatusOK, "Signed in. Return to the chat with Duq.")
}

// refusal is the error an authorization server sent to the redirect address.
type refusal string

func (r refusal) Error() string {
	return "the service refused: " + string(r)
}

// page answers the owner's browser with the status and the text.
func page(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if _, err := io.WriteString(w, text); err != nil { //nolint:gosec // G705: plain text the browser does not sniff.
		panic(http.ErrAbortHandler)
	}
}

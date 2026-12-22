package manager

import (
	"context"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// SignIns are the sign-ins to MCP servers under way, kept in memory only, each ended when the core stops.
type SignIns struct {
	// run is the context made of the core's that every sign-in runs in, and stop ends it.
	run  context.Context //nolint:containedctx // the core's run, given once, outlives every request that begins a sign-in.
	stop context.CancelFunc
	// running waits for the goroutine of every sign-in.
	running sync.WaitGroup
	mu      sync.Mutex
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

// NewSignIns returns the sign-ins of the core that runs in run, each ended, telling nothing, when run ends or the
// sign-ins are closed.
func NewSignIns(run context.Context) *SignIns {
	run, stop := context.WithCancel(run)
	return &SignIns{run: run, stop: stop, states: map[string]chan callback{}, under: map[string]*signIn{}}
}

// Close ends every sign-in under way and returns after the last ended.
func (s *SignIns) Close() {
	s.stop()
	s.running.Wait()
}

// signIn is one sign-in under way.
type signIn struct {
	// stop ends the sign-in and releases its context.
	stop context.CancelFunc
	once sync.Once
	// ready is closed when the sign-in gave its link, or ended before one with the answer or the core's error err;
	// done when it returned.
	ready, done chan struct{}
	link        string
	answer      string
	err         error
	// states are the states of its links, guarded by the SignIns' mu.
	states []string
}

// give sets the link, or the answer and the core's error, of the sign-in once.
func (s *signIn) give(link, answer string, err error) {
	s.once.Do(func() {
		s.link, s.answer, s.err = link, answer, err
		close(s.ready)
	})
}

// linked reports whether the sign-in s gave a link: until s ends, only its link makes it ready.
func (s *signIn) linked() bool {
	select {
	case <-s.ready:
		return true
	default:
		return false
	}
}

// fetch returns the fetch of the sign-in p: it keeps the state of the link, gives p the link, and waits for the
// callback of the state or the end of ctx.
func (s *SignIns) fetch(p *signIn) connectors.Fetch {
	return func(ctx context.Context, link, state string) (connectors.Authorization, error) {
		got := make(chan callback, 1)
		s.mu.Lock()
		s.states[state] = got
		p.states = append(p.states, state)
		s.mu.Unlock()
		p.give(link, "", nil)
		select {
		case c := <-got:
			return c.authorization, c.err
		case <-ctx.Done():
			return connectors.Authorization{}, ctx.Err()
		}
	}
}

// join returns the sign-in under way of the connector name, or a new one with the context it runs in, made of the
// core's, and reports whether it is new.
func (s *SignIns) join(name string) (*signIn, context.Context, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.under[name]; ok {
		return p, nil, false
	}
	signing, stop := context.WithCancel(s.run)
	p := &signIn{stop: stop, ready: make(chan struct{}), done: make(chan struct{})}
	s.under[name] = p
	return p, signing, true
}

// forget ends the sign-in under way of the connector name, if there is one, and waits for its end.
func (s *SignIns) forget(name string) {
	s.mu.Lock()
	p, ok := s.under[name]
	s.mu.Unlock()
	if ok {
		p.stop()
		s.end(name, p)
		<-p.done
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

// take returns where the sign-in of the state gives what it was sent, once, and whether the state was known.
func (s *SignIns) take(state string) (chan callback, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	got, ok := s.states[state]
	delete(s.states, state)
	return got, ok
}

// Authorize gives the sign-in of the state, once, the authorization, and reports whether the state was known.
func (s *SignIns) Authorize(state string, a connectors.Authorization) bool {
	got, ok := s.take(state)
	if ok {
		got <- callback{authorization: a}
	}
	return ok
}

// Refuse gives the sign-in of the state, once, the error code and the description the authorization server sent, and
// reports whether the state was known.
func (s *SignIns) Refuse(state, code, description string) bool {
	got, ok := s.take(state)
	if ok {
		got <- callback{err: connectors.RefusalError{Code: code, Description: description}}
	}
	return ok
}

// signInFor is what a sign-in is for: the words that ask the owner to open its link, the end of a sign-in that
// succeeded with the definitions of the server's tools, and what a sign-in that failed undoes, nothing when nil.
type signInFor struct {
	asks   string
	end    func(ctx context.Context, definitions []connectors.Definition) (said, error)
	failed func(ctx context.Context) error
}

// connecting is the sign-in of the connection of c: it keeps the server's tools, and a failed one drops c.
func (m *Manager) connecting(c connectors.Connector) signInFor {
	return signInFor{
		asks: " asks for a sign-in. The owner opens: ",
		end: func(ctx context.Context, definitions []connectors.Definition) (said, error) {
			return m.connected(ctx, c, definitions)
		},
		failed: func(ctx context.Context) error { return m.drop(ctx, c.Name) },
	}
}

// calling is the sign-in, again, of the connected c at a call of its tool: it only says c is signed in.
func calling(c connectors.Connector) signInFor {
	return signInFor{
		asks: " asks for a sign-in again. The owner opens: ",
		end: func(context.Context, []connectors.Definition) (said, error) {
			return said{theirs(c.Title), ours(" is signed in.")}, nil
		},
	}
}

// begin starts the sign-in for f to the server of c, or joins the one under way, and returns the answer of the
// request that asked for it: the link, or the end of a sign-in that ended before one.
func (m *Manager) begin(ctx context.Context, c connectors.Connector, f signInFor) (string, error) { //nolint:contextcheck // a sign-in outlives the request that began it and ends with the core.
	p, signing, started := m.signIns.join(c.Name)
	if started {
		m.signIns.running.Go(func() { m.signIn(signing, c, f, p) })
	}
	select {
	case <-p.ready:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if p.link == "" {
		return p.answer, p.err
	}
	return c.Title + f.asks + p.link, nil
}

// signIn runs the sign-in p to the server of c within its bounds, then the end of f outside them, tells its end, and
// releases its context ctx when it returns. A sign-in ended by forget or by the core's stop, which cancel ctx, gives
// no notice, and tells a request that waits for its link that it was stopped.
func (m *Manager) signIn(ctx context.Context, c connectors.Connector, f signInFor, p *signIn) {
	defer close(p.done)
	defer p.stop()
	definitions, failed, err := m.bounded(ctx, c, p)
	text := failed
	if failed == nil && err == nil {
		text, err = f.end(ctx, definitions)
	}
	m.signIns.end(c.Name, p)
	if ctx.Err() != nil {
		p.give("", c.Title+" did not sign in: its sign-in was stopped", nil)
		return
	}
	m.told(ctx, c, f, p, text, failed != nil, err)
}

// bounded runs the sign-in p to the server of c in ctx within the sign-in's time, ending it when it gave no link
// within the start, and returns the definitions of the server's tools, the text of the server's failure, or the core's
// error.
func (m *Manager) bounded(ctx context.Context, c connectors.Connector, p *signIn) (definitions []connectors.Definition, failed said, err error) {
	signing, cancel := context.WithTimeout(ctx, m.config.SignInTimeout)
	defer cancel()
	start, started := context.WithTimeout(signing, m.config.SignInStart)
	defer started()
	context.AfterFunc(start, func() {
		if !p.linked() {
			cancel()
		}
	})
	definitions, signedOut, err := m.signedIn(signing, c, p)
	if signedOut != nil {
		return nil, signInEnd(signing, c, p.linked(), signedOut), err
	}
	return definitions, nil, err
}

// told tells the end of the sign-in p to the server of c: as a notice when it gave a link, framed and in a context the
// core's stop does not end, so that a kept sign-in is always told, and otherwise to the request that started it, as
// it is. The core's error err undoes nothing and is told as Duq's failure; text is told otherwise, after what f undoes
// when the server failed, or the core's error of the undoing in its place.
func (m *Manager) told(ctx context.Context, c connectors.Connector, f signInFor, p *signIn, text said, failed bool, err error) {
	switch {
	case err != nil && p.linked():
		failure := said{ours("Duq failed while signing in to "), theirs(c.Title), ours(": " + err.Error())}
		m.notify(context.WithoutCancel(ctx), failure.framed(m.config.Text))
	case err != nil:
		p.give("", "", err)
	case p.linked():
		m.notify(context.WithoutCancel(ctx), text.framed(m.config.Text))
	case failed && f.failed != nil:
		if err := f.failed(ctx); err != nil {
			p.give("", "", err)
			return
		}
		p.give("", text.plain(), nil)
	default:
		p.give("", text.plain(), nil)
	}
}

// signInEnd returns the text of a sign-in to the server of c in signing that failed with failed, and gave a link
// when linked.
func signInEnd(signing context.Context, c connectors.Connector, linked bool, failed error) said {
	text := said{theirs(c.Title)}
	var refused connectors.RefusalError
	switch {
	case errors.As(failed, &refused):
		text = append(text, ours(" did not sign in: the authorization server refused with the error "), theirs(refused.Code))
		if refused.Description != "" {
			text = append(text, ours(" and the description "), theirs(refused.Description))
		}
		return text
	case errors.Is(failed, connectors.ErrNoSignIn):
		return append(text, ours(" asks for a sign-in over a transport Duq cannot sign in over."))
	case signing.Err() != nil && !linked:
		return append(text, ours(" did not sign in: its sign-in did not start in time"))
	case signing.Err() != nil:
		return append(text, ours(" was not signed in to: the sign-in was not finished in time, and its link is no longer good."))
	}
	return append(text, ours(" did not sign in: "), theirs(failed.Error()))
}

// signedIn signs in to the server of c by p and returns the definitions of the server's tools, or the server's
// failure, or the core's error.
func (m *Manager) signedIn(ctx context.Context, c connectors.Connector, p *signIn) (definitions []connectors.Definition, failed, err error) {
	s, err := m.vault.server(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	s.OAuth = m.vault.oauth(c.Name, nil)
	definitions, err = m.client.SignIn(ctx, s, m.signIns.fetch(p))
	failed, err = apart(err)
	return definitions, failed, err
}

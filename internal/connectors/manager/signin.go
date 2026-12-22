package manager

import (
	"context"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// SignIns are the exchanges of the sign-ins to MCP servers under way in this process, each ended when the core stops.
// That a sign-in began is kept by the store of connectors, not here.
type SignIns struct {
	// run is the context made of the core's that every exchange runs in, and stop ends it.
	run  context.Context //nolint:containedctx // the core's run, given once, outlives every request that begins a sign-in.
	stop context.CancelFunc
	// running waits for the goroutine of every exchange.
	running sync.WaitGroup
	mu      sync.Mutex
	// under holds the exchange under way of a connector, by the connector's name.
	under map[string]*signIn
}

// NewSignIns returns the sign-ins of the core that runs in run, each ended, telling nothing, when run ends or the
// sign-ins are closed.
func NewSignIns(run context.Context) *SignIns {
	run, stop := context.WithCancel(run)
	return &SignIns{run: run, stop: stop, under: map[string]*signIn{}}
}

// Close ends every exchange under way and returns after the last ended.
func (s *SignIns) Close() {
	s.stop()
	s.running.Wait()
}

// signIn is the exchange of one sign-in under way.
type signIn struct {
	// stop ends the exchange and releases its context.
	stop context.CancelFunc
	once sync.Once
	// ready is closed when the exchange gave its link, or ended before one with the answer or the core's error err;
	// done when it returned. The link is read once ready is closed or the exchange has returned.
	ready, done chan struct{}
	link        string
	answer      string
	err         error
}

// give sets the link, or the answer and the core's error, of the exchange once.
func (s *signIn) give(link, answer string, err error) {
	s.once.Do(func() {
		s.link, s.answer, s.err = link, answer, err
		close(s.ready)
	})
}

// join returns the exchange under way of the connector name, or a new one, which run runs in a context made of the
// core's.
func (s *SignIns) join(name string, run func(context.Context, *signIn)) *signIn {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.under[name]
	if !ok {
		signing, stop := context.WithCancel(s.run)
		p = &signIn{stop: stop, ready: make(chan struct{}), done: make(chan struct{})}
		s.under[name] = p
		s.running.Go(func() { run(signing, p) })
	}
	return p
}

// forget stops the exchange under way of the connector name, if there is one, and waits for its end.
func (s *SignIns) forget(name string) {
	s.mu.Lock()
	p, ok := s.under[name]
	s.mu.Unlock()
	if ok {
		p.stop()
		<-p.done
	}
}

// end takes out the exchange of the connector name, which has kept its outcome.
func (s *SignIns) end(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.under, name)
}

// begin starts the exchange of the sign-in to the server of c, kept or not when its connection began, or joins the one
// under way, and returns the answer of the request that asked for it: the link, or the end of an exchange that ended
// before one. A connected c signs in again.
func (m *Manager) begin(ctx context.Context, c connectors.Connector, kept bool) (string, error) {
	p := m.signIns.join(c.Name, func(signing context.Context, p *signIn) { m.signIn(signing, c, kept, p) }) //nolint:contextcheck // a sign-in outlives the request that began it and ends with the core.
	select {
	case <-p.ready:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	switch {
	case p.link == "":
		return unlessRemoved(c.Name, p.answer, p.err)
	case c.Connected:
		return c.Title + " asks for a sign-in again. The owner opens: " + p.link, nil
	}
	return c.Title + " asks for a sign-in. The owner opens: " + p.link, nil
}

// signIn runs the exchange p of the sign-in to the server of c and keeps its outcome, once, while a removal of c still
// waits for p: the tools of a server it connected, or that the sign-in whose link was given ended. What follows an
// exchange that succeeded runs past the core's stop. An exchange the core's stop or the removal of c ended keeps and
// tells nothing: a sign-in it leaves begun is ended when the core starts. The end is told as a notice when the
// exchange gave a link, framed, and otherwise to the request that began it, as it is; the core's error as Duq's failure.
func (m *Manager) signIn(ctx context.Context, c connectors.Connector, kept bool, p *signIn) {
	defer close(p.done)
	defer p.stop()
	definitions, text, err := m.exchange(ctx, c, kept, p)
	after, linked, ok := context.WithoutCancel(ctx), p.link != "", text == nil && err == nil
	switch {
	case ok && c.Connected:
		text, err = said{theirs(c.Title), ours(" is signed in.")}, m.store.SetSigningIn(after, c.Name, false)
	case ok:
		text, err = m.connected(after, c, kept, definitions)
	case ctx.Err() != nil:
		text, err, linked = said{theirs(c.Title), ours(" did not sign in: its sign-in was stopped")}, nil, false
	case linked:
		err = errors.Join(err, m.store.SetSigningIn(after, c.Name, false))
	case err == nil:
		// The exchange leaves the table first: the removal of c waits for the exchange under way.
		m.signIns.end(c.Name)
		err = m.unkeep(after, c, kept)
	}
	m.signIns.end(c.Name)
	switch {
	case err != nil && linked:
		text = said{ours("Duq failed while signing in to "), theirs(c.Title), ours(": " + err.Error())}
	case err != nil:
		text = nil
	}
	if linked {
		m.notify(after, text.framed(m.config.Text))
	}
	p.give("", text.plain(), err)
}

// exchange signs in to the server of c by p within the sign-in's time, ended when it gave no link within the start, and
// returns the definitions of the server's tools, the text of the server's failure, or the core's error. Once the return
// holds the wait of the link, it keeps that the sign-in began, and only then gives p the link; the store's error ends
// the exchange as the core's.
func (m *Manager) exchange(ctx context.Context, c connectors.Connector, kept bool, p *signIn) (definitions []connectors.Definition, failed said, err error) {
	signing, cancel := context.WithTimeout(ctx, m.config.SignInTimeout)
	defer cancel()
	start, started := context.WithTimeout(signing, m.config.SignInStart)
	defer started()
	linked := context.AfterFunc(start, cancel)
	s, err := m.vault.server(signing, c)
	if err != nil {
		return nil, nil, err
	}
	s.OAuth = m.vault.oauth(c.Name, nil)
	var begun error
	definitions, err = m.client.SignIn(signing, s, func(ctx context.Context, link, state string) (connectors.Authorization, error) {
		return m.ret.Await(ctx, state, func() error {
			if begun = m.begun(ctx, c, kept); begun == nil {
				linked()
				p.give(link, "", nil)
			}
			return begun
		})
	})
	signedOut, err := apart(err)
	switch {
	case begun != nil:
		return nil, nil, begun
	case signedOut != nil:
		return nil, signInEnd(signing, c, p.link != "", signedOut), nil
	}
	return definitions, nil, err
}

// signInEnd returns the text of a sign-in to the server of c in signing that failed with failed, and gave a link when
// linked.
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

// begun keeps that a sign-in to the server of c began: with c itself, not connected, when c was not kept.
func (m *Manager) begun(ctx context.Context, c connectors.Connector, kept bool) error {
	c.SigningIn = true
	if err := m.keep(ctx, c, kept); err != nil {
		return err
	}
	return m.store.SetSigningIn(ctx, c.Name, true)
}

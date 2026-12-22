package manager

import (
	"context"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// SignIns are the waits of the sign-ins to MCP servers under way in this process, each ended when the core stops or
// its connector is removed. That a sign-in is under way, and its link, are kept by the store of connectors, not here.
type SignIns struct {
	// run is the context made of the core's that every wait runs in, and stop ends it.
	run  context.Context //nolint:containedctx // the core's run, given once, outlives every request that begins a sign-in.
	stop context.CancelFunc
	// running waits for the goroutine of every wait.
	running sync.WaitGroup
	// one lets one sign-in begin at a time: the next reads the link the one before it kept.
	one sync.Mutex
	mu  sync.Mutex
	// stops holds what ends the last wait of a connector and returns once it ended, by the connector's name.
	stops map[string]context.CancelFunc
}

// NewSignIns returns the sign-ins of the core that runs in run, each ended, telling nothing, when run ends or the
// sign-ins are closed.
func NewSignIns(run context.Context) *SignIns {
	run, stop := context.WithCancel(run)
	return &SignIns{run: run, stop: stop, stops: map[string]context.CancelFunc{}}
}

// Close ends every wait under way and returns after the last ended.
func (s *SignIns) Close() {
	s.stop()
	s.running.Wait()
}

// replace ends the last wait of the connector name, returns once it ended, and keeps stop as what ends its next one.
func (s *SignIns) replace(name string, stop context.CancelFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if last, ok := s.stops[name]; ok {
		last()
	}
	s.stops[name] = stop
}

// began is what a sign-in answers the request that began it: the text with its link, then its end before one.
type began struct {
	text string
	err  error
}

// asks returns the text that gives the owner the link of the sign-in under way to the server of c.
func asks(c connectors.Connector) string {
	if c.Connected {
		return c.Title + " asks for a sign-in again. The owner opens: " + c.SignIn
	}
	return c.Title + " asks for a sign-in. The owner opens: " + c.SignIn
}

// begin answers with the link of the sign-in under way to the server of c, or begins one, c kept or not when its
// connection began, and answers with its link or with its end before one.
func (m *Manager) begin(ctx context.Context, c connectors.Connector, kept bool) (string, error) { //nolint:contextcheck // a sign-in outlives the request that began it and ends with the core.
	m.signIns.one.Lock()
	defer m.signIns.one.Unlock()
	if now, err := m.store.Get(ctx, c.Name); err == nil && now.SignIn != "" {
		return asks(now), nil
	} else if err != nil && !errors.Is(err, connectors.ErrNotFound) {
		return "", err
	}
	signing, stop := context.WithCancel(m.signIns.run)
	first, done := make(chan began, 2), make(chan struct{})
	m.signIns.replace(c.Name, func() {
		stop()
		<-done
	})
	m.signIns.running.Go(func() {
		defer close(done)
		defer stop()
		m.signIn(signing, c, kept, first)
	})
	select {
	case b := <-first:
		return unlessRemoved(c.Name, b.text, b.err)
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// signIn signs in to the server of c and keeps the outcome, once: the tools of a server it connected, or that the
// sign-in whose link was given ended. What follows a sign-in that succeeded runs past the core's stop. A sign-in the
// core's stop or the removal of c ended keeps and tells nothing, and answers the request that still waits for it: a
// link it left kept is ended when the core starts.
func (m *Manager) signIn(ctx context.Context, c connectors.Connector, kept bool, first chan<- began) {
	definitions, linked, text, err := m.exchange(ctx, c, kept, first)
	after, ok := context.WithoutCancel(ctx), text == nil && err == nil
	switch {
	case ok && c.Connected:
		text, err = said{theirs(c.Title), ours(" is signed in.")}, m.store.SetSignIn(after, c.Name, "")
	case ok:
		text, err = m.connected(after, c, kept || linked, definitions)
	case ctx.Err() != nil:
		first <- began{text: c.Title + " did not sign in: its sign-in was stopped"}
		return
	case linked:
		err = errors.Join(err, m.store.SetSignIn(after, c.Name, ""))
	case err == nil && kept && !c.Connected:
		err = m.drop(after, c.Name)
	}
	m.told(after, c, first, linked, text, err)
}

// told tells the end of a sign-in to the server of c: as a notice when its link was given, framed, and otherwise to
// the request that waits on first, as it is. The core's error err is told as Duq's failure, and text otherwise.
func (m *Manager) told(ctx context.Context, c connectors.Connector, first chan<- began, linked bool, text said, err error) {
	switch {
	case err != nil && linked:
		m.notify(ctx, said{ours("Duq failed while signing in to "), theirs(c.Title), ours(": " + err.Error())}.framed(m.config.Text))
	case err != nil:
		first <- began{err: err}
	case linked:
		m.notify(ctx, text.framed(m.config.Text))
	default:
		first <- began{text: text.plain()}
	}
}

// exchange signs in to the server of c within the sign-in's time, ended when it gave no link within the start, and
// returns the definitions of the server's tools, whether a link was given, the text of the server's failure or of
// the end of the sign-in's time, or the core's error. Once the return holds the wait of the link, it keeps the link,
// with c when c was not kept, and only then gives it to the request that waits on first; a store that fails then ends
// the exchange with its error.
func (m *Manager) exchange(ctx context.Context, c connectors.Connector, kept bool, first chan<- began) (definitions []connectors.Definition, linked bool, failed said, err error) {
	signing, cancel := context.WithTimeout(ctx, m.config.SignInTimeout)
	defer cancel()
	start, started := context.WithTimeout(signing, m.config.SignInStart)
	defer started()
	given := context.AfterFunc(start, cancel)
	s, err := m.vault.server(signing, c)
	if err != nil {
		return nil, false, nil, err
	}
	s.OAuth = m.vault.oauth(c.Name, nil)
	var begun error
	definitions, signedOut, err := m.client.SignIn(signing, s, func(ctx context.Context, link, state string) (connectors.Authorization, error) {
		return m.ret.Await(ctx, state, func() {
			if begun = m.keep(ctx, c, kept); begun == nil {
				begun = m.store.SetSignIn(ctx, c.Name, link)
			}
			if begun != nil {
				cancel()
				return
			}
			given()
			linked, c.SignIn = true, link
			first <- began{text: asks(c)}
		})
	})
	switch {
	case begun != nil:
		return nil, false, nil, begun
	case signedOut.Kind != 0 || err != nil && signing.Err() != nil:
		return nil, linked, signInEnd(signing, c, linked, signedOut.Cause), nil
	}
	return definitions, linked, nil, err
}

// signInEnd returns the text of a sign-in to the server of c in signing that the server failed with failed, or that
// the end of signing ended, and gave a link when linked.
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

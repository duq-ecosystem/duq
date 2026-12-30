package manager

import (
	"context"
	"errors"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/said"
)

// SignIns are the waits of the sign-ins to MCP servers under way in this process, each ended when the core stops or
// its connector is removed. That a sign-in is under way, and its link, are kept by the store of connectors, not here.
type SignIns struct {
	// run is the context made of the core's that every wait runs in, and stop ends it.
	run  context.Context //nolint:containedctx // the core's run, given once, outlives every request that begins a sign-in.
	stop context.CancelFunc
	// running waits for the goroutine of every wait.
	running sync.WaitGroup
	mu      sync.Mutex
	// waits holds, for each wait under way, the name of its connector; a wait that ended is not in it.
	waits map[*wait]string
}

// wait is a wait under way: stop ends it, and done is closed once it ended.
type wait struct {
	stop context.CancelFunc
	done chan struct{}
}

// NewSignIns returns the sign-ins of the core that runs in run, each ended, telling nothing, when run ends or the
// sign-ins are closed.
func NewSignIns(run context.Context) *SignIns {
	run, stop := context.WithCancel(run)
	return &SignIns{run: run, stop: stop, waits: map[*wait]string{}}
}

// Close ends every wait under way and returns after the last ended.
func (s *SignIns) Close() {
	s.stop()
	s.running.Wait()
}

// start runs signIn as a wait of the connector name, in a context that ends with the wait, and holds the wait until
// signIn returned.
func (s *SignIns) start(name string, signIn func(context.Context)) {
	ctx, stop := context.WithCancel(s.run)
	w := &wait{stop: stop, done: make(chan struct{})}
	s.mu.Lock()
	s.waits[w] = name
	s.mu.Unlock()
	s.running.Go(func() {
		defer close(w.done)
		defer func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			delete(s.waits, w)
		}()
		defer stop()
		signIn(ctx)
	})
}

// end ends every wait of the connector name and returns once they ended.
func (s *SignIns) end(name string) {
	s.mu.Lock()
	var waits []*wait
	for w, of := range s.waits {
		if of == name {
			waits = append(waits, w)
		}
	}
	s.mu.Unlock()
	for _, w := range waits {
		w.stop()
		<-w.done
	}
}

// began is what a sign-in answers the request that began it: the outcome with its link, or its end before one.
type began struct {
	outcome connectors.Outcome
	err     error
}

// asks returns the text that gives the owner the link of the sign-in under way to the server of c.
func asks(c connectors.Connector) string {
	if c.Connected {
		return c.Title + " asks for a sign-in again. The owner opens: " + c.SignIn
	}
	return c.Title + " asks for a sign-in. The owner opens: " + c.SignIn
}

// begin answers with the link of the sign-in under way to the server of c, or begins one, and answers with its first
// answer, its link or its end before one, or with the end of ctx. It waits for no other sign-in: of two begun at once,
// the store keeps one link, and both answer with it. A connector that is not kept holds no link yet.
func (m *Manager) begin(ctx context.Context, c connectors.Connector) (connectors.Outcome, error) {
	return m.beginWithMode(ctx, c, false)
}

func (m *Manager) beginWithMode(ctx context.Context, c connectors.Connector, addAccount bool) (connectors.Outcome, error) {
	if c.ID != "" {
		now, err := m.store.Get(ctx, c.Name)
		switch {
		case err != nil:
			return connectors.Outcome{}, err
		case now.ID == c.ID && now.SignIn != "":
			return connectors.Outcome{Connector: now, State: "waits for a sign-in", Asks: now.SignIn, Text: asks(now)}, nil
		}
	}
	first := make(chan began, 2)
	m.signIns.start(c.Name, func(signing context.Context) { m.signIn(signing, c, addAccount, first) }) //nolint:contextcheck // a sign-in outlives the request that began it and ends with the core.
	select {
	case b := <-first:
		return b.outcome, b.err
	case <-ctx.Done():
		return connectors.Outcome{}, ctx.Err()
	}
}

// errAnother ends the exchange of a sign-in whose link the store did not keep: another sign-in of the connector, begun
// at the same time, stands.
var errAnother = errors.New("another sign-in of the connector stands")

// errKey ends the exchange of a sign-in to a server that offers none and declares nothing it takes: it is asked for by
// its key.
var errKey = errors.New("the server asks for a key")

func signedInAgainText(on connectors.Connector, signedAccount string) said.Text {
	if on.OAuth != nil && signedAccount != "" {
		return said.Text{said.Theirs(on.Title), said.Ours(" signed in account "), said.Theirs(signedAccount), said.Ours(".")}
	}
	return said.Text{said.Theirs(on.Title), said.Ours(" is signed in.")}
}

func (m *Manager) finishSignedIn(ctx context.Context, on connectors.Connector, signedAccount string, definitions []connectors.Definition) (connectors.Outcome, said.Text, error) {
	m.dropProviderAccount(ctx, on.OAuth, signedAccount)
	if on.Connected {
		text := signedInAgainText(on, signedAccount)
		_, err := m.store.SetSignIn(ctx, on, "")
		return connectors.Outcome{Connector: on, State: "connected"}, text, err
	}
	return m.connected(ctx, on, definitions)
}

// signIn signs in to the server of c and keeps the outcome, once, for the connector its link was kept on: the tools of
// a server it connected, or that the sign-in whose link was given ended. What follows a sign-in that succeeded runs
// past the core's stop. A sign-in the core's stop or the removal of c ended keeps and tells nothing, and answers the
// request that still waits for it: a link it left kept is ended when the core starts. A sign-in that another stands
// in place of keeps, removes and tells nothing, and so does one that finds its connector gone after its link.
func (m *Manager) signIn(ctx context.Context, c connectors.Connector, addAccount bool, first chan<- began) {
	definitions, on, signedAccount, linked, text, err := m.exchange(ctx, c, addAccount, first)
	after, ok := context.WithoutCancel(ctx), text == nil && err == nil
	var outcome connectors.Outcome
	switch {
	case errors.Is(err, errAnother):
		return
	case errors.Is(err, errKey):
		c.Headers = []connectors.Header{tokenHeader()}
		outcome, err = m.finish(after, c)
	case ok:
		outcome, text, err = m.finishSignedIn(after, on, signedAccount, definitions)
	case ctx.Err() != nil:
		first <- began{outcome: connectors.Outcome{Connector: c, Text: c.Title + " did not sign in: its sign-in was stopped"}}
		return
	case linked:
		_, ended := m.store.SetSignIn(after, on, "")
		err = errors.Join(err, ended)
		outcome = connectors.Outcome{Connector: on}
	case err == nil && !c.Connected:
		text, err = m.unsigned(after, c, text)
		outcome = connectors.Outcome{Connector: c}
	}
	m.told(after, c, first, linked, text, outcome, err)
}

// unsigned returns text, that of the sign-in to the server of c that ended before a link. The connector, which is not
// connected, is kept when its server takes a value, as failed keeps it, and is otherwise removed when it was kept.
func (m *Manager) unsigned(ctx context.Context, c connectors.Connector, text said.Text) (said.Text, error) {
	if c.ID == "" || len(takes(c)) > 0 {
		return m.failed(ctx, c, text)
	}
	return text, m.store.Remove(ctx, c)
}

// told tells the end of a sign-in to the server of c: as a notice when its link was given, framed, and otherwise to
// the request that waits on first, as it is. The core's error err is told as Duq's failure, and text otherwise; a
// sign-in that found its connector gone after its link tells nothing.
func (m *Manager) told(ctx context.Context, c connectors.Connector, first chan<- began, linked bool, text said.Text, outcome connectors.Outcome, err error) {
	switch {
	case linked && errors.Is(err, connectors.ErrNotFound):
		// The connector was removed since its link was given: its removal is what the owner was told.
	case err != nil && linked:
		m.notify(ctx, said.Text{said.Ours("Duq failed while signing in to "), said.Theirs(c.Title), said.Ours(": " + err.Error())}.FramedWithin(m.config.Text))
	case err != nil:
		first <- began{err: err}
	case linked:
		m.notify(ctx, text.FramedWithin(m.config.Text))
	default:
		if outcome.Text == "" && text != nil {
			outcome.Text = text.Plain()
		}
		first <- began{outcome: outcome}
	}
}

// exchange signs in to the server of c within the sign-in's time, ended when it gave no link within the start, and
// returns the definitions of the server's tools, the connector the link was kept on, whether a link was given, the
// text of the server's failure or of the end of the sign-in's time, or the core's error. Once the return holds the
// wait of the link, it stops the start, which bounds nothing the store is asked: a link that came after the start had
// passed is not kept. It keeps the link on c, kept then when it was not, and only then gives it to the request that
// waits on first; a store that fails then ends the exchange with its error, and a store that holds the link of
// another sign-in, or the name of c at another address, ends it with errAnother, after the request was answered.
func (m *Manager) exchange(ctx context.Context, c connectors.Connector, addAccount bool, first chan<- began) (definitions []connectors.Definition, on connectors.Connector, signedAccount string, linked bool, failed said.Text, err error) {
	signing, cancel := context.WithTimeout(ctx, m.config.SignInTimeout)
	defer cancel()
	start, started := context.WithTimeout(signing, m.config.SignInStart)
	defer started()
	given := context.AfterFunc(start, cancel)
	s, err := m.vault.baseServer(signing, c)
	if err != nil {
		return nil, c, "", false, nil, err
	}
	on = c
	var signed *string
	s.OAuth, signed = m.vault.oauthForSignIn(&on, addAccount)
	var begun error
	definitions, signedOut, err := m.client.SignIn(signing, s, func(ctx context.Context, link, state string) (connectors.Authorization, error) {
		return m.ret.Await(ctx, state, func() {
			if !given() {
				return
			}
			if linked, begun = m.link(signing, &on, link, first); begun != nil {
				cancel()
			}
		})
	})
	switch {
	case begun != nil:
		return nil, on, "", false, nil, begun
	case errors.Is(signedOut.Cause, connectors.ErrNoSignIn) && c.ID == "" && len(c.Headers) == 0:
		return nil, on, "", false, nil, errKey
	case signedOut.Occurred() || err != nil && signing.Err() != nil:
		return nil, on, "", linked, signInEnd(signing, c, linked, signedOut.Cause), nil
	}
	return definitions, on, *signed, linked, nil, err
}

// link keeps link as the link of the sign-in on the connector on, which it keeps first when it was not kept, and
// answers the request that waits on first with the link the connector then holds. The store's error ends the
// exchange unanswered; the link of another sign-in, or the name of on at another address, which is the answer then,
// ends it with errAnother.
func (m *Manager) link(ctx context.Context, on *connectors.Connector, link string, first chan<- began) (linked bool, err error) {
	kept, told, err := m.keep(ctx, *on)
	switch {
	case err != nil:
		return false, err
	case told != nil:
		first <- began{outcome: connectors.Outcome{Connector: kept, Text: told.Plain()}}
		return false, errAnother
	}
	*on = kept
	if on.SignIn, err = m.store.SetSignIn(ctx, kept, link); err != nil {
		return false, err
	}
	first <- began{outcome: connectors.Outcome{Connector: *on, State: "waits for a sign-in", Asks: on.SignIn, Text: asks(*on)}}
	if on.SignIn != link {
		return false, errAnother
	}
	return true, nil
}

// signInEnd returns the text of a sign-in to the server of c in signing that the server failed with failed, or that
// the end of signing ended, and gave a link when linked.
func signInEnd(signing context.Context, c connectors.Connector, linked bool, failed error) said.Text {
	text := said.Text{said.Theirs(c.Title)}
	var refused connectors.RefusalError
	switch {
	case errors.As(failed, &refused):
		text = append(text, said.Ours(" did not sign in: the authorization server refused with the error "), said.Theirs(refused.Code))
		if refused.Description != "" {
			text = append(text, said.Ours(" and the description "), said.Theirs(refused.Description))
		}
		return text
	case errors.Is(failed, connectors.ErrNoSignIn):
		return append(text, said.Ours(" did not let Duq in: it wants a key Duq does not have."))
	case signing.Err() != nil && !linked:
		return append(text, said.Ours(" did not sign in: its sign-in did not start in time"))
	case signing.Err() != nil:
		return append(text, said.Ours(" was not signed in to: the sign-in was not finished in time, and its link is no longer good."))
	}
	return append(text, said.Ours(" did not sign in: "), said.Theirs(failed.Error()))
}

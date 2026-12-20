package connectors

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
)

// SignIns are the sign-ins to MCP servers under way, kept in memory only, and what a sign-in needs: the public
// address of Duq, the time a sign-in may take, and tell, which sends the owner a text in the default channel.
type SignIns struct {
	publicURL string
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
	authorization mcp.Authorization
	err           error
}

// NewSignIns returns the sign-ins of Duq at the public address publicURL, or of an installation without one when it
// is empty, each ended after timeout, that tell the owner their end by tell.
func NewSignIns(publicURL string, timeout time.Duration, tell func(ctx context.Context, text string)) *SignIns {
	return &SignIns{
		publicURL: publicURL, timeout: timeout, tell: tell, states: map[string]chan callback{}, under: map[string]*signIn{},
	}
}

// available reports whether Duq can sign in: it has a public address, at which an authorization server sends the
// owner back.
func (s *SignIns) available() bool {
	return s.publicURL != ""
}

// client returns the client Duq is known as to an authorization server.
func (s *SignIns) client() mcp.ClientMetadata {
	return ClientDocument(s.publicURL)
}

// signer is what a sign-in needs of the connectors: the session that signs in to the server of a connector, and the
// removal of a connection that did not sign in.
type signer interface {
	// signIn signs in to the server of c by fetch and returns the tools the server lists, read within the bound.
	signIn(ctx context.Context, c Connector, fetch mcp.Fetch) (mcp.Listing, error)
	// drop removes the connector name.
	drop(ctx context.Context, name string) error
}

// purpose is why Duq signs in to a server: to connect it, or again for a connected server whose sign-in ended.
type purpose struct {
	// link returns the answer that gives the owner the link of the sign-in to the server titled title.
	link func(title, link string) string
	// done keeps what the sign-in to the server of c read and returns the text of its end.
	done func(ctx context.Context, c Connector, listing mcp.Listing) (string, error)
	// drops reports whether the connection of a server that cannot be signed in, or did not sign in before its
	// link, is removed.
	drops bool
}

// signIn is one sign-in under way.
type signIn struct {
	once sync.Once
	// ready is closed when the sign-in gave its link, or ended before one with the answer.
	ready  chan struct{}
	link   string
	answer string
	// states are the states of its links, guarded by the SignIns' mu.
	states []string
	// ctx is the context it runs in, which cancel ends; done is closed when it ended.
	ctx    context.Context
	cancel context.CancelCauseFunc
	done   chan struct{}
}

// ending is how the session of a sign-in ended: the text of its purpose or its error, the cause of its context, and
// whether the sign-in gave its link before.
type ending struct {
	text       string
	err, cause error
	linked     bool
}

// The causes of the end of a sign-in, each set on its context.
var (
	// errRemoved ends a sign-in whose connector is removed.
	errRemoved = errors.New(removedReason)
	// errNotStarted ends a sign-in that gave no link in time.
	errNotStarted = errors.New(notStartedReason)
	// errExpired ends a sign-in whose time passed.
	errExpired = errors.New("the sign-in's time passed")
	// errNotOurLink ends a sign-in whose authorization link is not one Duq gives.
	errNotOurLink = errors.New("the authorization link is not one Duq gives")
)

// give sets the link or the answer of the sign-in once, and reports whether it did.
func (p *signIn) give(link, answer string) bool {
	given := false
	p.once.Do(func() {
		p.link, p.answer, given = link, answer, true
		close(p.ready)
	})
	return given
}

// linked reports whether the sign-in p gave its link.
func (p *signIn) linked() bool {
	select {
	case <-p.ready:
		return p.link != ""
	default:
		return false
	}
}

// fetch returns the fetch of the sign-in p in the session whose context ends by fail: it keeps the state of the
// link, gives p the link, and waits for the callback of the state or the end of the session. A link that is not one
// Duq gives (ours) ends the session with errNotOurLink as the cause, and a refusal the callback gives with it. The
// SDK asks again within the same session after a fetch that failed, as it falls back from server/discover to
// initialize: that fetch fails on the ended session at once.
func (s *SignIns) fetch(p *signIn, fail context.CancelCauseFunc, limit int) mcp.Fetch {
	return func(ctx context.Context, link string) (mcp.Authorization, error) {
		if err := ctx.Err(); err != nil {
			return mcp.Authorization{}, err
		}
		state, ok := ours(link, limit)
		if !ok {
			fail(errNotOurLink)
			return mcp.Authorization{}, errNotOurLink
		}
		got := make(chan callback, 1)
		s.mu.Lock()
		s.states[state] = got
		p.states = append(p.states, state)
		s.mu.Unlock()
		p.give(link, "")
		select {
		case c := <-got:
			if c.err != nil {
				fail(c.err)
			}
			return c.authorization, c.err
		case <-ctx.Done():
			return mcp.Authorization{}, ctx.Err()
		}
	}
}

// ours returns the state of the authorization link, and whether the link is one Duq gives: printable ASCII, at most
// limit bytes, with one state, the one Duq's sign-in wrote, and not one the authorization endpoint carried too.
func ours(link string, limit int) (string, bool) {
	if len(link) > limit || strings.ContainsFunc(link, func(r rune) bool { return r < '!' || r > '~' }) {
		return "", false
	}
	u, err := url.Parse(link)
	if err != nil {
		return "", false
	}
	states := u.Query()["state"]
	if len(states) != 1 {
		return "", false
	}
	return states[0], true
}

// join returns the sign-in under way of the connector name, or a new one that runs in ctx, and reports whether it is
// new.
func (s *SignIns) join(ctx context.Context, name string) (*signIn, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.under[name]; ok {
		return p, false
	}
	p := &signIn{ready: make(chan struct{}), done: make(chan struct{})}
	p.ctx, p.cancel = context.WithCancelCause(ctx)
	s.under[name] = p
	return p, true
}

// stop ends the sign-in under way of the connector name, as of a removed connector, and waits until it ended.
func (s *SignIns) stop(name string) {
	s.mu.Lock()
	p, ok := s.under[name]
	s.mu.Unlock()
	if !ok {
		return
	}
	p.cancel(errRemoved)
	<-p.done
}

// end forgets the sign-in p of the connector name and its states.
func (s *SignIns) end(name string, p *signIn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.under, name)
	for _, state := range p.states {
		delete(s.states, state)
	}
}

// begin starts a sign-in to the server of c by by, for the purpose, or joins the one under way, and returns the
// answer of the request that asked for it: the link, or the end of a sign-in that ended before one. A sign-in that
// gives no link within start is ended, and one whose link is longer than limit bytes is not given.
func (s *SignIns) begin(ctx context.Context, c Connector, why purpose, by signer, start time.Duration, limit int) (string, error) {
	p, started := s.join(context.WithoutCancel(ctx), c.Name)
	if started {
		go func() {
			defer close(p.done)
			defer p.cancel(nil)
			s.run(p.ctx, c, why, by, start, limit, p)
		}()
	}
	select {
	case <-p.ready:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if p.link == "" {
		return p.answer, nil
	}
	return why.link(c.Title, p.link), nil
}

// run runs the sign-in p to the server of c within the sign-in's time, and ends it when it gave no link within
// start. It tells the owner its end when it gave a link, and otherwise gives its end to the request that started it,
// dropping a connection that did not sign in when the purpose drops it. A sign-in ended by the removal of its
// connector tells nothing and drops nothing. Why the sign-in ended is the cause of its session's context.
func (s *SignIns) run(ctx context.Context, c Connector, why purpose, by signer, start time.Duration, limit int, p *signIn) {
	signing, cancel := context.WithTimeoutCause(ctx, s.timeout, errExpired)
	defer cancel()
	session, fail := context.WithCancelCause(signing)
	defer fail(nil)
	starting, started := context.WithTimeout(signing, start)
	defer started()
	context.AfterFunc(starting, func() {
		if errors.Is(starting.Err(), context.DeadlineExceeded) && p.give("", notSignedInText(c.Title, notStartedReason)) {
			fail(errNotStarted)
		}
	})
	text, err := s.signedIn(session, c, why, by, s.fetch(p, fail, limit))
	s.end(c.Name, p)
	cause := context.Cause(session)
	if errors.Is(cause, errRemoved) {
		p.give("", notSignedInText(c.Title, removedReason))
		return
	}
	linked := p.linked()
	text = endedText(c.Title, ending{text: text, err: err, cause: cause, linked: linked})
	if linked {
		s.tell(ctx, text)
		return
	}
	if err != nil && why.drops {
		if err := by.drop(ctx, c.Name); err != nil {
			text = notSignedInText(c.Title, err.Error())
		}
	}
	p.give("", text)
}

// signedIn signs in to the server of c by fetch and returns the text of its end for the purpose.
func (s *SignIns) signedIn(ctx context.Context, c Connector, why purpose, by signer, fetch mcp.Fetch) (string, error) {
	listing, err := by.signIn(ctx, c, fetch)
	if err != nil {
		return "", err
	}
	return answer(why.done(ctx, c, listing))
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
		page(w, http.StatusNotFound, linkGonePage)
		return
	}
	if e := q.Get("error"); e != "" {
		if !slices.Contains(refusals, e) {
			e = "invalid_request"
		}
		err := denied(e)
		got <- callback{err: err}
		page(w, http.StatusOK, notSignedInPage(err))
		return
	}
	got <- callback{authorization: mcp.Authorization{Code: q.Get("code"), State: state, Iss: q.Get("iss")}}
	page(w, http.StatusOK, signedInPage)
}

// refusals are the error codes of an authorization server's answer to the redirect address, RFC 6749 §4.1.2.1.
var refusals = []string{ //nolint:gochecknoglobals // The list of RFC 6749, read only.
	"invalid_request", "unauthorized_client", "access_denied", "unsupported_response_type", "invalid_scope",
	"server_error", "temporarily_unavailable",
}

// denied is the error an authorization server sent to the redirect address.
type denied string

func (r denied) Error() string {
	return deniedReason(string(r))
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

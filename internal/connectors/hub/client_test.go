package hub_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/hub"
)

// roundTrip is a transport of the test.
type roundTrip func(r *http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// answering returns a transport that answers 200 with a body the test writes into the pipe it returns.
func answering() (http.RoundTripper, *io.PipeWriter) {
	body, write := io.Pipe()
	return roundTrip(func(r *http.Request) (*http.Response, error) {
		context.AfterFunc(r.Context(), func() { write.CloseWithError(r.Context().Err()) })
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: body, Header: http.Header{}}, nil
	}), write
}

// Pipeline: The client takes the outcome once the hub holds the wait.
func TestTheClientTakesTheOutcomeOfTheHubOnceItHoldsTheWait(t *testing.T) {
	t.Parallel()
	transport, write := answering()
	c := hub.NewClient(transport, "https://duq.example", 1<<20)
	ready := make(chan struct{})
	go func() {
		<-ready
		io.WriteString(write, `{"code":"c1","state":"s1","iss":"https://as.test"}`) //nolint:errcheck,gosec // the test's pipe
		write.Close()                                                               //nolint:errcheck,gosec // the test's pipe
	}()
	got, err := c.Await(t.Context(), "s1", func() { close(ready) })
	if err != nil || got != (connectors.Authorization{Code: "c1", State: "s1", Iss: "https://as.test"}) {
		t.Errorf("Await = %+v, %v; want the authorization of c1", got, err)
	}
}

func TestTheClientGivesTheServicesRefusal(t *testing.T) {
	t.Parallel()
	transport, write := answering()
	c := hub.NewClient(transport, "https://duq.example", 1<<20)
	go func() {
		io.WriteString(write, `{"state":"s1","error":"access_denied","error_description":"no"}`) //nolint:errcheck,gosec // the test's pipe
		write.Close()                                                                            //nolint:errcheck,gosec // the test's pipe
	}()
	_, err := c.Await(t.Context(), "s1", func() {})
	if !errors.Is(err, connectors.RefusalError{Code: "access_denied", Description: "no"}) {
		t.Errorf("Await = %v; want the refusal access_denied", err)
	}
}

// Pipeline: A refused wait names the status.
func TestAHubThatRefusesTheWaitIsAFailureOfTheReturn(t *testing.T) {
	t.Parallel()
	c := hub.NewClient(roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Status: "503 Service Unavailable", Body: http.NoBody}, nil
	}), "https://duq.example", 1<<20)
	readied := false
	_, err := c.Await(t.Context(), "s1", func() { readied = true })
	if !errors.Is(err, connectors.ErrReturn) || !strings.Contains(err.Error(), "503") || readied {
		t.Errorf("Await = %v, ready called %v; want ErrReturn naming 503, and no ready", err, readied)
	}
}

// Pipeline: The client asks the hub's outcome with the state.
func TestTheClientAsksTheHubsOutcomeWithTheState(t *testing.T) {
	t.Parallel()
	var asked *http.Request
	var form string
	c := hub.NewClient(roundTrip(func(r *http.Request) (*http.Response, error) {
		asked = r
		b, _ := io.ReadAll(r.Body) //nolint:errcheck // the test's body
		form = string(b)
		return &http.Response{StatusCode: http.StatusConflict, Status: "409 Conflict", Body: http.NoBody}, nil
	}), "https://duq.example", 1<<20)
	c.Await(t.Context(), "s 1", func() {}) //nolint:errcheck,gosec // the request is what the test reads
	if asked.Method != http.MethodPost || asked.URL.String() != "https://duq.example/oauth/outcome" ||
		asked.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || form != "state=s+1" {
		t.Errorf("request = %s %s %q %q; want POST https://duq.example/oauth/outcome with the form state=s+1",
			asked.Method, asked.URL, asked.Header.Get("Content-Type"), form)
	}
}

// Pipeline: A wait ended by its context returns the context's error.
func TestAWaitEndedByItsContextReturnsTheContextsError(t *testing.T) {
	t.Parallel()
	transport, _ := answering()
	c := hub.NewClient(transport, "https://duq.example", 1<<20)
	ctx, cancel := context.WithCancel(t.Context())
	_, err := c.Await(ctx, "s1", cancel)
	if !errors.Is(err, context.Canceled) || errors.Is(err, connectors.ErrReturn) {
		t.Errorf("Await = %v; want the context's error, not ErrReturn", err)
	}
}

// Pipeline: An outcome of the hub past the bound names the bound.
// Pipeline: An outcome longer than the bound is a failure of the return.
func TestAnOutcomeLongerThanTheBoundIsAFailureOfTheReturn(t *testing.T) {
	t.Parallel()
	transport, write := answering()
	c := hub.NewClient(transport, "https://duq.example", 64)
	go func() {
		io.WriteString(write, `{"code":"`+strings.Repeat("c", 80)+`","state":"s1"}`) //nolint:errcheck,gosec // the test's pipe
		write.Close()                                                                //nolint:errcheck,gosec // the test's pipe
	}()
	readies := 0
	_, err := c.Await(t.Context(), "s1", func() { readies++ })
	want := "the return of the sign-in failed: the answer is longer than the 64 bytes Duq reads"
	if !errors.Is(err, connectors.ErrReturn) || err.Error() != want || readies != 1 {
		t.Errorf("Await = %v, ready called %d times; want ErrReturn as %q and one ready", err, readies, want)
	}
}

// Pipeline: A body of exactly the bound is read whole.
func TestAnOutcomeOfExactlyTheBoundIsReadWhole(t *testing.T) {
	t.Parallel()
	const outcome = `{"code":"c1","state":"s1"}`
	transport, write := answering()
	c := hub.NewClient(transport, "https://duq.example", int64(len(outcome)))
	go func() {
		io.WriteString(write, outcome) //nolint:errcheck,gosec // the test's pipe
		write.Close()                  //nolint:errcheck,gosec // the test's pipe
	}()
	got, err := c.Await(t.Context(), "s1", func() {})
	if err != nil || got != (connectors.Authorization{Code: "c1", State: "s1"}) {
		t.Errorf("Await = %+v, %v; want the authorization of c1", got, err)
	}
}

func TestAWaitCutWithoutAnOutcomeIsAFailureOfTheReturn(t *testing.T) {
	t.Parallel()
	transport, write := answering()
	c := hub.NewClient(transport, "https://duq.example", 1<<20)
	write.Close() //nolint:errcheck,gosec // the test's pipe
	_, err := c.Await(t.Context(), "s1", func() {})
	if !errors.Is(err, connectors.ErrReturn) {
		t.Errorf("Await = %v; want ErrReturn", err)
	}
}

// Pipeline: A redirect of the hub is not followed.
func TestARedirectOfTheHubIsAFailureOfTheReturn(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusMovedPermanently, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			requests := 0
			c := hub.NewClient(roundTrip(func(r *http.Request) (*http.Response, error) {
				requests++
				return &http.Response{
					StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), Body: http.NoBody,
					Header: http.Header{"Location": {"https://elsewhere.test/oauth/outcome"}}, Request: r,
				}, nil
			}), "https://duq.example", 1<<20)
			readied := false
			_, err := c.Await(t.Context(), "s1", func() { readied = true })
			if !errors.Is(err, connectors.ErrReturn) || !strings.Contains(err.Error(), strconv.Itoa(status)) || readied || requests != 1 {
				t.Errorf("Await = %v, ready called %v, %d requests; want ErrReturn naming %d, no ready, one request",
					err, readied, requests, status)
			}
		})
	}
}

// Pipeline: An outcome that is no outcome of the state is Duq's failure.
func TestAnOutcomeWithoutACodeOrOfAnotherStateIsAFailureOfTheReturn(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`{}`, `null`, `{"state":"s1"}`, `{"code":"c1","state":"s2"}`} {
		t.Run(body, func(t *testing.T) {
			t.Parallel()
			transport, write := answering()
			c := hub.NewClient(transport, "https://duq.example", 1<<20)
			go func() {
				io.WriteString(write, body) //nolint:errcheck,gosec // the test's pipe
				write.Close()               //nolint:errcheck,gosec // the test's pipe
			}()
			got, err := c.Await(t.Context(), "s1", func() {})
			if !errors.Is(err, connectors.ErrReturn) {
				t.Errorf("Await of the outcome %s = %+v, %v; want ErrReturn", body, got, err)
			}
		})
	}
}

func TestCatalogReturnsCuratedConnectors(t *testing.T) {
	t.Parallel()
	c := hub.NewClient(roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != hub.CatalogPath {
			t.Fatalf("path = %q, want %q", r.URL.Path, hub.CatalogPath)
		}
		body := `{"connectors":[{"name":"gmail","title":"Gmail","description":"Mail","url":"https://gmailmcp.googleapis.com/mcp","transport":"streamable-http","oauth":{"issuer":"https://accounts.google.com","client_id":"google-cid","token_url":"https://duq.example/oauth/token/google","scopes":["https://www.googleapis.com/auth/gmail.modify"],"params":{"access_type":"offline","prompt":"consent"}}}]}`
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	}), "https://duq.example", 1<<20)

	got, err := c.Catalog(t.Context())
	if err != nil || len(got) != 1 || got[0].Name != "gmail" || got[0].Description != "Mail" ||
		got[0].OAuth == nil || got[0].OAuth.ClientID != "google-cid" || got[0].OAuth.Params["access_type"] != "offline" {
		t.Fatalf("Catalog = (%+v, %v)", got, err)
	}
}

func TestRegisterPeerAndHeartbeat(t *testing.T) {
	t.Parallel()
	var gotAuth string
	c := hub.NewClient(roundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case hub.PeersRegisterPath:
			return &http.Response{
				StatusCode: http.StatusCreated, Status: "201 Created",
				Body: io.NopCloser(strings.NewReader(`{"peer_id":"peer_123","key":"duq_secret"}`)),
			}, nil
		case hub.PeersHeartbeatPath:
			gotAuth = r.Header.Get("Authorization")
			return &http.Response{
				StatusCode: http.StatusOK, Status: "200 OK",
				Body: io.NopCloser(strings.NewReader(`{"ok":true}`)),
			}, nil
		default:
			t.Fatalf("unexpected path %q", r.URL.Path)
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		}
	}), "https://duq.example", 1<<20)

	peerID, key, err := c.RegisterPeer(t.Context(), hub.PeerMetrics{Version: "0.5.0", OS: "linux", Arch: "amd64"})
	if err != nil || peerID != "peer_123" || key != "duq_secret" {
		t.Fatalf("RegisterPeer = (%q, %q, %v)", peerID, key, err)
	}
	if err := c.Heartbeat(t.Context(), key, hub.PeerMetrics{Version: "0.5.0", ConnectorsCount: 2}); err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	if gotAuth != "Bearer duq_secret" {
		t.Fatalf("Authorization = %q, want Bearer duq_secret", gotAuth)
	}

	// Error cases for RegisterPeer and Heartbeat.
	badStatus := hub.NewClient(roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Status: "502 Bad Gateway", Body: http.NoBody}, nil
	}), "https://duq.example", 1<<20)
	if _, _, err := badStatus.RegisterPeer(t.Context(), hub.PeerMetrics{}); err == nil {
		t.Fatal("RegisterPeer(502) = nil, want error")
	}
	if err := badStatus.Heartbeat(t.Context(), "k", hub.PeerMetrics{}); err == nil {
		t.Fatal("Heartbeat(502) = nil, want error")
	}
	emptyKey := hub.NewClient(roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusCreated, Status: "201 Created", Body: io.NopCloser(strings.NewReader(`{"peer_id":"p1","key":""}`))}, nil
	}), "https://duq.example", 1<<20)
	if _, _, err := emptyKey.RegisterPeer(t.Context(), hub.PeerMetrics{}); err == nil {
		t.Fatal("RegisterPeer(empty key) = nil, want error")
	}
	badJSON := hub.NewClient(roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusCreated, Status: "201 Created", Body: io.NopCloser(strings.NewReader(`{`))}, nil
	}), "https://duq.example", 1<<20)
	if _, _, err := badJSON.RegisterPeer(t.Context(), hub.PeerMetrics{}); err == nil {
		t.Fatal("RegisterPeer(bad json) = nil, want error")
	}
	boom := hub.NewClient(roundTrip(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("boom")
	}), "https://duq.example", 1<<20)
	if _, _, err := boom.RegisterPeer(t.Context(), hub.PeerMetrics{}); err == nil {
		t.Fatal("RegisterPeer(boom) = nil, want error")
	}
	if err := boom.Heartbeat(t.Context(), "k", hub.PeerMetrics{}); err == nil {
		t.Fatal("Heartbeat(boom) = nil, want error")
	}
}

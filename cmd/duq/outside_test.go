package main

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"google.golang.org/grpc/test/bufconn"
)

// Pipeline: A private address is refused at the dial.
func TestPipelineASharedOrReservedAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	// The control the dialer runs is asked alone, with the network and the address a dialer gives it: no socket is made.
	for _, c := range []struct{ network, address string }{
		{"tcp4", "100.64.0.1:443"}, {"tcp4", "198.18.0.1:443"}, {"tcp4", "240.0.0.1:80"}, {"tcp6", "[64:ff9b::7f00:1]:443"},
		{"tcp4", "127.0.0.1:80"}, {"tcp4", "10.0.0.5:443"}, {"tcp4", "169.254.169.254:80"}, {"tcp6", "[::1]:443"},
		{"tcp6", "[::ffff:10.0.0.5]:443"}, {"tcp6", "[fe80::1]:443"}, {"tcp4", "224.0.0.1:80"},
	} {
		if err := public()(c.network, c.address, nil); err == nil || !strings.Contains(err.Error(), " is not a public address") {
			t.Errorf("public()(%s, %s) = %v; want it refused as not a public address", c.network, c.address, err)
		}
	}
}

func TestPipelineTheTransportOfTheConnectorsClosesAnIdleConnectionAndBoundsAHandshake(t *testing.T) {
	t.Parallel()
	transport, ok := realOutside().connectors.(*http.Transport)
	if !ok || transport.IdleConnTimeout <= 0 || transport.TLSHandshakeTimeout <= 0 || transport.Proxy != nil {
		t.Errorf("the transport of the connectors is %+v; want one that closes an idle connection, bounds a handshake "+
			"and has no proxy", realOutside().connectors)
	}
}

func TestPipelineACoreWithoutATransportOfTheConnectorsOpensNoDatabase(t *testing.T) {
	t.Parallel()
	open := closedOutside(t)
	open.connectors = nil
	r := runCoreWith(t, open, "rev", coreEnvironment(t))
	if r.code != 1 || !strings.Contains(told(r), "has no transport") {
		t.Errorf("duq without a transport of the connectors left %+v; want 1 and the refusal of a client without a transport", r)
	}
}

func TestPipelineAPublicAddressOnAnotherPortIsDialed(t *testing.T) {
	t.Parallel()
	// A dial of a public address would leave the test's process; the control the dialer runs is asked alone.
	if err := public()("tcp4", "93.184.216.34:8443", nil); err != nil {
		t.Errorf("public()(tcp4, 93.184.216.34:8443) = %v; want nil", err)
	}
}

// Pipeline: IP hosts select the shortlived ACME profile
func TestPipelineACMEProfileForIPAndDomain(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		host, want string
	}{
		{"203.0.113.10", "shortlived"},
		{"2001:db8::1", "shortlived"},
		{"duq.example", ""},
	} {
		if got := acmeProfile(tc.host); got != tc.want {
			t.Errorf("acmeProfile(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestWrapClientGetCertificate(t *testing.T) {
	t.Parallel()
	var seen []string
	wrapped := wrapClientGetCertificate("203.0.113.10", func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		seen = append(seen, hello.ServerName)
		return &tls.Certificate{}, nil
	})
	if _, err := wrapped(&tls.ClientHelloInfo{ServerName: ""}); err != nil {
		t.Fatal(err)
	}
	if _, err := wrapped(&tls.ClientHelloInfo{ServerName: "10.113.0.203.in-addr.arpa"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"203.0.113.10", "10.113.0.203.in-addr.arpa"}
	if !slices.Equal(seen, want) {
		t.Fatalf("seen ServerNames = %v, want %v", seen, want)
	}
}

func TestPipelineTheCoreEndsTheSignInsLeftBegunBeforeItServes(t *testing.T) {
	t.Parallel()
	open := listening(t)
	kept, events := connectorstest.New(), journaltest.New()
	begun := connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP}
	added, err := kept.Add(t.Context(), begun)
	_, set := kept.SetSignIn(t.Context(), added, "https://as.test/authorize")
	if err := errors.Join(err, set); err != nil {
		t.Fatal(err)
	}
	inMemory := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := inMemory(ctx, dsn, key)
		db.connectors, db.decisions, db.journal = kept, kept, events
		return db, err
	}

	runCoreWith(t, open, "rev", coreEnvironment(t))

	if c, err := kept.Get(t.Context(), "srv"); err != nil || c.SignIn != "" {
		t.Errorf("Get(%q) after the core ran = %+v, %v; want its sign-in not begun, nil", "srv", c, err)
	}
	held, err := events.Read(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := `\"Srv\" was not signed in to: Duq stopped before the sign-in was finished, and its link is no longer good.`
	if !slices.ContainsFunc(held, func(e journal.Event) bool {
		return e.Type == "input.received" && strings.Contains(string(e.Data), want)
	}) {
		t.Errorf("the journal holds %+v; want an input.received with the notice %s", held, want)
	}
}

// deaf is a journal that refuses with boom the append of the notice of a sign-in the core's end cut short.
type deaf struct{ journal.Journal }

func (d deaf) Append(ctx context.Context, events ...journal.Event) error {
	if slices.ContainsFunc(events, func(e journal.Event) bool { return strings.Contains(string(e.Data), "was not signed in to") }) {
		return errors.New("boom")
	}
	return d.Journal.Append(ctx, events...)
}

func TestPipelineANoticeTheJournalDoesNotTakeEndsTheCore(t *testing.T) {
	t.Parallel()
	open := listening(t)
	open.listen = func(context.Context, string) (net.Listener, error) { return bufconn.Listen(1 << 10), nil }
	kept := connectorstest.New()
	begun := connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP}
	added, err := kept.Add(t.Context(), begun)
	_, set := kept.SetSignIn(t.Context(), added, "https://as.test/authorize")
	if err := errors.Join(err, set); err != nil {
		t.Fatal(err)
	}
	inMemory := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := inMemory(ctx, dsn, key)
		db.connectors, db.decisions, db.journal = kept, kept, deaf{db.journal}
		return db, err
	}

	r := runCoreWith(t, open, "rev", coreEnvironment(t))

	if r.code != 1 || !strings.Contains(told(r), "boom") {
		t.Errorf("duq whose journal refuses a notice left %+v; want 1 and one line of the standard error that holds boom", r)
	}
}

package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/journal"
	"github.com/duq-ecosystem/duq/internal/journal/journaltest"
	"google.golang.org/grpc/test/bufconn"
)

func TestPipelineASharedOrReservedAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	connectors := realOutside().connectors
	for _, address := range []string{
		"100.64.0.1:443", "198.18.0.1:443", "240.0.0.1:80", "[64:ff9b::7f00:1]:443", "127.0.0.1:80", "10.0.0.5:443",
		"169.254.169.254:80", "[::1]:443", "[::ffff:10.0.0.5]:443", "[fe80::1]:443", "224.0.0.1:80",
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := connectors.RoundTrip(req)
		if err == nil {
			t.Errorf("RoundTrip(GET http://%s/) = %d, nil; want it refused as not a public address", address, resp.StatusCode)
			if err := resp.Body.Close(); err != nil {
				t.Error(err)
			}
		} else if !strings.Contains(err.Error(), " is not a public address") {
			t.Errorf("RoundTrip(GET http://%s/) = _, %v; want it refused as not a public address", address, err)
		}
	}
}

func TestPipelineACoreWithoutATransportOfTheConnectorsStopsAtStart(t *testing.T) {
	t.Parallel()
	open := inMemory(identitytest.New(), keptCredential(t))
	open.connectors = nil
	r := runCoreWith(t, open, "rev", coreEnvironment(t))
	if r.code != 1 || !strings.HasPrefix(r.stderr, "duq: ") || !strings.Contains(r.stderr, "has no transport") {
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

func TestPipelineTheCoreEndsTheSignInsLeftBegunBeforeItServes(t *testing.T) {
	t.Parallel()
	open := listening(t)
	kept, events := connectorstest.New(), journaltest.New()
	begun := connectors.Connector{Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP}
	added := kept.Add(t.Context(), begun)
	_, set := kept.SetSignIn(t.Context(), "srv", "https://as.test/authorize")
	if err := errors.Join(added, set); err != nil {
		t.Fatal(err)
	}
	inMemory := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := inMemory(ctx, dsn, key)
		db.connectors, db.connectorTools, db.journal = kept, kept, events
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
	added := kept.Add(t.Context(), begun)
	_, set := kept.SetSignIn(t.Context(), "srv", "https://as.test/authorize")
	if err := errors.Join(added, set); err != nil {
		t.Fatal(err)
	}
	inMemory := open.database
	open.database = func(ctx context.Context, dsn, key string) (database, error) {
		db, err := inMemory(ctx, dsn, key)
		db.connectors, db.connectorTools, db.journal = kept, kept, deaf{db.journal}
		return db, err
	}

	r := runCoreWith(t, open, "rev", coreEnvironment(t))

	if r.code != 1 || !strings.Contains(r.stderr, "boom") || strings.Count(r.stderr, "\n") != 1 {
		t.Errorf("duq whose journal refuses a notice left %+v; want 1 and one line of the standard error that holds boom", r)
	}
}

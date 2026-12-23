package manager_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

// optional returns the header name that a server declares with value and does not require.
func optional(name, value string) connectors.Header {
	return connectors.Header{Name: name, Value: value}
}

func TestPipelineTheSwitchesOfAPackageAreGiven(t *testing.T) {
	t.Parallel()
	p := npm()
	p.Arguments = []connectors.Argument{
		{Name: "--mcp"},
		{Name: "--mcp-stdio"},
		{Name: "--start", Required: true, Boolean: true},
		{Name: "--verbose", Boolean: true},
		{Name: "--root"},
	}
	f := newFixture(t, published("notes", p))
	f.serve("find")

	f.connect(t)

	if got, want := f.kept(t, "notes").Package.Arguments, []string{"--mcp", "--mcp-stdio", "--start"}; !slices.Equal(got, want) {
		t.Errorf("the arguments of the kept package are %q; want %q", got, want)
	}
}

func TestPipelineTheOwnersValuesStandInPlaceOfTheDeclaredOnes(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm(connectors.Header{Name: "A", Required: true}, optional("B", "1"), optional("C", ""))))
	f.serve("find")
	f.connect(t)

	for _, words := range []string{"notes k", "notes B 2", "notes C c"} {
		run(t, f.manager, "key", words)
	}

	asked := f.servers.Requests("")
	if want := map[string]string{"A": "k", "B": "2", "C": "c"}; !maps.Equal(asked[len(asked)-1].Server.Headers, want) {
		t.Errorf("the last session was opened with %v; want %v", asked[len(asked)-1].Server.Headers, want)
	}
}

func TestPipelineTheTextOfAConnectionNamesTheValuesAServerTakes(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm(optional("A", ""), optional("B", ""))))
	f.serve("find")

	told := f.connect(t)

	if want := "\nIt takes: A, B. The owner sends: /key notes <value> <key>"; !strings.HasPrefix(told, "Notes is connected as notes") || !strings.HasSuffix(told, want) {
		t.Errorf("the connection = %q; want it connected, and %q at the end", told, want)
	}
}

func TestPipelineAValueGivenByItsNameReachesTheServerAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const address = "https://srv.test/mcp"
	f.keepAs(t, connectors.Connector{
		Name: "srv", Title: "Srv", URL: address, Transport: connectors.StreamableHTTP, Headers: []connectors.Header{optional("X-Key", "Bearer {key}")},
	}, connectors.Asks, "find")
	run(t, f.manager, "connectors", "")

	journaled, replied, err := called(t, named(t, f.manager, "key"), []string{"srv", "X-Key", "a", "b"})

	if want := []string{"srv", f.kept(t, "srv").ID, "X-Key"}; err != nil || !slices.Equal(journaled, want) {
		t.Errorf("/key srv X-Key a b gave the journal %q, %v; want %q, nil", journaled, err, want)
	}
	if len(replied) != 1 || !strings.HasPrefix(replied[0], "Srv is given X-Key.\n") {
		t.Errorf("/key srv X-Key a b replied %q; want it told that X-Key is given", replied)
	}
	asked := f.servers.Requests(address)
	if got := asked[len(asked)-1].Server.Headers["X-Key"]; got != "Bearer a b" || f.servers.Opened(address) != 2 || f.servers.Sessions(address) != 1 {
		t.Errorf("the server was last sent X-Key %q in %d sessions, %d open; want %q in a second one, the first closed",
			got, f.servers.Opened(address), f.servers.Sessions(address), "Bearer a b")
	}
}

func TestPipelineAValueGivenWhileASignInIsUnderWayEndsTheSignIn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		f.add(t, connectors.Connector{
			Name: "srv-test", Title: "srv.test", URL: signing, Transport: connectors.StreamableHTTP, Headers: []connectors.Header{optional("X-Key", "")},
		})
		if got, err := manager.ConnectText(t.Context(), f.manager, "srv-test"); err != nil || got != asking {
			t.Fatalf("Connect(srv-test) = %q, %v; want %q, nil", got, err, asking)
		}
		f.servers.Serve(signing, connectorstest.Server{Tools: definitions("find")})

		told := run(t, f.manager, "key", "srv-test X-Key k")

		if c := f.kept(t, "srv-test"); !strings.Contains(told, "srv.test is connected as srv-test") || !c.Connected || c.SignIn != "" {
			t.Errorf("/key srv-test X-Key k replied %q and keeps %+v; want it connected, with no link", told, c)
		}
		f.noNotice(t)
	})
}

func TestPipelineAKeyForNoNameOfAValueIsToldWhatTheServerTakes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.keepAs(t, connectors.Connector{
		Name: "srv", Title: "Srv", URL: "https://srv.test/mcp", Transport: connectors.StreamableHTTP, Headers: []connectors.Header{optional("X-Key", "")},
	}, connectors.Asks, "find")

	journaled, replied, err := called(t, named(t, f.manager, "key"), []string{"srv", "abc"})

	want := "Nothing asks for a key.\nIt takes: X-Key. The owner sends: /key srv <value> <key>"
	if err != nil || !slices.Equal(journaled, []string{"srv"}) || !slices.Equal(replied, []string{want}) {
		t.Errorf("/key srv abc gave the journal %q and replied %q, %v; want srv, %q and nil", journaled, replied, err, want)
	}
	if secret, err := f.secrets.Get(t.Context(), f.key(t, "srv")); err == nil {
		t.Errorf("the secret of srv is %q; want none", secret)
	}
}

func TestPipelineTheListNamesTheValuesAServerTakes(t *testing.T) {
	t.Parallel()
	f := newFixture(t, published("notes", npm(optional("A", ""), optional("B", ""))))
	f.serve("find")
	f.connect(t)
	run(t, f.manager, "key", "notes B b")

	got := run(t, f.manager, "connectors", "")

	if want := "notes — Notes, runs beside Duq: npm @example/notes 1.2.0\n  takes by /key: A, B (given)\n  find: asks"; got != want {
		t.Errorf("/connectors replied %q; want %q", got, want)
	}
}

func TestPipelineAServerThatFailsWithoutAValueItTakesIsKeptForIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		server connectorstest.Server
		told   string
	}{
		"its tools cannot be read":  {connectorstest.Server{Failure: failing("KEY is not set")}, "Srv did not connect: KEY is not set"},
		"it cannot be signed in to": {connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")}, "Srv did not sign in: no resource metadata"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const address = "https://srv.test/mcp"
			e := entry("io.example/srv", address, optional("KEY", ""))
			e.Title = "Srv"
			f := newFixture(t, e)
			f.servers.Serve(address, c.server)

			first := run(t, f.manager, "connect", "io.example/srv")
			f.servers.Serve(address, connectorstest.Server{Tools: definitions("find")})
			second := run(t, f.manager, "key", "srv KEY k")

			if want := c.told + "\nIt takes: KEY. The owner sends: /key srv <value> <key>"; first != want {
				t.Errorf("/connect replied %q; want %q", first, want)
			}
			if !strings.HasPrefix(second, "Srv is given KEY.\nSrv is connected as srv with 1 tool: find.") {
				t.Errorf("/key srv KEY k replied %q; want it connected", second)
			}
		})
	}
}

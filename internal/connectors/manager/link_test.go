package manager_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/command"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

const (
	linked = "https://srv.test/mcp"
	link   = linked + "#token=t1"
)

func TestPipelineAConnectionLinkConnectsItsServerAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})

	journaled, replied, err := called(t, named(t, f.manager, "connect"), []string{link})

	if err != nil || len(replied) != 1 || !strings.HasPrefix(replied[0], "srv.test is connected as srv-test with 1 tool: find.") {
		t.Fatalf("/connect with a link replied %q, %v; want the text of the connection, nil", replied, err)
	}
	if want := []string{linked}; !slices.Equal(journaled, want) {
		t.Errorf("the journal is given %q; want %q", journaled, want)
	}
	for _, r := range f.servers.Requests(linked) {
		if got := r.Server.Headers["Authorization"]; got != "Bearer t1" {
			t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer t1")
		}
	}
}

func TestPipelineAConnectionLinkRenewsTheTokenOfAConnectedServer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})
	if _, err := manager.ConnectText(t.Context(), f.manager, link); err != nil {
		t.Fatal(err)
	}

	got, err := manager.ConnectText(t.Context(), f.manager, linked+"#token=t2")

	if want := "srv.test is already connected."; err != nil || got != want {
		t.Errorf("Connect() with a new token = %q, %v; want %q, nil", got, err, want)
	}
	sent := f.servers.Requests(linked)
	if got := sent[len(sent)-1].Server.Headers["Authorization"]; got != "Bearer t2" {
		t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer t2")
	}
}

func TestPipelineAMessageWithAConnectionLinkIsACallOfConnect(t *testing.T) {
	t.Parallel()
	recognizer, ok := named(t, newFixture(t).manager, "connect").(command.Recognizer)
	if !ok {
		t.Fatal("the command connect recognizes no message; want a connection link")
	}
	for text, want := range map[string]bool{
		link: true, " " + link + "\n": true, linked: false, linked + "#top": false, linked + "#token=": false,
		"http://srv.test/mcp#token=t1": false, "connect " + link + " please": true, "": false,
	} {
		words, got := recognizer.Recognize(text)
		if got != want || got && !slices.Equal(words, []string{link}) {
			t.Errorf("Recognize(%q) = %q, %t; want %t", text, words, got, want)
		}
	}
}

func TestPipelineAConnectionLinkOfAServerThatRefusesItsTokenKeepsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve(linked, connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")})

	got, err := manager.ConnectText(t.Context(), f.manager, link)

	if want := "srv.test did not sign in: no resource metadata"; err != nil || got != want {
		t.Errorf("Connect() with a token the server refuses = %q, %v; want %q, nil", got, err, want)
	}
	if list, err := f.manager.List(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("List() = %+v, %v; want none, nil", list, err)
	}
}

func TestPipelineAConnectionLinkGivenAsTheKeyGivesItsToken(t *testing.T) {
	t.Parallel()
	elsewhere := strings.Replace(link, "srv.", "other.", 1)
	for name, give := range map[string]func(*testing.T, *manager.Manager, string){
		"in_the_client": func(t *testing.T, m *manager.Manager, key string) {
			t.Helper()
			if _, err := m.Key(t.Context(), "srv-test", key); err != nil {
				t.Fatal(err)
			}
		},
		"by_the_command": func(t *testing.T, m *manager.Manager, key string) {
			t.Helper()
			run(t, m, "key", "srv-test "+key)
		},
	} {
		for key, sends := range map[string]string{link: "t1", elsewhere: elsewhere} {
			t.Run(name+"/"+key, func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				f.servers.Serve(linked, connectorstest.Server{
					Failure: refused, SignInFailure: connectors.Failure{Refused: true, Cause: connectors.ErrNoSignIn},
				})
				if _, err := manager.ConnectText(t.Context(), f.manager, linked); err != nil {
					t.Fatal(err)
				}
				f.servers.Serve(linked, connectorstest.Server{Tools: definitions("find")})

				give(t, f.manager, key)

				sent := f.servers.Requests(linked)
				if got := sent[len(sent)-1].Server.Headers["Authorization"]; got != "Bearer "+sends {
					t.Errorf("the server was sent the Authorization %q; want %q", got, "Bearer "+sends)
				}
			})
		}
	}
}

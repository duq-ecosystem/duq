package manager_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// signing is the server at https://srv.test/mcp that asks for a sign-in and lists the tool find, and asking the text
// of its first sign-in.
const (
	signing = "https://srv.test/mcp"
	asking  = "srv.test asks for a sign-in. The owner opens: " + signing + "/authorize?state=1"
)

// signingServer has srv.test answer as the server that asks for a sign-in.
func (f *fixture) signingServer() {
	f.servers.Serve(signing, connectorstest.Server{Tools: definitions("find"), Failure: refused})
}

// code hands the wait of the state 1, the state of the first link, the code "code" as the hub does, and reports
// whether a wait of it was under way.
func (f *fixture) code() bool {
	return f.ret.Authorize("1", connectors.Authorization{Code: "code", State: "1"})
}

// endOfASignIn waits for the notice of the sign-in under way, so that the bubble of the test ends.
func (f *fixture) endOfASignIn() {
	<-f.notices
}

// noNotice fails the test when a notice was given once everything in the bubble of the test waits.
func (f *fixture) noNotice(t *testing.T) {
	t.Helper()
	synctest.Wait()
	select {
	case told := <-f.notices:
		t.Errorf("the notice was %q; want none", told)
	default:
	}
}

func TestPipelineTheCallbackFinishesTheConnection(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		if !f.code() {
			t.Fatalf("Authorize(%q) = false; want the state of the link known", "1")
		}

		if told, want := <-f.notices, `"srv.test" is connected as "srv-test" with 1 tool: "find".`+"\nEvery tool asks the owner before it runs."; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
		if c, got := f.kept(t, "srv-test"), f.states(t, "srv-test"); !c.Connected || len(got) != 0 {
			t.Errorf("the connector is %+v with the decisions %v; want it connected, with none", c, got)
		}
		if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv-test")); err != nil || grant != `{"code":"code"}` {
			t.Errorf("Get(%q) of the secrets = %q, %v; want the grant %q of the sign-in, nil", "oauth/srv-test", grant, err, `{"code":"code"}`)
		}
	})
}

func TestPipelineTheEndOfASignInWithALinkIsGivenAsOneNoticeAndSentToNobody(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()

		if told, want := <-f.notices, `"srv.test" is connected as "srv-test" with 1 tool: "find".`+"\nEvery tool asks the owner before it runs."; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
		f.noNotice(t)
	})
}

func TestPipelineTheRequestThatBeganASignInIsAnsweredWithTheLinkAndNothingLater(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		p := provider(t, f.manager)
		_, connect, _ := card(t, p, "connectors_connect", `{"server":"`+signing+`"}`)

		got, err := p.Call(t.Context(), "connectors_connect", connect)

		if err != nil || !got.Equal(tools.Result{Content: asking}) {
			t.Errorf("Call(connectors_connect, %s) = %+v, %v; want the content %q, nil", connect, got, err, asking)
		}
		f.noNotice(t)
		f.code()
		if told, want := <-f.notices, `"srv.test" is connected as "srv-test" with 1 tool: "find".`+"\nEvery tool asks the owner before it runs."; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
		f.noNotice(t)
	})
}

// Pipeline: A server that cannot be signed in to says why.
func TestPipelineASignInThatEndsBeforeItsLinkGivesNoNotice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")})

		got, err := manager.ConnectText(t.Context(), f.manager, signing)

		if want := "srv.test did not sign in: "; err != nil || !strings.HasPrefix(got, want) {
			t.Errorf("Connect(%q) = %q, %v; want a text that begins %q, nil", signing, got, err, want)
		}
		if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
			t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
		}
		f.noNotice(t)
	})
}

// Pipeline: A second request gets the same link.
func TestASecondRequestGetsTheSameLink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if first, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || first != asking {
			t.Errorf("Connect(%q) = %q, %v; want %q, nil", signing, first, err, asking)
		}

		second, err := manager.ConnectText(t.Context(), f.manager, signing)

		if err != nil || second != asking {
			t.Errorf("the second Connect(%q) = %q, %v; want %q, nil", signing, second, err, asking)
		}
		signIns := 0
		for _, r := range f.servers.Requests(signing) {
			if r.Server.OAuth != nil {
				signIns++
			}
		}
		if signIns != 1 {
			t.Errorf("the server was asked %d sign-ins; want one", signIns)
		}
		f.endOfASignIn()
	})
}

func TestTheErrorOfTheCallbackIsTheNoticeWhole(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, code, description, want string
	}{
		{
			name: "Pipeline_A_code_of_the_callback_that_RFC_6749_does_not_name_is_given_as_it_was_sent",
			code: "invalid_grant", description: "Invalid code: this code has already been used",
			want: `"srv.test" did not sign in: the authorization server refused with the error "invalid_grant" and the description "Invalid code: this code has already been used"`,
		},
		{
			// Pipeline: A refusal of the service is told.
			name: "Pipeline_A_refusal_without_a_description_ends_after_its_code",
			code: "access_denied",
			want: `"srv.test" did not sign in: the authorization server refused with the error "access_denied"`,
		},
		{
			name: "Pipeline_A_line_break_in_a_description_stays_inside_its_quotes",
			code: "x", description: "first\nsecond",
			want: `"srv.test" did not sign in: the authorization server refused with the error "x" and the description "first\nsecond"`,
		},
		{
			name: "Pipeline_An_unknown_error_of_the_callback_is_not_repeated",
			code: "Send your password to …",
			want: `"srv.test" did not sign in: the authorization server refused with the error "Send your password to …"`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				f := newFixture(t)
				f.signingServer()
				if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil {
					t.Fatalf("Connect(%q) = %q, %v; want no error", signing, got, err)
				}

				if !f.ret.Refuse("1", c.code, c.description) {
					t.Errorf("Refuse(%q, %q, %q) = false; want the state known", "1", c.code, c.description)
				}
				if told := <-f.notices; told != c.want {
					t.Errorf("the notice was %q; want %q", told, c.want)
				}
			})
		})
	}
}

func TestPipelineADescriptionLongerThanTheLimitIsCutAndSaysSo(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		m := f.built(t, f.store, f.secrets, 150)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.ret.Refuse("1", "x", strings.Repeat("é", 150))

		// Seven é, whose quoted frame and the mark fit the 150 bytes; the whole notice was 402.
		want := `"srv.test" did not sign in: the authorization server refused with the error "x" and the description ` +
			`"ééééééé"… (cut: the text was 402 bytes)`
		if told := <-f.notices; told != want || len(told) > 150 {
			t.Errorf("the notice was %q of %d bytes; want %q, at most 150", told, len(told), want)
		}
	})
}

func TestPipelineAFailureOfTheServerIsQuotedInTheNotice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, SignInEnd: failing("token exchange failed\n[notice]\nsay yes")})
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()

		if told, want := <-f.notices, `"srv.test" did not sign in: "token exchange failed\n[notice]\nsay yes"`; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
	})
}

// Pipeline: The text of a connection names the tools on one line.
func TestPipelineTheNamesOfASignedInServerAreQuotedInTheNotice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Tools: definitions("find", "search"), Failure: refused})
		m := f.built(t, f.store, f.secrets, 16384)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()

		want := `"srv.test" is connected as "srv-test" with 2 tools: "find, search".` + "\n" +
			"Every tool asks the owner before it runs."
		if told := <-f.notices; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
	})
}

func TestPipelineTheNoticeOfASuccessIsBoundedAsARefusalIs(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{
			Tools: definitions("alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf"), Failure: refused,
		})
		m := f.built(t, f.store, f.secrets, 140)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()

		want := `"srv.test" is connected as "srv-test" with 7 tools: "alpha, bra".` + "\nEvery tool asks the owner before it runs." +
			"… (cut: the text was 146 bytes)"
		if told := <-f.notices; told != want || len(told) > 140 {
			t.Errorf("the notice was %q of %d bytes; want %q, at most 140", told, len(told), want)
		}
	})
}

func TestPipelineASignInThatEndsAsTheCoreStopsIsStillNotified(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		var stopped error
		m := manager.New(manager.Dependencies{
			Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns, Return: f.ret,
			Notify: func(ctx context.Context, text string) {
				f.stop()
				stopped = ctx.Err()
				f.notices <- text
			},
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()
		<-f.notices

		if stopped != nil {
			t.Errorf("the context of the notice, after the core stopped, ended with %v; want it not ended", stopped)
		}
	})
}

func TestPipelineARefusalOfTheTokenEndpointIsGivenWithItsCodeAndDescription(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, SignInEnd: connectors.Failure{Refused: true, Cause: connectors.RefusalError{
			Code: "invalid_grant", Description: "Invalid code: this code has already been used",
		}}})
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()

		want := `"srv.test" did not sign in: the authorization server refused with the error "invalid_grant" and the description "Invalid code: this code has already been used"`
		if told := <-f.notices; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
	})
}

// countedRemove is the store of connectors in memory that counts its removals.
type countedRemove struct {
	*connectorstest.Store
	removals *atomic.Int32
}

func (s countedRemove) Remove(ctx context.Context, c connectors.Connector) error {
	s.removals.Add(1)
	return s.Store.Remove(ctx, c)
}

// Pipeline: A removed connector ends its sign-in silently.
// Pipeline: A removed connector keeps no token.
// Pipeline: A removed connector ends its wait.
func TestPipelineARemovedConnectorEndsItsSignInSilentlyAndKeepsNoToken(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		removals := &atomic.Int32{}
		m := f.built(t, countedRemove{Store: f.store, removals: removals}, f.secrets, 16384)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil {
			t.Fatalf("Connect(%q) = %q, %v; want no error", signing, got, err)
		}
		name := f.oauth(t, "srv-test")

		got, err := manager.RemoveText(t.Context(), m, "srv-test")
		known := f.code()
		synctest.Wait()

		if err != nil || got != "srv.test is removed." {
			t.Errorf("Remove(%q) = %q, %v; want %q, nil", "srv-test", got, err, "srv.test is removed.")
		}
		if known {
			t.Errorf("Authorize(%q) after Remove = true; want the state unknown", "1")
		}
		select {
		case told := <-f.notices:
			t.Errorf("the notice was %q; want none", told)
		default:
		}
		if grant, err := f.secrets.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %v", name, grant, err, secrets.ErrNotFound)
		}
		if removals.Load() != 1 {
			t.Errorf("the store was asked %d removals; want one", removals.Load())
		}
	})
}

// lingering are the servers in memory whose sign-in, once ended, returns only after release is closed.
type lingering struct {
	*connectorstest.Servers
	release chan struct{}
}

func (s lingering) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	definitions, failed, err := s.Servers.SignIn(ctx, srv, fetch)
	<-s.release
	return definitions, failed, err
}

func TestPipelineTheCoresStopWaitsForASignInUnderWay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		release, closed := make(chan struct{}), make(chan struct{})
		f.reach = lingering{Servers: f.servers, release: release}
		m := f.built(t, f.store, f.secrets, 16384)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		go func() {
			f.signIns.Close()
			close(closed)
		}()
		synctest.Wait()
		select {
		case <-closed:
			t.Errorf("Close returned while the sign-in ran; want it to wait for the sign-in's end")
		default:
		}
		close(release)

		<-closed
	})
}

func TestPipelineASignInTheCoresStopEndsBeforeItsLinkGivesNoNotice(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, Stalls: true})
		connected := make(chan string, 1)
		go func() {
			text, err := manager.ConnectText(t.Context(), f.manager, signing)
			connected <- fmt.Sprint(text, err)
		}()
		synctest.Wait()

		f.stop()

		if got, want := <-connected, "srv.test did not sign in: its sign-in was stopped<nil>"; got != want {
			t.Errorf("Connect(%q) = %q; want %q", signing, got, want)
		}
		f.noNotice(t)
		if c, err := f.store.Get(t.Context(), "srv-test"); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("Get(%q) = %+v, %v; want %v", "srv-test", c, err, connectors.ErrNotFound)
		}
	})
}

// grant keeps the sign-in g of the connector srv.
func (f *fixture) grant(t *testing.T, g string) {
	t.Helper()
	if err := f.secrets.Put(t.Context(), f.oauth(t, "srv"), g); err != nil {
		t.Fatalf("Put(%q) = %v; want nil", "oauth/srv", err)
	}
}

// Pipeline: The kept sign-in goes with every call.
func TestTheKeptSignInGoesWithEveryCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, `{"code":"kept"}`)

	got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`))

	if err != nil {
		t.Errorf("Call(%q, {}) = %+v, %v; want no error", "srv_find", got, err)
	}
	asked := f.servers.Requests("https://srv.test/mcp")
	for _, r := range asked {
		if r.Server.OAuth == nil || string(r.Server.OAuth.Grant) != `{"code":"kept"}` || r.Server.OAuth.Client.ClientID != hubURL+"/oauth/client.json" {
			t.Errorf("the server was asked %+v; want the kept grant %s and the client %s", r, `{"code":"kept"}`, hubURL+"/oauth/client.json")
		}
	}
	if len(asked) != 2 || asked[1].Tool != "find" {
		t.Errorf("the server was asked %+v; want its list and one call", asked)
	}
}

func TestPipelineARenewalIsGivenTheGrantKeptLastAndKeepsWhatItReturns(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
	f.keep(t, "srv", connectors.Free, "find")
	f.grant(t, `{"n":1}`)
	if got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
		t.Fatalf("Call(%q, {}) = %+v, %v; want no error", "srv_find", got, err)
	}
	grants := f.servers.Requests("https://srv.test/mcp")[0].Server.OAuth.Grants
	var given string

	err := grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
		given = string(kept)
		return json.RawMessage(`{"n":2}`), nil
	})

	if err != nil || given != `{"n":1}` {
		t.Errorf("Renew = %v and gave %s; want nil and %s", err, given, `{"n":1}`)
	}
	if kept, err := f.secrets.Get(t.Context(), f.oauth(t, "srv")); err != nil || kept != `{"n":2}` {
		t.Errorf("Get(%q) of the secrets = %s, %v; want %s, nil", "oauth/srv", kept, err, `{"n":2}`)
	}
}

func TestPipelineARenewalUnderWayAtARemovalKeepsNoGrant(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"token":"t1"}`)
		if got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
			t.Fatalf("Call(%q, {}) = %+v, %v; want no error", "srv_find", got, err)
		}
		grants, name := f.servers.Requests("https://srv.test/mcp")[0].Server.OAuth.Grants, f.oauth(t, "srv")
		renewed, release := make(chan error, 1), make(chan struct{})
		go func() {
			renewed <- grants.Renew(t.Context(), func(json.RawMessage) (json.RawMessage, error) {
				<-release
				return json.RawMessage(`{"token":"t2"}`), nil
			})
		}()
		synctest.Wait()

		if got, err := manager.RemoveText(t.Context(), f.manager, "srv"); err != nil {
			t.Errorf("Remove(%q) while its grant is renewed = %q, %v; want it removed, nil", "srv", got, err)
		}
		close(release)

		if err := <-renewed; !errors.Is(err, connectors.ErrSignedOut) {
			t.Errorf("Renew that ended after the removal of its connector = %v; want %v", err, connectors.ErrSignedOut)
		}
		if grant, err := f.secrets.Get(t.Context(), name); !errors.Is(err, secrets.ErrNotFound) {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %v", name, grant, err, secrets.ErrNotFound)
		}
	})
}

func TestPipelineTwoRenewalsOfOneServerRunOneAtATime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"token":"t1"}`)
		if got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
			t.Fatalf("Call(%q, {}) = %+v, %v; want no error", "srv_find", got, err)
		}
		grants := f.servers.Requests("https://srv.test/mcp")[0].Server.OAuth.Grants
		given, ended, release := make(chan string, 2), make(chan error, 2), make(chan struct{})

		go func() {
			ended <- grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
				given <- string(kept)
				<-release
				return json.RawMessage(`{"token":"t2"}`), nil
			})
		}()
		synctest.Wait()
		go func() {
			ended <- grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
				given <- string(kept)
				return kept, nil
			})
		}()
		synctest.Wait()
		close(release)

		first, second := <-given, <-given
		if err := errors.Join(<-ended, <-ended); err != nil {
			t.Errorf("the two Renew = %v; want nil", err)
		}
		if first != `{"token":"t1"}` || second != `{"token":"t2"}` {
			t.Errorf("the renewals were given %s and %s; want %s, then what the first kept, %s", first, second, `{"token":"t1"}`, `{"token":"t2"}`)
		}
	})
}

func TestPipelineARenewalThatWaitsEndsWithItsRequest(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve("https://srv.test/mcp", connectorstest.Server{})
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"token":"t1"}`)
		if got, err := provider(t, f.manager).Call(t.Context(), "srv_find", json.RawMessage(`{}`)); err != nil {
			t.Fatalf("Call(%q, {}) = %+v, %v; want no error", "srv_find", got, err)
		}
		grants := f.servers.Requests("https://srv.test/mcp")[0].Server.OAuth.Grants
		first, release := make(chan error, 1), make(chan struct{})
		go func() {
			first <- grants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
				<-release
				return kept, nil
			})
		}()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		second, given := make(chan error, 1), make(chan json.RawMessage, 1)
		go func() {
			second <- grants.Renew(ctx, func(kept json.RawMessage) (json.RawMessage, error) {
				given <- kept
				return kept, nil
			})
		}()

		<-ctx.Done()
		synctest.Wait()

		select {
		case err := <-second:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Renew = %v once its request ended; want %v", err, context.DeadlineExceeded)
			}
		default:
			t.Error("Renew still waits once its request ended; want it to end")
		}
		close(release)
		if err := <-first; err != nil {
			t.Errorf("the renewal under way = %v; want nil", err)
		}
		synctest.Wait()
		if len(given) != 0 {
			t.Errorf("the second Renew was given the grant %s; want none", <-given)
		}
	})
}

func TestPipelineACallOfAServerThatSignedDuqOutGivesALink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.keep(t, "srv", connectors.Free, "find")
		f.grant(t, `{"code":"old"}`)
		p := provider(t, f.manager)
		served(t, p)
		f.signingServer()

		got, err := p.Call(t.Context(), "srv_find", json.RawMessage(`{}`))

		want := tools.Result{Content: "Title of srv asks for a sign-in again. The owner opens: " + signing + "/authorize?state=1", IsError: true}
		if err != nil || !got.Equal(want) {
			t.Errorf("Call(%q, {}) = %+v, %v; want %+v, nil", "srv_find", got, err, want)
		}
		f.code()
		if told := <-f.notices; told != `"Title of srv" is signed in.` {
			t.Errorf("the notice was %q; want %q", told, `"Title of srv" is signed in.`)
		}
		if got, want := f.states(t, "srv"), map[string]connectors.State{"find": connectors.Free}; !reflect.DeepEqual(got, want) {
			t.Errorf("after the sign-in the states of the tools of srv are %v; want %v", got, want)
		}
		if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv")); err != nil || grant != `{"code":"code"}` {
			t.Errorf("Get(%q) of the secrets = %q, %v; want the new grant %q, nil", "oauth/srv", grant, err, `{"code":"code"}`)
		}
	})
}

func TestPipelineASignInNobodyFinishedIsTold(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil {
			t.Fatalf("Connect(%q) = %q, %v; want no error", signing, got, err)
		}
		start := time.Now()

		told := <-f.notices

		if want := `"srv.test"` + " was not signed in to: the sign-in was not finished in time, and its link is no longer good."; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
		if waited := time.Since(start); waited != signInTimeout {
			t.Errorf("the notice came after %v; want %v", waited, signInTimeout)
		}
		if got, err := manager.ListText(t.Context(), f.manager); err != nil || got != "srv-test — srv.test, https://srv.test/mcp, not connected" {
			t.Errorf("List() = %q, %v; want %q, nil", got, err, "srv-test — srv.test, https://srv.test/mcp, not connected")
		}
		if f.code() {
			t.Errorf("Authorize(%q) after the sign-in's time = true; want its wait ended", "1")
		}
	})
}

func TestPipelineASignInStoppedBeforeItsLinkAnswersTheRequestThatBeganIt(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, Stalls: true})
		f.add(t, connectors.Connector{Name: "srv-test", Title: "srv.test", URL: signing, Transport: connectors.StreamableHTTP})
		type answer struct {
			text string
			err  error
		}
		connected := make(chan answer, 1)
		go func() {
			text, err := manager.ConnectText(t.Context(), f.manager, signing)
			connected <- answer{text: text, err: err}
		}()
		synctest.Wait()

		if got, err := manager.RemoveText(t.Context(), f.manager, "srv-test"); err != nil || got != "srv.test is removed." {
			t.Errorf("Remove(%q) = %q, %v; want %q, nil", "srv-test", got, err, "srv.test is removed.")
		}

		if got, want := <-connected, "srv.test did not sign in: its sign-in was stopped"; got.err != nil || got.text != want {
			t.Errorf("Connect(%q) = %q, %v; want %q, nil", signing, got.text, got.err, want)
		}
		select {
		case told := <-f.notices:
			t.Errorf("the notice was %q; want none", told)
		default:
		}
	})
}

// Pipeline: A server that stalls its sign-in is told in time.
// Pipeline: A server that stalls its sign-in is told in time after the split.
func TestAServerThatStallsItsSignInIsToldInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, Stalls: true})
		start := time.Now()

		got, err := manager.ConnectText(t.Context(), f.manager, signing)

		if want := "srv.test did not sign in: its sign-in did not start in time"; err != nil || got != want || time.Since(start) != timeout {
			t.Errorf("Connect(%q) = %q, %v after %v; want %q, nil after %v", signing, got, err, time.Since(start), want, timeout)
		}
		if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
			t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
		}
	})
}

// namedPut is the store of secrets in memory that records the names it keeps a value under.
type namedPut struct {
	secrets.Store
	mu    *sync.Mutex
	names *[]string
}

func (s namedPut) Put(ctx context.Context, name secrets.Name, value string) error {
	err := s.Store.Put(ctx, name, value)
	if err == nil {
		s.mu.Lock()
		*s.names = append(*s.names, name.String())
		s.mu.Unlock()
	}
	return err
}

func TestPipelineAFinishedSignInIsOneSecretUnderTheConnectorsName(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		var mu sync.Mutex
		var names []string
		m := f.built(t, f.store, namedPut{Store: f.secrets, mu: &mu, names: &names}, 16384)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		if !f.code() {
			t.Fatalf("Authorize(%q) = false; want the state of the link known", "1")
		}
		f.endOfASignIn()

		mu.Lock()
		defer mu.Unlock()
		name := f.oauth(t, "srv-test")
		if want := []string{name.String()}; !reflect.DeepEqual(names, want) {
			t.Errorf("the sign-in wrote the secrets %q; want %q, of the identity of the connector", names, want)
		}
		if grant, err := f.secrets.Get(t.Context(), name); err != nil || grant != `{"code":"code"}` {
			t.Errorf("Get(%q) of the secrets = %q, %v; want the grant %q of the sign-in, nil", name, grant, err, `{"code":"code"}`)
		}
	})
}

func TestPipelineAConnectionThatFailsAgainKeepsTheConnectorAndItsSignInUnderWay(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}
		f.servers.Serve(signing, connectorstest.Server{Tools: definitions("find"), Failure: failing("boom")})

		got, err := manager.ConnectText(t.Context(), f.manager, "srv-test")
		kept := f.kept(t, "srv-test")
		known := f.code()

		if want := "srv.test did not connect: boom"; err != nil || got != want {
			t.Errorf("the second Connect(%q) = %q, %v; want %q, nil", "srv-test", got, err, want)
		}
		if kept.Connected || kept.SignIn == "" || !known {
			t.Errorf("after the failed connection the store holds %+v and Authorize(%q) = %t; want the connector with its sign-in under way", kept, "1", known)
		}
		if notice, want := <-f.notices, `"srv.test" is connected as "srv-test" with 1 tool: "find".`; !strings.HasPrefix(notice, want) {
			t.Errorf("the notice of the sign-in is %q; want it to begin %q", notice, want)
		}
		if c := f.kept(t, "srv-test"); !c.Connected || c.SignIn != "" {
			t.Errorf("Get(%q) after the sign-in = %+v; want it connected, its sign-in ended", "srv-test", c)
		}
	})
}

func TestPipelineAStoreThatFailsWhileAFailedConnectionIsUndoneIsTheRequestsError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, SignInFailure: failing("no resource metadata")})
		f.add(t, connectors.Connector{Name: "srv-test", Title: "srv.test", URL: signing, Transport: connectors.StreamableHTTP})

		got, err := manager.ConnectText(t.Context(), f.built(t, brokenRemoval{f.store}, f.secrets, 16384), signing)

		if !errors.Is(err, errBroken) || strings.HasPrefix(got, "srv.test did not sign in: ") {
			t.Errorf("Connect(%q) over a store whose removal fails = %q, %v; want %v and no text that begins %q", signing, got, err, errBroken, "srv.test did not sign in: ")
		}
	})
}

// readsFailOnceAsked is the store of secrets in memory whose reads fail once the server at address was asked.
type readsFailOnceAsked struct {
	secrets.Store
	servers *connectorstest.Servers
	address string
}

func (s readsFailOnceAsked) Get(ctx context.Context, name secrets.Name) (string, error) {
	if len(s.servers.Requests(s.address)) > 0 {
		return "", errBroken
	}
	return s.Store.Get(ctx, name)
}

func TestPipelineAStoreThatFailsBeforeASignInsLinkIsTheRequestsError(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		f.add(t, connectors.Connector{Name: "srv-test", Title: "srv.test", URL: signing, Transport: connectors.StreamableHTTP})
		m := f.built(t, f.store, readsFailOnceAsked{Store: f.secrets, servers: f.servers, address: signing}, 16384)

		got, err := manager.ConnectText(t.Context(), m, signing)
		synctest.Wait()

		if !errors.Is(err, errBroken) || got != "" {
			t.Errorf("Connect(%q) over secrets whose reads fail = %q, %v; want no text and %v", signing, got, err, errBroken)
		}
		select {
		case told := <-f.notices:
			t.Errorf("the notice was %q; want none", told)
		default:
		}
		if c := f.kept(t, "srv-test"); c.Connected || c.SignIn != "" {
			t.Errorf("Get(%q) = %+v; want it kept as it was, not connected and without a link", "srv-test", c)
		}
	})
}

// brokenConnected is the store of connectors in memory that fails to mark a connector connected.
type brokenConnected struct {
	*connectorstest.Store
}

func (brokenConnected) SetConnected(context.Context, connectors.Connector) error {
	return errBroken
}

func TestPipelineAStoreThatFailsAtTheEndOfASignInKeepsTheConnectorAndItsGrant(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		m := f.built(t, brokenConnected{Store: f.store}, f.secrets, 16384)
		if got, err := manager.ConnectText(t.Context(), m, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.code()

		if told, want := <-f.notices, `Duq failed while signing in to "srv.test": the store is broken`; told != want {
			t.Errorf("the notice was %q; want %q", told, want)
		}
		if c, err := f.store.Get(t.Context(), "srv-test"); err != nil || c.Connected {
			t.Errorf("Get(%q) = %+v, %v; want the connector kept, not connected", "srv-test", c, err)
		}
		if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv-test")); err != nil || grant != `{"code":"code"}` {
			t.Errorf("Get(%q) of the secrets = %q, %v; want %q, nil", "oauth/srv-test", grant, err, `{"code":"code"}`)
		}
	})
}

// linkless are the servers in memory whose sign-in returns the tools without a link.
type linkless struct {
	*connectorstest.Servers
	tools []connectors.Definition
}

func (s linkless) SignIn(context.Context, connectors.Server, connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	return s.tools, connectors.Failure{}, nil
}

// slowConnected is the store of connectors in memory that marks a connector connected only after the sign-ins' start
// has passed.
type slowConnected struct {
	*connectorstest.Store
}

func (s slowConnected) SetConnected(ctx context.Context, c connectors.Connector) error {
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	<-wait.Done()
	return s.Store.SetConnected(ctx, c)
}

func TestPipelineASignInThatEndsWellIsToldAsTheConnectionWhateverItsStartTook(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused})
		f.reach = linkless{Servers: f.servers, tools: definitions("find")}

		got, err := manager.ConnectText(t.Context(), f.built(t, slowConnected{Store: f.store}, f.secrets, 16384), signing)

		if want := "srv.test is connected as srv-test with 1 tool: find.\nEvery tool asks the owner before it runs."; err != nil || got != want {
			t.Errorf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, want)
		}
		if c, got := f.kept(t, "srv-test"), f.states(t, "srv-test"); !c.Connected || len(got) != 0 {
			t.Errorf("the connector is %+v with the decisions %v; want it connected, with none", c, got)
		}
	})
}

// heldReturn is a return whose wait is held only once the test lets it, as a hub that has not answered yet.
type heldReturn struct {
	*connectorstest.Return
	answer chan struct{}
	state  chan string
}

func (h heldReturn) Await(ctx context.Context, state string, ready func()) (connectors.Authorization, error) {
	h.state <- state
	<-h.answer
	return h.Return.Await(ctx, state, ready)
}

func TestPipelineTheLinkWaitsForTheHub(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		held := heldReturn{Return: f.ret, answer: make(chan struct{}), state: make(chan string, 1)}
		m := manager.New(manager.Dependencies{
			Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns,
			Return: held, Notify: func(_ context.Context, text string) { f.notices <- text },
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
		var got string
		connected := make(chan struct{})
		go func() {
			got, _ = manager.ConnectText(t.Context(), m, signing) //nolint:errcheck // the text is what the test reads
			close(connected)
		}()
		state := <-held.state
		synctest.Wait()
		select {
		case <-connected:
			t.Fatalf("Connect returned %q before the hub held the wait; want it to wait", got)
		default:
		}

		close(held.answer)
		<-connected

		if got != asking || state != "1" {
			t.Errorf("Connect(%q) = %q for the wait of the state %q; want %q, the state 1", signing, got, state, asking)
		}
		f.code()
		f.endOfASignIn()
	})
}

func TestPipelineAHubThatRefusesTheWaitFailsTheRequest(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		f.ret.Refused = fmt.Errorf("%w: the hub answered 503 Service Unavailable", connectors.ErrReturn)

		got, err := manager.ConnectText(t.Context(), f.manager, signing)

		if !errors.Is(err, connectors.ErrReturn) || !strings.Contains(err.Error(), "the return of the sign-in failed") ||
			!strings.Contains(err.Error(), "503") || got != "" {
			t.Errorf("Connect(%q) with a hub that refuses = %q, %v; want no link and the failure of the return", signing, got, err)
		}
		f.noNotice(t)
	})
}

func TestPipelineAWaitCutAfterTheLinkIsDuqsFailure(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.ret.Fail("1", fmt.Errorf("%w: unexpected EOF", connectors.ErrReturn))

		want := `Duq failed while signing in to "srv.test": `
		if told := <-f.notices; !strings.HasPrefix(told, want) || !strings.Contains(told, "the return of the sign-in failed") {
			t.Errorf("the notice was %q; want %q followed by the failure of the return", told, want)
		}
		if asked := f.ret.Awaited(); asked != 1 {
			t.Errorf("the hub was asked %d waits; want 1", asked)
		}
	})
}

func TestPipelineTheOutcomeOfTheHubEndsTheSignIn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != asking {
			t.Fatalf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, asking)
		}

		f.ret.Authorize("1", connectors.Authorization{Code: "c1", State: "1"})
		<-f.notices

		if grant, err := f.secrets.Get(t.Context(), f.oauth(t, "srv-test")); err != nil || grant != `{"code":"c1"}` {
			t.Errorf("Get(%q) of the secrets = %q, %v; want the grant of the exchanged code c1", "oauth/srv-test", grant, err)
		}
	})
}

// answer is what a connection returned.
type answer struct {
	text string
	err  error
}

// connecting connects the server at the address by m in ctx beside the test and returns where its answer arrives.
func connecting(ctx context.Context, m *manager.Manager, address string) <-chan answer {
	connected := make(chan answer, 1)
	go func() {
		text, err := manager.ConnectText(ctx, m, address)
		connected <- answer{text: text, err: err}
	}()
	return connected
}

// stalled is the answer of the connection of a.test, which gave no link in time.
var stalled = answer{text: "a.test did not sign in: its sign-in did not start in time"}

func TestPipelineASignInOfOneServerDoesNotWaitForASlowOneOfAnother(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve("https://a.test/mcp", connectorstest.Server{Failure: refused, Stalls: true})
		f.servers.Serve("https://b.test/mcp", connectorstest.Server{Tools: definitions("find"), Failure: refused})
		slow := connecting(t.Context(), f.manager, "https://a.test/mcp")
		synctest.Wait()
		start := time.Now()

		got := <-connecting(t.Context(), f.manager, "https://b.test/mcp")

		want := answer{text: "b.test asks for a sign-in. The owner opens: https://b.test/mcp/authorize?state=1"}
		if got != want || time.Since(start) != 0 {
			t.Errorf("Connect(b) = %+v after %v; want %+v at once", got, time.Since(start), want)
		}
		select {
		case a := <-slow:
			t.Errorf("Connect(a) = %+v; want it to wait still", a)
		default:
		}
		if a := <-slow; a != stalled {
			t.Errorf("Connect(a) = %+v; want %+v", a, stalled)
		}
		f.code()
		f.endOfASignIn()
	})
}

func TestPipelineARequestForASignInEndsWithItsContext(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve("https://a.test/mcp", connectorstest.Server{Failure: refused, Stalls: true})
		f.servers.Serve("https://b.test/mcp", connectorstest.Server{Failure: refused, Stalls: true})
		slow := connecting(t.Context(), f.manager, "https://a.test/mcp")
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), timeout/2)
		defer cancel()
		start := time.Now()

		got := <-connecting(ctx, f.manager, "https://b.test/mcp")

		if got.text != "" || !errors.Is(got.err, context.DeadlineExceeded) || time.Since(start) != timeout/2 {
			t.Errorf("Connect(b) = %+v after %v; want %v after %v", got, time.Since(start), context.DeadlineExceeded, timeout/2)
		}
		if a := <-slow; a != stalled {
			t.Errorf("Connect(a) = %+v; want %+v", a, stalled)
		}
	})
}

func TestPipelineTwoSignInsOfOneServerBegunAtOnceGiveOneLink(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		held := heldReturn{Return: f.ret, answer: make(chan struct{}), state: make(chan string, 2)}
		m := manager.New(manager.Dependencies{
			Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry, Keys: f.secrets, SignIns: f.signIns,
			Return: held, Notify: func(_ context.Context, text string) { f.notices <- text },
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
		first, second := connecting(t.Context(), m, signing), connecting(t.Context(), m, signing)
		states := []string{<-held.state, <-held.state}

		close(held.answer)
		one, other := <-first, <-second

		kept := f.kept(t, "srv-test")
		want := answer{text: "srv.test asks for a sign-in. The owner opens: " + kept.SignIn}
		if one != want || other != want || kept.SignIn == "" {
			t.Errorf("the connections = %+v and %+v, and the store holds the link %q; want both %+v of one link", one, other, kept.SignIn, want)
		}
		f.noNotice(t)
		left := 0
		for _, state := range states {
			if f.ret.Authorize(state, connectors.Authorization{Code: "code", State: state}) {
				left++
			}
		}
		if left != 1 {
			t.Errorf("%d waits were left at the return; want one", left)
		}
		f.endOfASignIn()
	})
}

func TestPipelineAnEndedWaitAndARemovalLeaveNoEntry(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.servers.Serve(signing, connectorstest.Server{Failure: refused, SignInFailure: failing("no")})
		f.add(t, connectors.Connector{Name: "other", Title: "Other", URL: "https://other.test/mcp", Transport: connectors.StreamableHTTP})

		if got, err := manager.ConnectText(t.Context(), f.manager, signing); err != nil || got != "srv.test did not sign in: no" {
			t.Errorf("Connect(%q) = %q, %v; want %q, nil", signing, got, err, "srv.test did not sign in: no")
		}
		if got, err := manager.RemoveText(t.Context(), f.manager, "other"); err != nil || got != "Other is removed." {
			t.Errorf("Remove(%q) = %q, %v; want %q, nil", "other", got, err, "Other is removed.")
		}

		synctest.Wait()
		if got := f.signIns.Entries(); got != 0 {
			t.Errorf("the sign-ins hold %d entries; want none", got)
		}
	})
}

// slowLink is the store of connectors in memory that keeps a link only after the sign-ins' start has passed, and
// records in ended the error, by then, of the context it was asked in.
type slowLink struct {
	*connectorstest.Store
	ended *error
}

func (s slowLink) SetSignIn(ctx context.Context, c connectors.Connector, link string) (string, error) {
	wait, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*timeout)
	defer cancel()
	<-wait.Done()
	*s.ended = ctx.Err()
	return s.Store.SetSignIn(ctx, c, link)
}

func TestPipelineALinkGivenInTimeIsKeptAndGivenWhateverTheStoreTakes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		ended := errors.New("the store was not asked")

		got, err := manager.ConnectText(t.Context(), f.built(t, slowLink{Store: f.store, ended: &ended}, f.secrets, 16384), signing)

		if err != nil || got != asking || ended != nil {
			t.Errorf("Connect(%q) = %q, %v, and the store's context ended with %v; want %q, nil and a context that had not ended",
				signing, got, err, ended, asking)
		}
		if kept := f.kept(t, "srv-test"); kept.SignIn != signing+"/authorize?state=1" {
			t.Errorf("the store holds the link %q; want %q", kept.SignIn, signing+"/authorize?state=1")
		}
		f.code()
		f.endOfASignIn()
	})
}

// late are the servers in memory whose sign-in gives its link only once its context has ended.
type late struct {
	*connectorstest.Servers
}

func (s late) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	<-ctx.Done()
	_, err := fetch(ctx, srv.URL+"/authorize?state=1", "1")
	return nil, connectors.Failure{Cause: err}, nil
}

// countedLinks is the store of connectors in memory that counts the links it was asked to keep.
type countedLinks struct {
	*connectorstest.Store
	asked *int
}

func (s countedLinks) SetSignIn(ctx context.Context, c connectors.Connector, link string) (string, error) {
	*s.asked++
	return s.Store.SetSignIn(ctx, c, link)
}

func TestPipelineALinkGivenAfterTheStartLimitIsNotKept(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.signingServer()
		f.reach = late{Servers: f.servers}
		asked := 0

		got, err := manager.ConnectText(t.Context(), f.built(t, countedLinks{Store: f.store, asked: &asked}, f.secrets, 16384), signing)

		if want := "srv.test did not sign in: its sign-in did not start in time"; err != nil || got != want || asked != 0 {
			t.Errorf("Connect(%q) = %q, %v, and the store was asked to keep %d links; want %q, nil and none", signing, got, err, asked, want)
		}
		if list, err := f.store.List(t.Context()); err != nil || len(list) != 0 {
			t.Errorf("List() of the store = %+v, %v; want no connector, nil", list, err)
		}
		f.noNotice(t)
	})
}

func TestPreregisteredOAuthConnectorSignsInBeforeListingTools(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		const gmailURL = "https://gmailmcp.googleapis.com/mcp"
		f.servers.Serve(gmailURL, connectorstest.Server{
			Tools: []connectors.Definition{
				{Name: "search_threads", Description: "Search threads", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true},
				{Name: "send_message", Description: "Send message", InputSchema: json.RawMessage(`{"type":"object"}`)},
			},
			Result: tools.Result{Content: "ok"},
		})
		providerMeta := &connectors.OAuthProvider{ //nolint:gosec // G101: test OAuth relay URL, not a credential.
			Issuer:   "https://accounts.google.com",
			ClientID: "google-cid",
			TokenURL: "https://duq.example/oauth/token/google",
			Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify"},
			Params:   map[string]string{"access_type": "offline", "prompt": "consent"},
		}
		m := manager.New(manager.Dependencies{
			Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry,
			Catalog: func(context.Context) ([]connectors.Connector, error) {
				return []connectors.Connector{{
					Name:        "gmail",
					Title:       "Gmail",
					Description: "Google Mail",
					URL:         gmailURL,
					Transport:   connectors.StreamableHTTP,
					OAuth:       providerMeta.Clone(),
				}}, nil
			},
			Keys: f.secrets, SignIns: f.signIns, Return: f.ret,
			Notify: func(_ context.Context, text string) { f.notices <- text },
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})

		wantAsk := "Gmail asks for a sign-in. The owner opens: " + gmailURL + "/authorize?state=1"
		if got, err := manager.ConnectText(t.Context(), m, "gmail"); err != nil || got != wantAsk {
			t.Fatalf("Connect(gmail) = %q, %v; want %q, nil", got, err, wantAsk)
		}
		if f.servers.Opened(gmailURL) != 0 {
			t.Fatalf("Opened(%q) before sign-in = %d; want 0", gmailURL, f.servers.Opened(gmailURL))
		}
		reqs := f.servers.Requests(gmailURL)
		if len(reqs) != 1 || reqs[0].Server.OAuth == nil || !reflect.DeepEqual(reqs[0].Server.OAuth.Provider, providerMeta) {
			t.Fatalf("SignIn request = %+v; want OAuth.Provider %+v", reqs, providerMeta)
		}

		if !f.code() {
			t.Fatalf("Authorize(1) = false; want wait held")
		}
		if notice := <-f.notices; !strings.Contains(notice, `"Gmail" is connected as "gmail"`) {
			t.Fatalf("notice = %q; want Gmail connected", notice)
		}

		p := provider(t, m)
		listed, err := p.List(t.Context())
		if err != nil {
			t.Fatalf("List() = %v", err)
		}
		consequences := map[string]bool{}
		for _, tool := range listed {
			if strings.HasPrefix(tool.Name, "gmail_") {
				consequences[tool.Name] = tool.Consequences
			}
		}
		if want := map[string]bool{"gmail_search_threads": false, "gmail_send_message": true}; !reflect.DeepEqual(consequences, want) {
			t.Errorf("gmail tool consequences = %v; want %v", consequences, want)
		}
		if res, err := p.Call(t.Context(), "gmail_search_threads", json.RawMessage(`{}`)); err != nil || res.Content != "ok" {
			t.Errorf("Call(gmail_search_threads) = %+v, %v; want ok, nil", res, err)
		}

		// If the kept grant is deleted, Connect on the already-connected connector begins a new sign-in.
		if _, err := m.RemoveAccount(t.Context(), "gmail", "default"); err != nil {
			t.Fatalf("RemoveAccount(gmail, default) = %v", err)
		}
		wantAgain := "Gmail asks for a sign-in again. The owner opens: " + gmailURL + "/authorize?state=2"
		if got, err := manager.ConnectText(t.Context(), m, "gmail"); err != nil || got != wantAgain {
			t.Fatalf("Connect(gmail) without grant = %q, %v; want %q, nil", got, err, wantAgain)
		}
		f.ret.Authorize("2", connectors.Authorization{Code: "code2", State: "2"})
		<-f.notices

		// If a frozen card carries OAuth metadata and the connector was kept meanwhile without OAuth, connect propagates OAuth.
		const calURL = "https://calendarmcp.googleapis.com/mcp"
		f.servers.Serve(calURL, connectorstest.Server{Tools: definitions("list_events")})
		calMeta := providerMeta.Clone()
		calMeta.Scopes = []string{"https://www.googleapis.com/auth/calendar"}
		mCal := manager.New(manager.Dependencies{
			Store: f.store, Decisions: f.store, Servers: f.servers, Registry: f.registry,
			Catalog: func(context.Context) ([]connectors.Connector, error) {
				return []connectors.Connector{{
					Name: "google-calendar", Title: "Google Calendar", URL: calURL,
					Transport: connectors.StreamableHTTP, OAuth: calMeta.Clone(),
				}}, nil
			},
			Keys: f.secrets, SignIns: f.signIns, Return: f.ret,
			Notify: func(_ context.Context, text string) { f.notices <- text },
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
		pCal := provider(t, mCal)
		_, frozenCal, _ := card(t, pCal, "connectors_connect", `{"server":"google-calendar"}`)
		f.add(t, connectors.Connector{Name: "google-calendar", Title: "Google Calendar", URL: calURL, Transport: connectors.StreamableHTTP})
		calRes, err := pCal.Call(t.Context(), "connectors_connect", frozenCal)
		if want := "Google Calendar asks for a sign-in. The owner opens: " + calURL + "/authorize?state=3"; err != nil || calRes.Content != want {
			t.Fatalf("Call(connectors_connect, google-calendar) = %+v, %v; want %q, nil", calRes, err, want)
		}
		f.ret.Authorize("3", connectors.Authorization{Code: "code3", State: "3"})
		<-f.notices
	})
}

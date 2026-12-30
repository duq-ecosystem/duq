package manager_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tools"
)

type oauthTestGrant struct {
	Account string   `json:"account,omitempty"`
	Scopes  []string `json:"scopes,omitempty"`
	Token   string   `json:"token"`
}

type oauthServers struct {
	*connectorstest.Servers
	mu          sync.Mutex
	signInCount int
	signIns     []connectors.Server
	byCode      map[string]oauthTestGrant
	rejected    map[string]bool
}

func (s *oauthServers) RejectToken(tok string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rejected == nil {
		s.rejected = map[string]bool{}
	}
	s.rejected[tok] = true
}

func newOAuthServers(byCode map[string]oauthTestGrant) *oauthServers {
	return &oauthServers{
		Servers: connectorstest.NewServers(),
		byCode:  byCode,
	}
}

func (s *oauthServers) SignIns() []connectors.Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.signIns)
}

func (s *oauthServers) SignIn(ctx context.Context, srv connectors.Server, fetch connectors.Fetch) ([]connectors.Definition, connectors.Failure, error) {
	s.mu.Lock()
	s.signInCount++
	state := strconv.Itoa(s.signInCount)
	cloned := srv
	if srv.OAuth != nil {
		cp := *srv.OAuth
		cp.Provider = srv.OAuth.Provider.Clone()
		cloned.OAuth = &cp
	}
	s.signIns = append(s.signIns, cloned)
	s.mu.Unlock()

	a, err := fetch(ctx, strings.TrimSuffix(srv.URL, "/")+"/authorize?state="+state, state)
	if err != nil {
		return nil, connectors.Failure{}, err
	}
	s.mu.Lock()
	tg, ok := s.byCode[a.Code]
	s.mu.Unlock()
	if !ok {
		tg = oauthTestGrant{Token: "tok-" + a.Code}
	}
	raw, err := json.Marshal(tg)
	if err != nil {
		return nil, connectors.Failure{}, err
	}
	if err := srv.OAuth.Grants.Keep(ctx, raw); err != nil {
		return nil, connectors.Failure{}, err
	}
	sess, failed, err := s.Servers.Open(ctx, srv)
	if failed.Occurred() || err != nil {
		return nil, failed, err
	}
	defer sess.Close()
	return sess.Tools(ctx)
}

func (s *oauthServers) Open(ctx context.Context, srv connectors.Server) (connectors.Session, connectors.Failure, error) {
	sess, failed, err := s.Servers.Open(ctx, srv)
	if failed.Occurred() || err != nil {
		return nil, failed, err
	}
	return &oauthSession{Session: sess, server: srv, parent: s}, connectors.Failure{}, nil
}

type oauthSession struct {
	connectors.Session
	server connectors.Server
	parent *oauthServers
}

func (o *oauthSession) Instructions() string {
	if inst, ok := o.Session.(connectors.Instructed); ok {
		return inst.Instructions()
	}
	return ""
}

func (o *oauthSession) Call(ctx context.Context, tool string, arguments json.RawMessage) (tools.Result, connectors.Failure, error) {
	var g oauthTestGrant
	tok := "none"
	if o.server.OAuth != nil && len(o.server.OAuth.Grant) > 0 {
		if json.Unmarshal(o.server.OAuth.Grant, &g) == nil && g.Token != "" {
			tok = g.Token
		}
	}
	o.parent.mu.Lock()
	rej := o.parent.rejected[tok]
	o.parent.mu.Unlock()
	if rej {
		return tools.Result{}, connectors.Failure{Refused: true, Cause: connectors.ErrSignedOut}, nil
	}
	res, failed, err := o.Session.Call(ctx, tool, arguments)
	if failed.Occurred() || err != nil {
		return res, failed, err
	}
	return tools.Result{Content: tok + ":" + tool + ":" + string(arguments)}, connectors.Failure{}, nil
}

func testProviderKey(issuer, clientID string) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(issuer, "/") + "\n" + clientID))
	return hex.EncodeToString(sum[:])
}

func inspectAccountSchema(t *testing.T, schema json.RawMessage) (present, required bool, enum []string, def string) {
	t.Helper()
	var root struct {
		Properties map[string]struct {
			Type        string   `json:"type"`
			Description string   `json:"description"`
			Enum        []string `json:"enum"`
			Default     string   `json:"default"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(schema, &root); err != nil {
		t.Fatalf("Unmarshal schema %s: %v", schema, err)
	}
	prop, ok := root.Properties["account"]
	if !ok {
		return false, false, nil, ""
	}
	if prop.Type != "string" || prop.Description == "" {
		t.Errorf("account property = %+v; want type=string and non-empty description", prop)
	}
	return true, slices.Contains(root.Required, "account"), prop.Enum, prop.Default
}

// Pipeline: Provider accounts are shared across connectors and every tool exposes account
func TestProviderAccountsSharedAcrossConnectorsAndUniformAccountSchema(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const (
			gmailURL = "https://gmailmcp.googleapis.com/mcp"
			calURL   = "https://calendarmcp.googleapis.com/mcp"
		)
		srv := newOAuthServers(map[string]oauthTestGrant{
			"code-owner": {
				Account: "owner@example.com",
				Scopes: []string{
					"https://www.googleapis.com/auth/userinfo.email",
					"https://www.googleapis.com/auth/userinfo.profile",
					"https://www.googleapis.com/auth/gmail.modify",
					"https://www.googleapis.com/auth/calendar",
				},
				Token: "tok-owner",
			},
		})
		srv.Serve(gmailURL, connectorstest.Server{
			Tools: []connectors.Definition{
				{
					Name:        "search_threads",
					Description: "Search threads",
					InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}},"required":["q"]}`),
					ReadOnly:    true,
				},
				{
					Name:        "send_message",
					Description: "Send message",
					InputSchema: json.RawMessage(`{"type":"object","properties":{"to":{"type":"string"}},"required":["to"]}`),
				},
			},
		})
		srv.Serve(calURL, connectorstest.Server{
			Tools: []connectors.Definition{
				{
					Name:        "list_events",
					Description: "List events",
					InputSchema: json.RawMessage(`{"type":"object"}`),
					ReadOnly:    true,
				},
			},
		})

		sharedOAuth := &connectors.OAuthProvider{ //nolint:gosec // G101: test OAuth relay URL, not a credential.
			Issuer:   "https://accounts.google.com/",
			ClientID: "google-workspace-cid",
			TokenURL: "https://duq.example/oauth/token/google",
			Scopes: []string{
				"email",
				"profile",
				"https://www.googleapis.com/auth/gmail.modify",
				"https://www.googleapis.com/auth/calendar",
			},
			Params: map[string]string{"access_type": "offline", "prompt": "consent"},
		}

		store := connectorstest.New()
		keys := store.Secrets()
		ret := connectorstest.NewReturn()
		notices := make(chan string, 4)
		run, stop := context.WithCancel(t.Context())
		defer stop()
		signIns := manager.NewSignIns(run)
		defer signIns.Close()

		m := manager.New(manager.Dependencies{
			Store: store, Decisions: store, Servers: srv, Registry: &connectorstest.Registry{},
			Catalog: func(context.Context) ([]connectors.Connector, error) {
				gmailMeta := sharedOAuth.Clone()
				gmailMeta.Issuer = "https://accounts.google.com"
				return []connectors.Connector{
					{Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: gmailMeta},
					{Name: "google-calendar", Title: "Google Calendar", URL: calURL, Transport: connectors.StreamableHTTP, OAuth: sharedOAuth.Clone()},
				}, nil
			},
			Keys: keys, SignIns: signIns, Return: ret,
			Notify: func(_ context.Context, text string) { notices <- text },
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
		defer m.Close()

		// 1. Connect gmail -> signs in as owner@example.com.
		out, err := m.Connect(t.Context(), "gmail")
		if err != nil || out.State != "waits for a sign-in" {
			t.Fatalf("Connect(gmail) = %+v, %v; want waits for a sign-in", out, err)
		}
		if !ret.Authorize("1", connectors.Authorization{Code: "code-owner", State: "1"}) {
			t.Fatalf("Authorize(1) = false; want wait held")
		}
		if notice := <-notices; !strings.Contains(notice, `"Gmail" is connected as "gmail"`) {
			t.Fatalf("gmail notice = %q; want Gmail connected", notice)
		}

		// 2. Connect google-calendar -> shares provider grant and connects immediately without a second sign-in!
		calOut, err := m.Connect(t.Context(), "google-calendar")
		if err != nil || calOut.State != "connected" {
			t.Fatalf("Connect(google-calendar) = %+v, %v; want immediate connected", calOut, err)
		}
		if got := len(srv.SignIns()); got != 1 {
			t.Fatalf("SignIns() count = %d; want 1 shared sign-in", got)
		}

		// 3. List shows accounts on both connectors and formatList renders default marker.
		statuses, err := m.List(t.Context())
		if err != nil || len(statuses) != 2 {
			t.Fatalf("List() = %+v, %v; want 2 connectors", statuses, err)
		}
		for _, st := range statuses {
			if !st.SupportsAccounts || !slices.Equal(st.Accounts, []string{"owner@example.com"}) || st.DefaultAccount != "owner@example.com" {
				t.Errorf("status(%s) accounts = (%v, %q, supports=%v); want [owner@example.com], owner@example.com, true",
					st.Connector.Name, st.Accounts, st.DefaultAccount, st.SupportsAccounts)
			}
		}
		listText, err := manager.ListText(t.Context(), m)
		if err != nil || !strings.Contains(listText, "  accounts: owner@example.com (default)") {
			t.Errorf("ListText() = %q, %v; want indented accounts line with (default)", listText, err)
		}

		// 4. Every offered tool of both connectors carries optional account schema property even with 1 account.
		p := provider(t, m)
		allTools, err := p.List(t.Context())
		if err != nil {
			t.Fatalf("provider.List() = %v", err)
		}
		checkedTools := 0
		for _, tl := range allTools {
			if !strings.HasPrefix(tl.Name, "gmail_") && !strings.HasPrefix(tl.Name, "google-calendar_") {
				continue
			}
			checkedTools++
			present, req, enum, def := inspectAccountSchema(t, tl.InputSchema)
			if !present || req || !slices.Equal(enum, []string{"owner@example.com"}) || def != "owner@example.com" {
				t.Errorf("tool %s account schema = (present=%v, required=%v, enum=%v, default=%q)", tl.Name, present, req, enum, def)
			}
		}
		if checkedTools != 3 {
			t.Fatalf("checkedTools = %d; want 3", checkedTools)
		}

		// 5. Calling tools without account forwards clean arguments using owner@example.com's token.
		res1, err := p.Call(t.Context(), "gmail_search_threads", json.RawMessage(`{"q":"is:unread"}`))
		if err != nil || res1.IsError || res1.Content != `tok-owner:search_threads:{"q":"is:unread"}` {
			t.Errorf("Call(gmail_search_threads) = %+v, %v; want tok-owner with clean args", res1, err)
		}
		res2, err := p.Call(t.Context(), "google-calendar_list_events", json.RawMessage(`{}`))
		if err != nil || res2.IsError || res2.Content != `tok-owner:list_events:{}` {
			t.Errorf("Call(google-calendar_list_events) = %+v, %v; want tok-owner with {}", res2, err)
		}
	})
}

// Pipeline: Adding and removing a second OAuth account updates tool enum and approval cards
func TestAddingAndRemovingSecondOAuthAccountUpdatesToolEnumAndApprovalCards(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const gmailURL = "https://gmailmcp.googleapis.com/mcp"
		srv := newOAuthServers(map[string]oauthTestGrant{
			"code-owner": {
				Account: "owner@example.com",
				Scopes:  []string{"https://www.googleapis.com/auth/gmail.modify"},
				Token:   "tok-owner",
			},
			"code-duq": {
				Account: "duq@example.com",
				Scopes:  []string{"https://www.googleapis.com/auth/gmail.modify"},
				Token:   "tok-duq",
			},
		})
		srv.Serve(gmailURL, connectorstest.Server{
			Tools: []connectors.Definition{
				{
					Name:        "search_threads",
					Description: "Search threads",
					InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`),
					ReadOnly:    true,
				},
				{
					Name:        "send_message",
					Description: "Send message\nExtra details",
					InputSchema: json.RawMessage(`{"type":"object","properties":{"to":{"type":"string"}}}`),
				},
			},
		})

		oauthMeta := &connectors.OAuthProvider{ //nolint:gosec // G101: test OAuth relay URL, not a credential.
			Issuer:   "https://accounts.google.com",
			ClientID: "google-workspace-cid",
			TokenURL: "https://duq.example/oauth/token/google",
			Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify"},
			Params:   map[string]string{"access_type": "offline", "prompt": "consent", "login_hint": "owner@example.com"},
		}

		store := connectorstest.New()
		keys := store.Secrets()
		ret := connectorstest.NewReturn()
		notices := make(chan string, 4)
		run, stop := context.WithCancel(t.Context())
		defer stop()
		signIns := manager.NewSignIns(run)
		defer signIns.Close()

		m := manager.New(manager.Dependencies{
			Store: store, Decisions: store, Servers: srv, Registry: &connectorstest.Registry{},
			Catalog: func(context.Context) ([]connectors.Connector, error) {
				return []connectors.Connector{
					{Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: oauthMeta.Clone()},
				}, nil
			},
			Keys: keys, SignIns: signIns, Return: ret,
			Notify: func(_ context.Context, text string) { notices <- text },
		}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
		defer m.Close()

		// Initial sign-in as owner@example.com.
		if _, err := m.Connect(t.Context(), "gmail"); err != nil {
			t.Fatalf("Connect(gmail) = %v", err)
		}
		ret.Authorize("1", connectors.Authorization{Code: "code-owner", State: "1"})
		<-notices

		p := provider(t, m)
		// Warm up session/Held listing before adding second account.
		if _, err := p.List(t.Context()); err != nil {
			t.Fatalf("initial provider.List() = %v", err)
		}

		// Approve and execute connectors_connect with add_account: true.
		addCard, frozenAdd, refused := card(t, p, "connectors_connect", `{"server":"gmail","add_account":true}`)
		wantAddCard := "Add account to Gmail — https://gmailmcp.googleapis.com/mcp (streamable-http)"
		if refused != "" || addCard != wantAddCard {
			t.Fatalf("connectCard(add_account) = (%q, refused=%q); want %q", addCard, refused, wantAddCard)
		}
		addRes, err := p.Call(t.Context(), "connectors_connect", frozenAdd)
		if err != nil || !strings.Contains(addRes.Content, gmailURL+"/authorize?state=2") {
			t.Fatalf("Call(connectors_connect, add_account) = %+v, %v", addRes, err)
		}

		// Verify prompt=select_account consent and login_hint stripped on SignIn request.
		signInReqs := srv.SignIns()
		if len(signInReqs) != 2 {
			t.Fatalf("len(signInReqs) = %d; want 2", len(signInReqs))
		}
		gotParams := signInReqs[1].OAuth.Provider.Params
		if gotParams["prompt"] != "select_account consent" {
			t.Errorf("AddAccount Params[prompt] = %q; want %q", gotParams["prompt"], "select_account consent")
		}
		if _, hasHint := gotParams["login_hint"]; hasHint {
			t.Errorf("AddAccount Params still has login_hint: %v", gotParams)
		}

		// While AddAccount sign-in is pending, ConnectorStatus stays State="connected" and exposes pending Asks URL!
		pendingStatuses, err := m.List(t.Context())
		if err != nil || len(pendingStatuses) != 1 {
			t.Fatalf("List() during AddAccount = %+v, %v", pendingStatuses, err)
		}
		if pendingStatuses[0].State != "connected" || pendingStatuses[0].Asks != gmailURL+"/authorize?state=2" {
			t.Errorf("status during pending AddAccount = %+v; want State=connected and Asks=state=2 URL", pendingStatuses[0])
		}

		// Complete second account sign-in as duq@example.com.
		if !ret.Authorize("2", connectors.Authorization{Code: "code-duq", State: "2"}) {
			t.Fatalf("Authorize(2) = false")
		}
		if notice := <-notices; notice != `"Gmail" signed in account "duq@example.com".` {
			t.Errorf("AddAccount notice = %q; want %q", notice, `"Gmail" signed in account "duq@example.com".`)
		}

		// Verify both Held and Read expose enum: ["owner@example.com", "duq@example.com"], default: "owner@example.com".
		src := source(t, m)
		groups, err := src.Groups(t.Context())
		if err != nil || len(groups) != 1 || len(groups[0].Held) != 2 {
			t.Fatalf("Groups() = %+v, %v; want 1 group with 2 Held tools", groups, err)
		}
		for _, tl := range groups[0].Held {
			present, req, enum, def := inspectAccountSchema(t, tl.InputSchema)
			if !present || req || !slices.Equal(enum, []string{"owner@example.com", "duq@example.com"}) || def != "owner@example.com" {
				t.Errorf("Held tool %s schema = (%v, %v, %v, %q)", tl.Name, present, req, enum, def)
			}
		}

		// Call search_threads for default account, explicit owner@example.com, and duq@example.com (checking account stripping).
		rDef, err := p.Call(t.Context(), "gmail_search_threads", json.RawMessage(`{"q":"inbox"}`))
		if err != nil || rDef.Content != `tok-owner:search_threads:{"q":"inbox"}` {
			t.Errorf("default account call = %+v, %v", rDef, err)
		}
		rDuq, err := p.Call(t.Context(), "gmail_search_threads", json.RawMessage(`{"q":"bot","account":"duq@example.com"}`))
		if err != nil || rDuq.Content != `tok-duq:search_threads:{"q":"bot"}` {
			t.Errorf("duq account call = %+v, %v", rDuq, err)
		}
		rOnlyAcct, err := p.Call(t.Context(), "gmail_search_threads", json.RawMessage(`{"account":"duq@example.com"}`))
		if err != nil || rOnlyAcct.Content != `tok-duq:search_threads:{}` {
			t.Errorf("account-only call = %+v, %v; want clean {}", rOnlyAcct, err)
		}

		// Approval cards stamp resolved account and render [<account>] in card heading.
		defCard, defFrozen, defRefused := card(t, p, "gmail_send_message", `{"to":"alice@example.com"}`)
		if defRefused != "" || defCard != "Gmail [owner@example.com] (gmailmcp.googleapis.com): send_message\nSend message" {
			t.Errorf("default send_message card = (%q, refused=%q)", defCard, defRefused)
		}
		var defMap map[string]string
		if json.Unmarshal(defFrozen, &defMap) != nil || defMap["account"] != "owner@example.com" || defMap["to"] != "alice@example.com" {
			t.Errorf("default frozen args = %s; want stamped owner@example.com", defFrozen)
		}

		duqCard, duqFrozen, duqRefused := card(t, p, "gmail_send_message", `{"to":"bob@example.com","account":"duq@example.com"}`)
		if duqRefused != "" || duqCard != "Gmail [duq@example.com] (gmailmcp.googleapis.com): send_message\nSend message" {
			t.Errorf("duq send_message card = (%q, refused=%q)", duqCard, duqRefused)
		}
		var duqMap map[string]string
		if json.Unmarshal(duqFrozen, &duqMap) != nil || duqMap["account"] != "duq@example.com" || duqMap["to"] != "bob@example.com" {
			t.Errorf("duq frozen args = %s; want stamped duq@example.com", duqFrozen)
		}
		sentDuq, err := p.Call(t.Context(), "gmail_send_message", duqFrozen)
		if err != nil || sentDuq.Content != `tok-duq:send_message:{"to":"bob@example.com"}` {
			t.Errorf("Call(gmail_send_message, duqFrozen) = %+v, %v", sentDuq, err)
		}

		// Two distinct sessions are open on gmailURL (one per account).
		if got := srv.Sessions(gmailURL); got != 2 {
			t.Errorf("open sessions before RemoveAccount = %d; want 2", got)
		}

		// Remove duq@example.com via connectors_remove with account parameter.
		rmCard, rmFrozen, rmRefused := card(t, p, "connectors_remove", `{"connector":"gmail","account":"duq@example.com"}`)
		if rmRefused != "" || rmCard != "Disconnect account duq@example.com from Gmail" {
			t.Fatalf("removeCard(account) = (%q, refused=%q)", rmCard, rmRefused)
		}
		rmRes, err := p.Call(t.Context(), "connectors_remove", rmFrozen)
		if err != nil || rmRes.Content != "Account duq@example.com is disconnected from Gmail." {
			t.Fatalf("Call(connectors_remove, account) = %+v, %v", rmRes, err)
		}

		// duq@example.com's cached session was closed immediately, leaving owner@example.com alone.
		if got := srv.Sessions(gmailURL); got != 1 {
			t.Errorf("open sessions after RemoveAccount = %d; want 1", got)
		}
		afterTools, err := p.List(t.Context())
		if err != nil {
			t.Fatalf("provider.List() after RemoveAccount = %v", err)
		}
		for _, tl := range afterTools {
			if !strings.HasPrefix(tl.Name, "gmail_") {
				continue
			}
			_, _, enum, def := inspectAccountSchema(t, tl.InputSchema)
			if !slices.Equal(enum, []string{"owner@example.com"}) || def != "owner@example.com" {
				t.Errorf("after RemoveAccount tool %s enum=%v default=%q", tl.Name, enum, def)
			}
		}
	})
}

func TestOAuthProviderAccountRefusalsNativeAccountLifecyclesAndConcurrentRenewals(t *testing.T) {
	t.Parallel()
	t.Run("unknown_account_refusals_and_native_account_passthrough", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			const (
				gmailURL = "https://gmailmcp.googleapis.com/mcp"
				plainURL = "https://plain.test/mcp"
			)
			srv := newOAuthServers(map[string]oauthTestGrant{
				"code-owner": {
					Account: "owner@example.com",
					Scopes:  []string{"https://www.googleapis.com/auth/gmail.modify"},
					Token:   "tok-owner",
				},
			})
			nativeSchema := json.RawMessage(`{"type":"object","properties":{"account":{"type":"string","description":"Ledger code"}},"required":["account"]}`)
			srv.Serve(gmailURL, connectorstest.Server{
				Tools: []connectors.Definition{
					{Name: "search_threads", Description: "Search", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true},
					{Name: "send_message", Description: "Send", InputSchema: json.RawMessage(`{"type":"object"}`)},
					{Name: "ledger_lookup", Description: "Lookup ledger", InputSchema: nativeSchema},
				},
			})
			srv.Serve(plainURL, connectorstest.Server{Tools: definitions("ping")})

			oauthMeta := &connectors.OAuthProvider{
				Issuer:   "https://accounts.google.com",
				ClientID: "google-cid",
				Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify"},
			}
			store := connectorstest.New()
			keys := store.Secrets()
			ret := connectorstest.NewReturn()
			notices := make(chan string, 4)
			run, stop := context.WithCancel(t.Context())
			defer stop()
			signIns := manager.NewSignIns(run)
			defer signIns.Close()

			m := manager.New(manager.Dependencies{
				Store: store, Decisions: store, Servers: srv, Registry: &connectorstest.Registry{},
				Catalog: func(context.Context) ([]connectors.Connector, error) {
					return []connectors.Connector{
						{Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: oauthMeta.Clone()},
					}, nil
				},
				Keys: keys, SignIns: signIns, Return: ret,
				Notify: func(_ context.Context, text string) { notices <- text },
			}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
			defer m.Close()

			if _, err := m.Connect(t.Context(), "gmail"); err != nil {
				t.Fatalf("Connect(gmail) = %v", err)
			}
			ret.Authorize("1", connectors.Authorization{Code: "code-owner", State: "1"})
			<-notices
			if _, err := m.Connect(t.Context(), plainURL); err != nil {
				t.Fatalf("Connect(plain) = %v", err)
			}

			p := provider(t, m)

			// 1. Unknown account on Free Call returns IsError refusal without reaching server.
			badCall, err := p.Call(t.Context(), "gmail_search_threads", json.RawMessage(`{"account":"ghost@example.com"}`))
			wantRefusal := `Gmail has no connected account "ghost@example.com" (connected: owner@example.com).`
			if err != nil || !badCall.IsError || badCall.Content != wantRefusal {
				t.Errorf("Call(unknown account) = %+v, %v; want error %q", badCall, err, wantRefusal)
			}

			// 2. Unknown account on Asks Card refuses immediately.
			cText, cFrozen, cRefused := card(t, p, "gmail_send_message", `{"account":"ghost@example.com"}`)
			if cText != "" || cFrozen != nil || cRefused != wantRefusal {
				t.Errorf("Card(unknown account) = (%q, %s, %q); want refusal %q", cText, cFrozen, cRefused, wantRefusal)
			}

			// 3. AddAccount & RemoveAccount refusals on missing/non-OAuth/unknown account.
			var ref connectors.ActionRefusalError
			if _, err := m.AddAccount(t.Context(), "missing"); !errors.As(err, &ref) || ref.Text != "No MCP server is connected as missing." {
				t.Errorf("AddAccount(missing) = %v", err)
			}
			if _, err := m.AddAccount(t.Context(), "plain-test"); !errors.As(err, &ref) || ref.Text != "plain.test does not use a multi-account OAuth provider." {
				t.Errorf("AddAccount(plain-test) = %v", err)
			}
			if _, err := m.RemoveAccount(t.Context(), "plain-test", "a@b.c"); !errors.As(err, &ref) || ref.Text != "plain.test does not use a multi-account OAuth provider." {
				t.Errorf("RemoveAccount(plain-test) = %v", err)
			}
			if _, err := m.RemoveAccount(t.Context(), "gmail", "ghost@example.com"); !errors.As(err, &ref) || ref.Text != wantRefusal {
				t.Errorf("RemoveAccount(ghost) = %v", err)
			}
			if _, _, refused := card(t, p, "connectors_connect", `{"server":"plain-test","add_account":true}`); refused != "plain.test does not use a multi-account OAuth provider." {
				t.Errorf("connectCard(plain, add_account) refused = %q", refused)
			}
			if _, _, refused := card(t, p, "connectors_remove", `{"connector":"gmail","account":"ghost@example.com"}`); refused != wantRefusal {
				t.Errorf("removeCard(ghost) refused = %q", refused)
			}

			// 4. Native account tool preserves its own schema, card args, and wire arguments!
			allTools, err := p.List(t.Context())
			if err != nil {
				t.Fatalf("provider.List() = %v", err)
			}
			for _, tl := range allTools {
				if tl.Name == "gmail_ledger_lookup" {
					var gotSchema, wantSchema any
					if json.Unmarshal(tl.InputSchema, &gotSchema) != nil || json.Unmarshal(nativeSchema, &wantSchema) != nil || !reflect.DeepEqual(gotSchema, wantSchema) {
						t.Errorf("native account schema = %s; want unchanged %s", tl.InputSchema, nativeSchema)
					}
				}
			}
			lCard, lFrozen, lRefused := card(t, p, "gmail_ledger_lookup", `{"account":"4000-REV"}`)
			if lRefused != "" || string(lFrozen) != `{"account":"4000-REV"}` || !strings.Contains(lCard, "Gmail [owner@example.com] (gmailmcp.googleapis.com): ledger_lookup") {
				t.Errorf("native account card = (%q, %s, %q)", lCard, lFrozen, lRefused)
			}
			lRes, err := p.Call(t.Context(), "gmail_ledger_lookup", lFrozen)
			if err != nil || lRes.IsError || lRes.Content != `tok-owner:ledger_lookup:{"account":"4000-REV"}` {
				t.Errorf("native account Call = %+v, %v; want wire account preserved", lRes, err)
			}
		})
	})

	t.Run("shared_provider_secret_lifecycle_legacy_fallback_and_concurrent_renewals", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, func(t *testing.T) {
			const (
				gmailURL = "https://gmailmcp.googleapis.com/mcp"
				calURL   = "https://calendarmcp.googleapis.com/mcp"
				adminURL = "https://adminmcp.googleapis.com/mcp"
			)
			srv := newOAuthServers(map[string]oauthTestGrant{
				"code-owner": {
					Account: "owner@example.com",
					Scopes:  []string{"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/calendar"},
					Token:   "tok-owner",
				},
				"code-duq": {
					Account: "duq@example.com",
					Scopes:  []string{"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/calendar"},
					Token:   "tok-duq",
				},
			})
			srv.Serve(gmailURL, connectorstest.Server{
				Tools: []connectors.Definition{{Name: "ping", Description: "Ping", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true}},
			})
			srv.Serve(calURL, connectorstest.Server{
				Tools: []connectors.Definition{{Name: "events", Description: "Events", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true}},
			})
			srv.Serve(adminURL, connectorstest.Server{
				Tools: []connectors.Definition{{Name: "users", Description: "Users", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true}},
			})

			sharedOAuth := &connectors.OAuthProvider{
				Issuer:   "https://accounts.google.com",
				ClientID: "google-shared-cid",
				Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/calendar"},
			}
			adminOAuth := &connectors.OAuthProvider{
				Issuer:   "https://accounts.google.com",
				ClientID: "google-shared-cid",
				Scopes:   []string{"https://www.googleapis.com/auth/admin.directory.user"},
			}
			provSecret := secrets.OAuthProvider(testProviderKey(sharedOAuth.Issuer, sharedOAuth.ClientID))

			store := connectorstest.New()
			keys := store.Secrets()
			ret := connectorstest.NewReturn()
			notices := make(chan string, 4)
			run, stop := context.WithCancel(t.Context())
			defer stop()
			signIns := manager.NewSignIns(run)
			defer signIns.Close()

			m := manager.New(manager.Dependencies{
				Store: store, Decisions: store, Servers: srv, Registry: &connectorstest.Registry{},
				Catalog: func(context.Context) ([]connectors.Connector, error) {
					return []connectors.Connector{
						{Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: sharedOAuth.Clone()},
						{Name: "google-calendar", Title: "Google Calendar", URL: calURL, Transport: connectors.StreamableHTTP, OAuth: sharedOAuth.Clone()},
						{Name: "google-admin", Title: "Google Admin", URL: adminURL, Transport: connectors.StreamableHTTP, OAuth: adminOAuth.Clone()},
					}, nil
				},
				Keys: keys, SignIns: signIns, Return: ret,
				Notify: func(_ context.Context, text string) { notices <- text },
			}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
			defer m.Close()

			// Legacy fallback check: pre-populate legacy oauth/<id> row with no oauth-provider/<key> row.
			legacyConn, err := store.Add(t.Context(), connectors.Connector{
				Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: sharedOAuth.Clone(),
			})
			if err != nil {
				t.Fatalf("Add(legacy gmail) = %v", err)
			}
			if err := store.SetConnected(t.Context(), legacyConn); err != nil {
				t.Fatalf("SetConnected(legacy gmail) = %v", err)
			}
			if err := keys.Put(t.Context(), secrets.OAuth(legacyConn.ID), `{"token":"tok-legacy"}`); err != nil {
				t.Fatalf("Put(legacy oauth) = %v", err)
			}
			p := provider(t, m)
			legRes, err := p.Call(t.Context(), "gmail_ping", json.RawMessage(`{}`))
			if err != nil || legRes.Content != "tok-legacy:ping:{}" {
				t.Fatalf("legacy fallback Call = %+v, %v", legRes, err)
			}
			// Simulate 401 re-sign-in on legacy connector: owner@example.com MUST replace dead legacy "default" and delete oauth/<id>.
			srv.RejectToken("tok-legacy")
			reSignRes, err := p.Call(t.Context(), "gmail_ping", json.RawMessage(`{}`))
			if err != nil || !reSignRes.IsError || !strings.Contains(reSignRes.Content, "Gmail asks for a sign-in again.") {
				t.Fatalf("expired legacy Call = %+v, %v; want sign-in prompt", reSignRes, err)
			}
			ret.Authorize("1", connectors.Authorization{Code: "code-owner", State: "1"})
			<-notices
			if _, err := keys.Get(t.Context(), secrets.OAuth(legacyConn.ID)); !errors.Is(err, secrets.ErrNotFound) {
				t.Fatalf("after legacy migration Get(oauth/%s) = %v; want ErrNotFound", legacyConn.ID, err)
			}
			migStatuses, err := m.List(t.Context())
			if err != nil || len(migStatuses) != 1 || migStatuses[0].DefaultAccount != "owner@example.com" || !slices.Equal(migStatuses[0].Accounts, []string{"owner@example.com"}) {
				t.Fatalf("after legacy migration List() = %+v, %v; want [owner@example.com] default=owner@example.com", migStatuses, err)
			}
			if _, err := m.Remove(t.Context(), "gmail"); err != nil {
				t.Fatalf("Remove(legacy gmail) = %v", err)
			}

			// Connect gmail (owner@example.com), add duq@example.com, and connect google-calendar.
			if _, err := m.Connect(t.Context(), "gmail"); err != nil {
				t.Fatalf("Connect(gmail) = %v", err)
			}
			ret.Authorize("2", connectors.Authorization{Code: "code-owner", State: "2"})
			<-notices

			if _, err := m.AddAccount(t.Context(), "gmail"); err != nil {
				t.Fatalf("AddAccount(gmail) = %v", err)
			}
			ret.Authorize("3", connectors.Authorization{Code: "code-duq", State: "3"})
			<-notices

			if out, err := m.Connect(t.Context(), "google-calendar"); err != nil || out.State != "connected" {
				t.Fatalf("Connect(google-calendar) = %+v, %v", out, err)
			}

			// Sibling connector with uncovered admin scope MUST still begin a sign-in!
			adminOut, err := m.Connect(t.Context(), "google-admin")
			if err != nil || adminOut.State != "waits for a sign-in" {
				t.Fatalf("Connect(google-admin) = %+v, %v; want sign-in for uncovered scope", adminOut, err)
			}
			if _, err := m.Remove(t.Context(), "google-admin"); err != nil {
				t.Fatalf("Remove(google-admin) = %v", err)
			}

			// Concurrent renewals of owner@example.com and duq@example.com must not clobber each other!
			if _, err := p.Call(t.Context(), "gmail_ping", json.RawMessage(`{"account":"owner@example.com"}`)); err != nil {
				t.Fatalf("open owner session: %v", err)
			}
			if _, err := p.Call(t.Context(), "gmail_ping", json.RawMessage(`{"account":"duq@example.com"}`)); err != nil {
				t.Fatalf("open duq session: %v", err)
			}
			reqs := srv.Requests(gmailURL)
			var ownerGrants, duqGrants connectors.Grants
			for _, r := range reqs {
				if r.Server.OAuth == nil || len(r.Server.OAuth.Grant) == 0 {
					continue
				}
				var g oauthTestGrant
				if json.Unmarshal(r.Server.OAuth.Grant, &g) == nil {
					switch g.Account {
					case "owner@example.com":
						ownerGrants = r.Server.OAuth.Grants
					case "duq@example.com":
						duqGrants = r.Server.OAuth.Grants
					}
				}
			}
			if ownerGrants == nil || duqGrants == nil {
				t.Fatalf("failed to capture account Grants instances: owner=%v duq=%v", ownerGrants, duqGrants)
			}

			var wg sync.WaitGroup
			wg.Add(2)
			var errOwner, errDuq error
			go func() {
				defer wg.Done()
				errOwner = ownerGrants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
					var g oauthTestGrant
					if err := json.Unmarshal(kept, &g); err != nil {
						return nil, err
					}
					g.Token = "tok-owner-renewed"
					return json.Marshal(g)
				})
			}()
			go func() {
				defer wg.Done()
				errDuq = duqGrants.Renew(t.Context(), func(kept json.RawMessage) (json.RawMessage, error) {
					var g oauthTestGrant
					if err := json.Unmarshal(kept, &g); err != nil {
						return nil, err
					}
					g.Token = "tok-duq-renewed"
					return json.Marshal(g)
				})
			}()
			wg.Wait()
			if err := errors.Join(errOwner, errDuq); err != nil {
				t.Fatalf("concurrent Renew errors: %v", err)
			}

			// Drop cached sessions via Refresh and verify both renewed tokens survived without clobbering!
			if _, err := m.Refresh(t.Context(), "google-calendar"); err != nil {
				t.Fatalf("Refresh(google-calendar) = %v", err)
			}
			r1, err := p.Call(t.Context(), "google-calendar_events", json.RawMessage(`{"account":"owner@example.com"}`))
			if err != nil || r1.Content != "tok-owner-renewed:events:{}" {
				t.Errorf("after concurrent renew owner call = %+v, %v", r1, err)
			}
			r2, err := p.Call(t.Context(), "google-calendar_events", json.RawMessage(`{"account":"duq@example.com"}`))
			if err != nil || r2.Content != "tok-duq-renewed:events:{}" {
				t.Errorf("after concurrent renew duq call = %+v, %v", r2, err)
			}

			// Removing primary default account promotes duq@example.com to Default!
			if _, err := m.RemoveAccount(t.Context(), "gmail", "owner@example.com"); err != nil {
				t.Fatalf("RemoveAccount(owner) = %v", err)
			}
			statuses, err := m.List(t.Context())
			if err != nil {
				t.Fatalf("List() = %v", err)
			}
			for _, st := range statuses {
				if st.DefaultAccount != "duq@example.com" || !slices.Equal(st.Accounts, []string{"duq@example.com"}) {
					t.Errorf("after removing primary account status(%s) = (%v, default=%q)", st.Connector.Name, st.Accounts, st.DefaultAccount)
				}
			}

			// Removing first connector (gmail) MUST preserve oauth-provider/<key> for sibling google-calendar!
			if _, err := m.Remove(t.Context(), "gmail"); err != nil {
				t.Fatalf("Remove(gmail) = %v", err)
			}
			if _, err := keys.Get(t.Context(), provSecret); err != nil {
				t.Fatalf("after Remove(gmail), provider secret = %v; want preserved for google-calendar", err)
			}
			rCal, err := p.Call(t.Context(), "google-calendar_events", json.RawMessage(`{}`))
			if err != nil || rCal.Content != "tok-duq-renewed:events:{}" {
				t.Errorf("google-calendar call after Remove(gmail) = %+v, %v", rCal, err)
			}

			// Removing last connector (google-calendar) MUST delete oauth-provider/<key>!
			if _, err := m.Remove(t.Context(), "google-calendar"); err != nil {
				t.Fatalf("Remove(google-calendar) = %v", err)
			}
			if _, err := keys.Get(t.Context(), provSecret); !errors.Is(err, secrets.ErrNotFound) {
				t.Errorf("after removing last connector, Get(%s) = %v; want ErrNotFound", provSecret, err)
			}
		})
	})
}

func TestOAuthAccountGroupNoteInstructionsAndManagingToolDescriptions(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const (
			gmailURL = "https://gmailmcp.googleapis.com/mcp"
			calURL   = "https://calendarmcp.googleapis.com/mcp"
		)
		srv := newOAuthServers(map[string]oauthTestGrant{
			"code-owner": {
				Account: "owner@example.com",
				Scopes:  []string{"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/calendar"},
				Token:   "tok-owner",
			},
			"code-duq": {
				Account: "duq@example.com",
				Scopes:  []string{"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/calendar"},
				Token:   "tok-duq",
			},
		})
		srv.Serve(gmailURL, connectorstest.Server{
			Tools: []connectors.Definition{
				{Name: "list_labels", Description: "List labels", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true},
			},
		})
		srv.Serve(calURL, connectorstest.Server{
			Instructions: "Calendar upstream instructions.",
			Tools: []connectors.Definition{
				{Name: "list_events", Description: "List events", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true},
			},
		})
		sharedOAuth := &connectors.OAuthProvider{
			Issuer:   "https://accounts.google.com",
			ClientID: "google-workspace-cid",
			Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify", "https://www.googleapis.com/auth/calendar"},
		}
		store := connectorstest.New()
		keys := store.Secrets()
		ret := connectorstest.NewReturn()
		notices := make(chan string, 4)
		run, stop := context.WithCancel(t.Context())
		defer stop()
		signIns := manager.NewSignIns(run)
		defer signIns.Close()

		newMgr := func() *manager.Manager {
			return manager.New(manager.Dependencies{
				Store: store, Decisions: store, Servers: srv, Registry: &connectorstest.Registry{},
				Catalog: func(context.Context) ([]connectors.Connector, error) {
					return []connectors.Connector{
						{Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: sharedOAuth.Clone()},
						{Name: "google-calendar", Title: "Google Calendar", URL: calURL, Transport: connectors.StreamableHTTP, OAuth: sharedOAuth.Clone()},
					}, nil
				},
				Keys: keys, SignIns: signIns, Return: ret,
				Notify: func(_ context.Context, text string) { notices <- text },
			}, manager.Config{HubURL: hubURL, SignInStart: timeout, SignInTimeout: signInTimeout, Text: 16384})
		}

		m := newMgr()
		defer m.Close()

		// Check managing tool descriptions clearly state multi-account capabilities.
		src := source(t, m)
		managing, err := src.List(t.Context())
		if err != nil {
			t.Fatalf("src.List() = %v", err)
		}
		descByName := map[string]string{}
		for _, tl := range managing {
			descByName[tl.Name] = tl.Description
		}
		if !strings.Contains(descByName["connectors_list"], "OAuth accounts") {
			t.Errorf("connectors_list description = %q; want mention of OAuth accounts", descByName["connectors_list"])
		}
		if !strings.Contains(descByName["connectors_connect"], "add_account") {
			t.Errorf("connectors_connect description = %q; want mention of add_account", descByName["connectors_connect"])
		}
		if !strings.Contains(descByName["connectors_remove"], "account") {
			t.Errorf("connectors_remove description = %q; want mention of per-account disconnect", descByName["connectors_remove"])
		}

		// Connect gmail (owner@example.com), add duq@example.com, and connect google-calendar.
		if _, err := m.Connect(t.Context(), "gmail"); err != nil {
			t.Fatalf("Connect(gmail) = %v", err)
		}
		ret.Authorize("1", connectors.Authorization{Code: "code-owner", State: "1"})
		<-notices
		if _, err := m.AddAccount(t.Context(), "gmail"); err != nil {
			t.Fatalf("AddAccount(gmail) = %v", err)
		}
		ret.Authorize("2", connectors.Authorization{Code: "code-duq", State: "2"})
		<-notices
		if _, err := m.Connect(t.Context(), "google-calendar"); err != nil {
			t.Fatalf("Connect(google-calendar) = %v", err)
		}

		// Cold manager simulating a fresh restart with unread tool lists:
		cold := newMgr()
		defer cold.Close()
		coldSrc := source(t, cold)
		groups, err := coldSrc.Groups(t.Context())
		if err != nil || len(groups) != 2 {
			t.Fatalf("cold Groups() = %+v, %v; want 2 groups", groups, err)
		}
		wantNote := "accounts: owner@example.com (default), duq@example.com"
		wantAcctInst := `Connected accounts: owner@example.com (default), duq@example.com. Pass optional "account" in tool arguments to choose which account a tool runs as.`
		for _, g := range groups {
			if g.Held != nil {
				t.Errorf("cold group %s Held = %+v; want nil before Read", g.Name, g.Held)
			}
			if g.Note != wantNote {
				t.Errorf("cold group %s Note = %q; want %q", g.Name, g.Note, wantNote)
			}
			if g.Instructions == nil || g.Instructions() != wantAcctInst {
				var got string
				if g.Instructions != nil {
					got = g.Instructions()
				}
				t.Errorf("cold group %s Instructions() before Read = %q; want %q", g.Name, got, wantAcctInst)
			}
		}

		// Reading google-calendar combines upstream MCP instructions with connected account instructions!
		for _, g := range groups {
			if _, refused, err := g.Read(t.Context()); err != nil || refused != "" {
				t.Fatalf("Read(%s) = %q, %v", g.Name, refused, err)
			}
			gotInst := g.Instructions()
			switch g.Name {
			case "gmail":
				if gotInst != wantAcctInst {
					t.Errorf("gmail Instructions() after Read = %q; want %q", gotInst, wantAcctInst)
				}
			case "google-calendar":
				wantCalInst := "Calendar upstream instructions.\n" + wantAcctInst
				if gotInst != wantCalInst {
					t.Errorf("google-calendar Instructions() after Read = %q; want %q", gotInst, wantCalInst)
				}
			}
		}
	})
}

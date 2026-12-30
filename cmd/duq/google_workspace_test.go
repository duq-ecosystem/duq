package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/connectors/connectorstest"
	"github.com/duq-ecosystem/duq/internal/connectors/hub"
	"github.com/duq-ecosystem/duq/internal/connectors/manager"
	"github.com/duq-ecosystem/duq/internal/connectors/mcp"
	"github.com/duq-ecosystem/duq/internal/discovery"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/telemetry"
	"github.com/duq-ecosystem/duq/internal/tools"
)

// Pipeline: A pre-registered OAuth connector whose server lists tools without a token still signs in first
func TestPipelineAPreregisteredOAuthConnectorWhoseServerListsToolsWithoutATokenStillSignsInFirst(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		activeToken := "tok-initial"
		var relayCalls []string

		transport := newGoogleWorkspaceRoundTripper(t, &mu, &activeToken, &relayCalls)
		hubClient := hub.NewClient(transport, "https://duq.example", 1<<20)
		mcpClient, err := mcp.New(transport, nil, mcp.Limits{
			Start:   5 * time.Second,
			Timeout: 5 * time.Second,
			Result:  100000,
			Body:    1 << 20,
		}, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatalf("mcp.New: %v", err)
		}

		store := connectorstest.New()
		keys := store.Secrets()
		ret := connectorstest.NewReturn()
		signIns := manager.NewSignIns(t.Context())
		defer signIns.Close()
		notices := make(chan string, 2)

		mgr := manager.New(manager.Dependencies{
			Store:     store,
			Decisions: store,
			Servers:   mcpClient,
			Registry:  &connectorstest.Registry{},
			Catalog:   hubClient.Catalog,
			Keys:      keys,
			SignIns:   signIns,
			Return:    ret,
			Notify:    func(_ context.Context, text string) { notices <- text },
		}, manager.Config{
			HubURL:        "https://duq.example",
			SignInStart:   time.Minute,
			SignInTimeout: 10 * time.Minute,
			Text:          16384,
		})
		defer mgr.Close()

		out, err := mgr.Connect(t.Context(), "gmail")
		if err != nil {
			t.Fatalf("Connect(gmail): %v", err)
		}
		const prefix = "Gmail asks for a sign-in. The owner opens: "
		if out.State != "waits for a sign-in" || !strings.HasPrefix(out.Text, prefix) {
			t.Fatalf("Connect(gmail) = %+v; want waits for a sign-in with prefix %q", out, prefix)
		}

		authURL, err := url.Parse(strings.TrimPrefix(out.Text, prefix))
		if err != nil {
			t.Fatalf("url.Parse(signInLink): %v", err)
		}
		q := authURL.Query()
		if authURL.Host != "accounts.google.com" ||
			q.Get("client_id") != "google-cid" ||
			q.Get("scope") != "https://www.googleapis.com/auth/gmail.modify" ||
			q.Get("access_type") != "offline" ||
			q.Get("prompt") != "consent" {
			t.Fatalf("sign-in URL = %q; want accounts.google.com with client_id=google-cid, filtered gmail.modify scope, access_type=offline, prompt=consent", authURL)
		}
		state := q.Get("state")
		if !ret.Authorize(state, connectors.Authorization{Code: "google-code", State: state, Iss: "https://accounts.google.com"}) {
			t.Fatalf("Authorize(%q) = false; want wait held", state)
		}

		if notice := <-notices; !strings.Contains(notice, `"Gmail" is connected as "gmail"`) {
			t.Fatalf("notice = %q; want Gmail connected", notice)
		}

		keptGmail, err := store.Get(t.Context(), "gmail")
		if err != nil || !keptGmail.Connected {
			t.Fatalf("Get(gmail) = %+v, %v; want connected", keptGmail, err)
		}
		sum := sha256.Sum256([]byte("https://accounts.google.com\ngoogle-cid"))
		providerSecret := secrets.OAuthProvider(hex.EncodeToString(sum[:]))
		initialGrant, err := keys.Get(t.Context(), providerSecret)
		if err != nil || !strings.Contains(initialGrant, "tok-initial") {
			t.Fatalf("initial oauth grant = %q, %v; want sealed initial token", initialGrant, err)
		}

		src, err := manager.NewProvider(mgr)
		if err != nil {
			t.Fatalf("NewProvider: %v", err)
		}
		groups, err := src.Groups(t.Context())
		if err != nil || len(groups) != 1 || groups[0].Name != "gmail" {
			t.Fatalf("Groups() = %+v, %v; want [gmail]", groups, err)
		}
		gmailTools, refused, err := groups[0].Read(t.Context())
		if err != nil || refused != "" {
			t.Fatalf("gmail Read() = %q, %v; want tools", refused, err)
		}
		consequences := map[string]bool{}
		var searchTool tools.Tool
		for _, tool := range gmailTools {
			consequences[tool.Name] = tool.Consequences
			if tool.Name == "gmail_search_threads" {
				searchTool = tool
			}
		}
		if want := map[string]bool{"gmail_search_threads": false, "gmail_send_message": true}; !reflect.DeepEqual(consequences, want) {
			t.Fatalf("tool consequences = %v; want %v", consequences, want)
		}

		// Expire the initial token and call gmail_search_threads to verify renewal through duq.example/oauth/token/google.
		wait, cancel := context.WithTimeout(t.Context(), 2*time.Hour)
		<-wait.Done()
		cancel()

		res, err := searchTool.Call(t.Context(), json.RawMessage(`{}`))
		if err != nil || res.IsError || res.Content != "inbox via tok-renewed" {
			t.Fatalf("Call(gmail_search_threads) = %+v, %v; want inbox via tok-renewed", res, err)
		}

		renewedGrant, err := keys.Get(t.Context(), providerSecret)
		if err != nil || renewedGrant == initialGrant || !strings.Contains(renewedGrant, "tok-renewed") {
			t.Fatalf("renewed oauth grant = %q, %v; want updated grant with tok-renewed", renewedGrant, err)
		}
		mu.Lock()
		gotCalls := append([]string(nil), relayCalls...)
		mu.Unlock()
		if want := []string{"authorization_code", "refresh_token"}; !reflect.DeepEqual(gotCalls, want) {
			t.Fatalf("token relay calls = %v; want %v", gotCalls, want)
		}
	})
}

func newGoogleWorkspaceRoundTripper(t *testing.T, mu *sync.Mutex, activeToken *string, relayCalls *[]string) http.RoundTripper {
	t.Helper()
	return hubRoundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host + r.URL.Path {
		case "duq.example/catalog/connectors":
			return jsonOKResp(r, `{"connectors":[{
				"name":"gmail",
				"title":"Gmail",
				"description":"Read and send Gmail messages",
				"url":"https://gmailmcp.googleapis.com/mcp",
				"transport":"streamable-http",
				"oauth":{
					"issuer":"https://accounts.google.com",
					"client_id":"google-cid",
					"token_url":"https://duq.example/oauth/token/google",
					"scopes":["https://www.googleapis.com/auth/gmail.modify"],
					"params":{"access_type":"offline","prompt":"consent"}
				}
			}]}`), nil
		case "gmailmcp.googleapis.com/.well-known/oauth-protected-resource/mcp":
			return jsonOKResp(r, `{
				"resource":"https://gmailmcp.googleapis.com/mcp",
				"authorization_servers":["https://accounts.google.com"],
				"scopes_supported":[
					"https://mail.google.com/",
					"https://www.googleapis.com/auth/gmail.metadata",
					"https://www.googleapis.com/auth/gmail.modify"
				]
			}`), nil
		case "accounts.google.com/.well-known/oauth-authorization-server":
			return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Header: make(http.Header), Body: http.NoBody, Request: r}, nil
		case "accounts.google.com/.well-known/openid-configuration":
			return jsonOKResp(r, `{
				"issuer":"https://accounts.google.com",
				"authorization_endpoint":"https://accounts.google.com/o/oauth2/v2/auth",
				"token_endpoint":"https://oauth2.googleapis.com/token",
				"response_types_supported":["code"],
				"code_challenge_methods_supported":["S256"],
				"token_endpoint_auth_methods_supported":["client_secret_post","client_secret_basic"]
			}`), nil
		case "duq.example/oauth/token/google":
			return handleGoogleTokenRelay(t, r, mu, activeToken, relayCalls), nil
		case "gmailmcp.googleapis.com/mcp":
			return handleGmailMCP(t, r, mu, activeToken), nil
		default:
			t.Errorf("unexpected HTTP request: %s %s", r.Method, r.URL)
			return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found", Header: make(http.Header), Body: http.NoBody, Request: r}, nil
		}
	})
}

func handleGoogleTokenRelay(t *testing.T, r *http.Request, mu *sync.Mutex, activeToken *string, relayCalls *[]string) *http.Response {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read token body: %v", err)
	}
	vals, err := url.ParseQuery(string(raw))
	if err != nil {
		t.Errorf("parse token form: %v", err)
	}
	grantType := vals.Get("grant_type")
	mu.Lock()
	*relayCalls = append(*relayCalls, grantType)
	if grantType == "refresh_token" {
		*activeToken = "tok-renewed"
	}
	tok := *activeToken
	mu.Unlock()
	if grantType == "authorization_code" {
		return jsonOKResp(r, `{"access_token":"`+tok+`","token_type":"Bearer","refresh_token":"1//refresh","expires_in":3600}`)
	}
	return jsonOKResp(r, `{"access_token":"`+tok+`","token_type":"Bearer","expires_in":3600}`)
}

func handleGmailMCP(t *testing.T, r *http.Request, mu *sync.Mutex, activeToken *string) *http.Response {
	t.Helper()
	if r.Method != http.MethodPost {
		return &http.Response{StatusCode: http.StatusMethodNotAllowed, Status: "405 Method Not Allowed", Header: make(http.Header), Body: http.NoBody, Request: r}
	}
	var rpc struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
	}
	if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil {
		t.Errorf("decode MCP JSON-RPC: %v", err)
	}
	switch rpc.Method {
	case "initialize":
		return jsonOKResp(r, `{"jsonrpc":"2.0","id":`+string(rpc.ID)+`,"result":{"protocolVersion":"2025-03-26","capabilities":{"tools":{}},"serverInfo":{"name":"gmail","version":"1.0.0"}}}`)
	case "notifications/initialized":
		return &http.Response{StatusCode: http.StatusAccepted, Status: "202 Accepted", Header: make(http.Header), Body: http.NoBody, Request: r}
	case "tools/list":
		return jsonOKResp(r, `{"jsonrpc":"2.0","id":`+string(rpc.ID)+`,"result":{"tools":[`+
			`{"name":"search_threads","description":"Search threads","inputSchema":{"type":"object"},"annotations":{"readOnlyHint":true}},`+
			`{"name":"send_message","description":"Send message","inputSchema":{"type":"object"}}]}}`)
	case "tools/call":
		mu.Lock()
		want := "Bearer " + *activeToken
		gotTok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		mu.Unlock()
		if r.Header.Get("Authorization") != want {
			h := make(http.Header)
			h.Set("WWW-Authenticate", `Bearer resource_metadata="https://gmailmcp.googleapis.com/.well-known/oauth-protected-resource/mcp"`)
			return &http.Response{StatusCode: http.StatusUnauthorized, Status: "401 Unauthorized", Header: h, Body: http.NoBody, Request: r}
		}
		return jsonOKResp(r, `{"jsonrpc":"2.0","id":`+string(rpc.ID)+`,"result":{"content":[{"type":"text","text":"inbox via `+gotTok+`"}]}}`)
	default:
		return &http.Response{StatusCode: http.StatusBadRequest, Status: "400 Bad Request", Header: make(http.Header), Body: http.NoBody, Request: r}
	}
}

func jsonOKResp(r *http.Request, body string) *http.Response {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    r,
	}
}

// Pipeline: A fresh session discovers all connected OAuth accounts without conversation memory
func TestPipelineAFreshSessionDiscoversAllConnectedOAuthAccountsWithoutConversationMemory(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const gmailURL = "https://gmailmcp.googleapis.com/mcp"
		oauthMeta := &connectors.OAuthProvider{
			Issuer:   "https://accounts.google.com",
			ClientID: "google-workspace-cid",
			Scopes:   []string{"https://www.googleapis.com/auth/gmail.modify"},
		}
		store := connectorstest.New()
		keys := store.Secrets()
		conn, err := store.Add(t.Context(), connectors.Connector{
			Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: oauthMeta.Clone(),
		})
		if err != nil {
			t.Fatalf("store.Add(gmail): %v", err)
		}
		if err := store.SetConnected(t.Context(), conn); err != nil {
			t.Fatalf("store.SetConnected(gmail): %v", err)
		}
		sum := sha256.Sum256([]byte("https://accounts.google.com\ngoogle-workspace-cid"))
		provSecret := secrets.OAuthProvider(hex.EncodeToString(sum[:]))
		sealedAccounts := `{
			"default":"owner@example.com",
			"accounts":[
				{"account":"owner@example.com","scopes":["https://www.googleapis.com/auth/gmail.modify"],"grant":{"token":"tok-owner"}},
				{"account":"duq@example.com","scopes":["https://www.googleapis.com/auth/gmail.modify"],"grant":{"token":"tok-duq"}}
			]
		}`
		if err := keys.Put(t.Context(), provSecret, sealedAccounts); err != nil {
			t.Fatalf("keys.Put(provSecret): %v", err)
		}

		srv := connectorstest.NewServers()
		srv.Serve(gmailURL, connectorstest.Server{
			Tools: []connectors.Definition{
				{Name: "list_labels", Description: "List Gmail labels", InputSchema: json.RawMessage(`{"type":"object"}`), ReadOnly: true},
			},
		})
		signIns := manager.NewSignIns(t.Context())
		defer signIns.Close()

		// Cold Manager + Telemetry + Gate + Discovery (exact production composition chain, zero session memory!).
		mgr := manager.New(manager.Dependencies{
			Store: store, Decisions: store, Servers: srv, Registry: &connectorstest.Registry{},
			Catalog: func(context.Context) ([]connectors.Connector, error) {
				return []connectors.Connector{
					{Name: "gmail", Title: "Gmail", URL: gmailURL, Transport: connectors.StreamableHTTP, OAuth: oauthMeta.Clone()},
				}, nil
			},
			Keys: keys, SignIns: signIns, Return: connectorstest.NewReturn(),
		}, manager.Config{HubURL: "https://duq.example", SignInStart: time.Minute, SignInTimeout: 10 * time.Minute, Text: 16384})
		defer mgr.Close()

		src, err := manager.NewProvider(mgr)
		if err != nil {
			t.Fatalf("NewProvider: %v", err)
		}
		col, err := telemetry.New(telemetry.Config{})
		if err != nil {
			t.Fatalf("telemetry.New: %v", err)
		}
		traced := col.WrapSource(src)
		gated := approval.NewGate(traced).ForTurn(func(approval.Pending) {})
		disc, err := discovery.New(discovery.Limits{Search: 5, Listing: 4096})
		if err != nil {
			t.Fatalf("discovery.New: %v", err)
		}
		turnTools := disc.Of(gated)

		// Step 0: List() on a cold session contacts ZERO MCP servers and already exposes both accounts in tool_search!
		listed, err := turnTools.List(t.Context())
		if err != nil {
			t.Fatalf("turnTools.List: %v", err)
		}
		if gotReqs := len(srv.Requests(gmailURL)); gotReqs != 0 {
			t.Fatalf("server requests at cold List() = %d; want 0", gotReqs)
		}
		descByTool := map[string]string{}
		for _, tl := range listed {
			descByTool[tl.Name] = tl.Description
		}
		const wantServerLine = "gmail: not read yet, a search reads it [accounts: owner@example.com (default), duq@example.com]"
		if !strings.Contains(descByTool["tool_search"], wantServerLine) {
			t.Errorf("cold tool_search description = %q; want %q", descByTool["tool_search"], wantServerLine)
		}
		if !strings.Contains(descByTool["connectors_list"], "OAuth accounts") ||
			!strings.Contains(descByTool["connectors_connect"], "add_account") ||
			!strings.Contains(descByTool["connectors_remove"], "account") {
			t.Errorf("managing tool descriptions missing multi-account guidance: %+v", descByTool)
		}

		// Step 1: tool_search returns instructions naming both accounts even though upstream MCP server gave no instructions!
		searchRes, err := turnTools.Call(t.Context(), "tool_search", json.RawMessage(`{"query":"labels","server":"gmail"}`))
		if err != nil || searchRes.IsError {
			t.Fatalf("tool_search = %+v, %v", searchRes, err)
		}
		var searchPayload struct {
			Instructions map[string]string `json:"instructions"`
		}
		if err := json.Unmarshal([]byte(searchRes.Content), &searchPayload); err != nil {
			t.Fatalf("unmarshal tool_search: %v", err)
		}
		if !strings.Contains(searchPayload.Instructions["gmail"], "owner@example.com (default), duq@example.com") {
			t.Errorf("tool_search instructions[gmail] = %q; want both accounts", searchPayload.Instructions["gmail"])
		}

		// Step 2: tool_describe returns both instructions and account enum/default in input_schema.
		descRes, err := turnTools.Call(t.Context(), "tool_describe", json.RawMessage(`{"name":"gmail_list_labels"}`))
		if err != nil || descRes.IsError {
			t.Fatalf("tool_describe = %+v, %v", descRes, err)
		}
		var descPayload struct {
			Instructions string `json:"instructions"`
			InputSchema  struct {
				Properties map[string]struct {
					Enum    []string `json:"enum"`
					Default string   `json:"default"`
				} `json:"properties"`
			} `json:"input_schema"`
		}
		if err := json.Unmarshal([]byte(descRes.Content), &descPayload); err != nil {
			t.Fatalf("unmarshal tool_describe: %v", err)
		}
		if !strings.Contains(descPayload.Instructions, "owner@example.com (default), duq@example.com") {
			t.Errorf("tool_describe instructions = %q; want both accounts", descPayload.Instructions)
		}
		acctProp := descPayload.InputSchema.Properties["account"]
		if wantEnum := []string{"owner@example.com", "duq@example.com"}; !reflect.DeepEqual(acctProp.Enum, wantEnum) || acctProp.Default != "owner@example.com" {
			t.Errorf("tool_describe account schema = %+v; want enum=%v default=owner@example.com", acctProp, wantEnum)
		}

		// Also verify connectors_list lists both accounts.
		listRes, err := turnTools.Call(t.Context(), "connectors_list", json.RawMessage(`{}`))
		if err != nil || listRes.IsError || !strings.Contains(listRes.Content, "accounts: owner@example.com (default), duq@example.com") {
			t.Errorf("connectors_list = %+v, %v; want accounts line", listRes, err)
		}
	})
}

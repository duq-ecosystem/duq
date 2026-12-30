package manager

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

type providerAccounts struct {
	Default  string              `json:"default"`
	Accounts []providerAcctEntry `json:"accounts"`
	legacy   bool
}

type providerAcctEntry struct {
	Account string          `json:"account"`
	Scopes  []string        `json:"scopes,omitempty"`
	Grant   json.RawMessage `json:"grant"`
}

func providerKey(p *connectors.OAuthProvider) string {
	sum := sha256.Sum256([]byte(strings.TrimRight(p.Issuer, "/") + "\n" + p.ClientID))
	return hex.EncodeToString(sum[:])
}

func canonicalScope(s string) string {
	switch s {
	case "email", "https://www.googleapis.com/auth/userinfo.email":
		return "https://www.googleapis.com/auth/userinfo.email"
	case "profile", "https://www.googleapis.com/auth/userinfo.profile":
		return "https://www.googleapis.com/auth/userinfo.profile"
	default:
		return s
	}
}

func coversScopes(granted, required []string) bool {
	if len(required) == 0 {
		return true
	}
	for _, req := range required {
		want := canonicalScope(req)
		if !slices.ContainsFunc(granted, func(g string) bool { return canonicalScope(g) == want }) {
			return false
		}
	}
	return true
}

func unionScopes(a, b []string) []string {
	if len(a) == 0 && len(b) == 0 {
		return nil
	}
	out := make([]string, 0, len(a)+len(b))
	for _, s := range a {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, s := range b {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func unknownAccountText(title, account string, names []string) string {
	if len(names) == 0 {
		return fmt.Sprintf("%s has no connected account %q (not signed in).", title, account)
	}
	return fmt.Sprintf("%s has no connected account %q (connected: %s).", title, account, strings.Join(names, ", "))
}

func (v *vault) readProviderAccounts(ctx context.Context, c connectors.Connector) (providerAccounts, bool, error) {
	if c.OAuth == nil {
		return providerAccounts{}, false, nil
	}
	ps, err := readSecret[providerAccounts](ctx, v.secrets, secrets.OAuthProvider(providerKey(c.OAuth)))
	if err == nil {
		return ps, true, nil
	}
	if !errors.Is(err, secrets.ErrNotFound) {
		return providerAccounts{}, false, err
	}
	if c.ID == "" {
		return providerAccounts{}, false, nil
	}
	legacy, err := readSecret[json.RawMessage](ctx, v.secrets, secrets.OAuth(c.ID))
	if errors.Is(err, secrets.ErrNotFound) {
		return providerAccounts{}, false, nil
	}
	if err != nil {
		return providerAccounts{}, false, err
	}
	return providerAccounts{
		Default: "default",
		Accounts: []providerAcctEntry{{
			Account: "default",
			Scopes:  slices.Clone(c.OAuth.Scopes),
			Grant:   legacy,
		}},
		legacy: true,
	}, true, nil
}

func coveringEntries(ps providerAccounts, required []string) (covering []providerAcctEntry, names []string) {
	if len(ps.Accounts) == 0 {
		return nil, nil
	}
	covering = make([]providerAcctEntry, 0, len(ps.Accounts))
	names = make([]string, 0, len(ps.Accounts))
	for _, entry := range ps.Accounts {
		if coversScopes(entry.Scopes, required) {
			covering = append(covering, entry)
			names = append(names, entry.Account)
		}
	}
	return covering, names
}

func (v *vault) accounts(ctx context.Context, c connectors.Connector) ([]string, string, error) {
	if c.OAuth == nil {
		return nil, "", nil
	}
	ps, ok, err := v.readProviderAccounts(ctx, c)
	if err != nil || !ok {
		return nil, "", err
	}
	_, names := coveringEntries(ps, c.OAuth.Scopes)
	if len(names) == 0 {
		return nil, "", nil
	}
	def := names[0]
	if slices.Contains(names, ps.Default) {
		def = ps.Default
	}
	return names, def, nil
}

func (v *vault) serverForAccount(ctx context.Context, c connectors.Connector, account string) (connectors.Server, string, error) {
	if c.OAuth == nil {
		s, err := v.server(ctx, c)
		return s, "", err
	}
	s, err := v.baseServer(ctx, c)
	if err != nil {
		return connectors.Server{}, "", err
	}
	ps, ok, err := v.readProviderAccounts(ctx, c)
	if err != nil {
		return connectors.Server{}, "", err
	}
	var covering []providerAcctEntry
	var names []string
	if ok {
		covering, names = coveringEntries(ps, c.OAuth.Scopes)
	}
	entry, found, err := selectAccountEntry(c.Title, account, ps.Default, covering, names)
	if err != nil || !found {
		return s, "", err
	}
	cc := c
	s.OAuth = &connectors.OAuth{
		Client:   v.client,
		Provider: c.OAuth.Clone(),
		Grant:    entry.Grant,
		Grants: &providerGrants{
			vault:   v,
			of:      &cc,
			key:     providerKey(c.OAuth),
			account: entry.Account,
		},
	}
	return s, entry.Account, nil
}

func selectAccountEntry(title, account, def string, covering []providerAcctEntry, names []string) (providerAcctEntry, bool, error) {
	if account != "" {
		idx := slices.IndexFunc(covering, func(e providerAcctEntry) bool { return e.Account == account })
		if idx < 0 {
			return providerAcctEntry{}, false, connectors.ActionRefusalError{Text: unknownAccountText(title, account, names)}
		}
		return covering[idx], true, nil
	}
	if len(covering) == 0 {
		return providerAcctEntry{}, false, nil
	}
	idx := slices.IndexFunc(covering, func(e providerAcctEntry) bool { return e.Account == def })
	if idx < 0 {
		idx = 0
	}
	return covering[idx], true, nil
}

func (v *vault) oauthForSignIn(of *connectors.Connector, addAccount bool) (*connectors.OAuth, *string) {
	var signed string
	if of == nil || of.OAuth == nil {
		return v.oauth(of, nil), &signed
	}
	p := of.OAuth.Clone()
	if addAccount {
		if p.Params == nil {
			p.Params = map[string]string{}
		}
		p.Params["prompt"] = "select_account consent"
		delete(p.Params, "login_hint")
	}
	return &connectors.OAuth{
		Client:   v.client,
		Provider: p,
		Grants: &providerGrants{
			vault:      v,
			of:         of,
			key:        providerKey(p),
			signed:     &signed,
			addAccount: addAccount,
		},
	}, &signed
}

func (v *vault) removeAccount(ctx context.Context, c connectors.Connector, account string) error {
	if err := v.renewing(ctx); err != nil {
		return err
	}
	defer func() { <-v.renewal }()
	ps, ok, err := v.readProviderAccounts(ctx, c)
	if err != nil {
		return err
	}
	var names []string
	if ok {
		_, names = coveringEntries(ps, c.OAuth.Scopes)
	}
	if account == "" || !slices.Contains(names, account) {
		return connectors.ActionRefusalError{Text: unknownAccountText(c.Title, account, names)}
	}
	ps.Accounts = slices.DeleteFunc(ps.Accounts, func(e providerAcctEntry) bool { return e.Account == account })
	if c.ID != "" {
		_ = v.secrets.Delete(ctx, secrets.OAuth(c.ID)) //nolint:errcheck // best-effort cleanup of legacy fallback secret
	}
	name := secrets.OAuthProvider(providerKey(c.OAuth))
	if len(ps.Accounts) == 0 {
		return v.secrets.Delete(ctx, name)
	}
	if !slices.ContainsFunc(ps.Accounts, func(e providerAcctEntry) bool { return e.Account == ps.Default }) {
		ps.Default = ps.Accounts[0].Account
	}
	return writeSecret(ctx, v.secrets, name, ps)
}

func (v *vault) deleteProvider(ctx context.Context, key string) error {
	if err := v.renewing(ctx); err != nil {
		return err
	}
	defer func() { <-v.renewal }()
	return v.secrets.Delete(ctx, secrets.OAuthProvider(key))
}

type providerGrants struct {
	vault      *vault
	of         *connectors.Connector
	key        string
	mu         sync.Mutex
	account    string
	signed     *string
	addAccount bool
}

func (g *providerGrants) Keep(ctx context.Context, raw json.RawMessage) error {
	if err := g.vault.renewing(ctx); err != nil {
		return err
	}
	defer func() { <-g.vault.renewal }()
	var meta struct {
		Account string   `json:"account"`
		Scopes  []string `json:"scopes"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return err
	}
	acct := strings.TrimSpace(meta.Account)
	if acct == "" {
		acct = "default"
	}
	var connector connectors.Connector
	var reqScopes []string
	if g.of != nil {
		connector = *g.of
		if connector.OAuth != nil {
			reqScopes = connector.OAuth.Scopes
		}
	}
	scopes := unionScopes(meta.Scopes, reqScopes)
	ps, _, err := g.vault.readProviderAccounts(ctx, connector)
	if err != nil {
		return err
	}
	if ps.legacy && !g.addAccount {
		ps = providerAccounts{}
	}
	ps = upsertProviderAccount(ps, acct, scopes, meta.Scopes, raw)
	if err := writeSecret(ctx, g.vault.secrets, secrets.OAuthProvider(g.key), ps); err != nil {
		return err
	}
	if connector.ID != "" {
		_ = g.vault.secrets.Delete(ctx, secrets.OAuth(connector.ID)) //nolint:errcheck // migrate legacy single-connector grant cleanly
	}
	g.mu.Lock()
	g.account = acct
	if g.signed != nil {
		*g.signed = acct
	}
	g.mu.Unlock()
	return nil
}

func upsertProviderAccount(ps providerAccounts, acct string, scopes, explicit []string, raw json.RawMessage) providerAccounts {
	if idx := slices.IndexFunc(ps.Accounts, func(e providerAcctEntry) bool { return e.Account == acct }); idx >= 0 {
		if len(explicit) == 0 {
			scopes = unionScopes(ps.Accounts[idx].Scopes, scopes)
		}
		ps.Accounts[idx] = providerAcctEntry{Account: acct, Scopes: scopes, Grant: raw}
	} else {
		ps.Accounts = append(ps.Accounts, providerAcctEntry{Account: acct, Scopes: scopes, Grant: raw})
	}
	if ps.Default == "" || !slices.ContainsFunc(ps.Accounts, func(e providerAcctEntry) bool { return e.Account == ps.Default }) {
		ps.Default = acct
	}
	return ps
}

func (g *providerGrants) Renew(ctx context.Context, renew func(kept json.RawMessage) (json.RawMessage, error)) error {
	g.mu.Lock()
	acct := g.account
	g.mu.Unlock()
	if acct == "" {
		return connectors.ErrSignedOut
	}
	if err := g.vault.renewing(ctx); err != nil {
		return err
	}
	defer func() { <-g.vault.renewal }()
	var connector connectors.Connector
	if g.of != nil {
		connector = *g.of
	}
	ps, ok, err := g.vault.readProviderAccounts(ctx, connector)
	if err != nil {
		return err
	}
	if !ok {
		return connectors.ErrSignedOut
	}
	idx := slices.IndexFunc(ps.Accounts, func(e providerAcctEntry) bool { return e.Account == acct })
	if idx < 0 {
		return connectors.ErrSignedOut
	}
	renewed, err := renew(ps.Accounts[idx].Grant)
	if err != nil {
		return err
	}
	var meta struct {
		Scopes []string `json:"scopes"`
	}
	if json.Unmarshal(renewed, &meta) == nil && len(meta.Scopes) > 0 {
		ps.Accounts[idx].Scopes = unionScopes(ps.Accounts[idx].Scopes, meta.Scopes)
	}
	ps.Accounts[idx].Grant = renewed
	return writeSecret(ctx, g.vault.secrets, secrets.OAuthProvider(g.key), ps)
}

type accountSchemaProp struct {
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Enum        []string `json:"enum,omitempty"`
	Default     string   `json:"default,omitempty"`
}

func hasAccountProperty(schema json.RawMessage) bool {
	props, _, err := toolschema.Read(schema)
	return err == nil && slices.Contains(props, "account")
}

func withAccountProperty(raw json.RawMessage, accounts []string, defaultAcct string) json.RawMessage {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil || root == nil {
		return raw
	}
	var props map[string]json.RawMessage
	if existing, ok := root["properties"]; ok && len(existing) > 0 {
		if err := json.Unmarshal(existing, &props); err != nil {
			return raw
		}
	}
	if props == nil {
		props = map[string]json.RawMessage{}
	}
	if _, exists := props["account"]; exists {
		return raw
	}
	propJSON, err := json.Marshal(accountSchemaProp{
		Type:        "string",
		Description: "Connected OAuth account to run this tool as; defaults to the primary account when omitted.",
		Enum:        accounts,
		Default:     defaultAcct,
	})
	if err != nil {
		return raw
	}
	props["account"] = propJSON
	propsRaw, err := json.Marshal(props)
	if err != nil {
		return raw
	}
	root["properties"] = propsRaw
	out, err := json.Marshal(root)
	if err != nil {
		return raw
	}
	return out
}

func extractAndStripAccount(arguments json.RawMessage) (account string, clean json.RawMessage, refusal string) {
	trimmed := bytes.TrimSpace(arguments)
	if len(trimmed) == 0 {
		return "", json.RawMessage("{}"), ""
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
		return "", arguments, ""
	}
	rawAcct, exists := obj["account"]
	if !exists {
		return "", arguments, ""
	}
	delete(obj, "account")
	if !bytes.Equal(bytes.TrimSpace(rawAcct), []byte("null")) {
		if err := json.Unmarshal(rawAcct, &account); err != nil {
			return "", nil, "account must be a string."
		}
		account = strings.TrimSpace(account)
	}
	if len(obj) == 0 {
		return account, json.RawMessage("{}"), ""
	}
	encoded, err := json.Marshal(obj)
	if err != nil {
		return account, json.RawMessage("{}"), ""
	}
	return account, encoded, ""
}

func stampAccountArgument(arguments json.RawMessage, account string) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if trimmed := bytes.TrimSpace(arguments); len(trimmed) > 0 {
		if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
			return arguments, nil //nolint:nilerr // non-object arguments are left unchanged
		}
	}
	encoded, err := json.Marshal(account)
	if err != nil {
		return nil, err
	}
	obj["account"] = encoded
	return json.Marshal(obj)
}

package manager

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

// authorization is the header a token is sent in.
const authorization = "Authorization"

// tokenHeader returns the header of a server that lets in by a token and declares none.
func tokenHeader() connectors.Header {
	return connectors.Header{
		Name: authorization, Description: "The token the server lets Duq in with", Value: "Bearer {token}", Required: true,
	}
}

// parseLink returns the address and the token of a connection link, https://<address>#token=<token>, all a server
// that lets in by a token is connected by; and whether raw is one.
func parseLink(raw string) (address, token string, ok bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return "", "", false
	}
	token, ok = strings.CutPrefix(u.Fragment, "token=")
	if !ok || token == "" {
		return "", "", false
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String(), token, true
}

// bare returns the token of key when key is the connection link of the server of c, and any other key as it is.
func bare(c connectors.Connector, key string) string {
	if address, token, ok := parseLink(key); ok && address == c.URL {
		return token
	}
	return key
}

// entrust returns the address of the connection link server, whose token it keeps as the key of the connector at that
// address, kept then when it was not; it returns any other server as it is. It asks the server nothing. A link Duq
// connects nothing by, and one of a server kept without a token, keeps none, and the connection of its address answers.
func (m *Manager) entrust(ctx context.Context, server string) (string, error) {
	address, token, ok := parseLink(server)
	if !ok {
		return server, nil
	}
	r, err := m.connector(ctx, address)
	if r.refused != "" || err != nil {
		return address, err
	}
	c := r.connector
	i := slices.IndexFunc(c.Headers, func(h connectors.Header) bool { return h.Name == authorization })
	switch {
	case i < 0 && c.ID != "":
		return address, nil // it is connected without a token, by a sign-in or by nothing.
	case i < 0:
		i = len(c.Headers)
		c.Headers = append(slices.Clone(c.Headers), tokenHeader())
	}
	header := c.Headers[i]
	c, elsewhere, err := m.keep(ctx, c)
	if elsewhere != nil || err != nil {
		return address, err
	}
	keys, err := m.vault.keys(ctx, c)
	if err != nil {
		return address, err
	}
	keys[header.Name] = fill(header.Value, token)
	m.lists.drop(c.ID)
	return address, put(ctx, m.vault, secrets.Connector(c.ID), keys)
}

// keepLink keeps the token of a call of the command connect with a connection link, and returns the words the journal
// is given: the address alone, and those of any other call as they are.
func (m *Manager) keepLink(ctx context.Context, words []string) ([]string, error) {
	if len(words) != 1 {
		return words, nil
	}
	address, err := m.entrust(ctx, words[0])
	return []string{address}, err
}

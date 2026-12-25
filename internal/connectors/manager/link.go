package manager

import (
	"context"
	"errors"
	"net/url"
	"regexp"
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
// A link of an address no connector is kept at is given to the one that waits for its link.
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
	if c.ID == "" {
		if taken, err := m.giveAsked(ctx, server); taken || err != nil {
			return address, err
		}
	}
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
	_, err = m.give(ctx, c, header, token)
	m.lists.drop(c.ID)
	return address, err
}

// giveAsked gives the connection link to the kept connector that waits for one, and returns whether exactly one does:
// a link is given to no other than the one it was asked for.
func (m *Manager) giveAsked(ctx context.Context, link string) (bool, error) {
	list, err := m.store.List(ctx)
	list = slices.DeleteFunc(list, func(l connectors.Listed) bool { return !unplaced(l.Connector) })
	if err != nil || len(list) != 1 {
		return false, err
	}
	c := list[0].Connector
	h, ok := waiting(c, nil)
	if !ok {
		return false, nil
	}
	_, err = m.give(ctx, c, h, link)
	return true, err
}

// give keeps key as the value of the header h of the kept connector c, and returns c. The key of a connector without
// an address is its connection link, whose address c is given; anything else is refused, and nothing is kept.
func (m *Manager) give(ctx context.Context, c connectors.Connector, h connectors.Header, key string) (connectors.Connector, error) {
	if unplaced(c) {
		at, token, ok := parseLink(key)
		if !ok {
			return c, connectors.ActionRefusalError{Text: c.Title + " is connected by a connection link, https://<address>#token=<token>."}
		}
		if reason, ok := address(at); !ok {
			return c, connectors.ActionRefusalError{Text: c.Title + " does not connect by this link: " + reason + "."}
		}
		c.URL, c.Transport, key = at, transport(at), token
		if err := m.decisions.SetAddress(ctx, c, c.URL, c.Transport); err != nil {
			return c, err
		}
	}
	keys, err := m.vault.keys(ctx, c)
	if err != nil {
		return c, err
	}
	keys[h.Name] = fill(h.Value, bare(c, key))
	return c, put(ctx, m.vault, secrets.Connector(c.ID), keys)
}

// link is a connection link in a text, with whatever follows its token up to a space.
var link = regexp.MustCompile(`https://[^\s#]+#token=\S+`)

// closing are the signs that end a link in a sentence, and are of no token.
const closing = ".,;:!?)]}>\"'`*»”"

// redact keeps the token of every connection link in the text of a message and returns the text with the address of
// each in its place, marked for the model.
func (m *Manager) redact(ctx context.Context, text string) (string, error) {
	var failed error
	out := link.ReplaceAllStringFunc(text, func(found string) string {
		raw := strings.TrimRight(found, closing)
		_, err := m.entrust(ctx, raw)
		failed = errors.Join(failed, err)
		address, _, _ := strings.Cut(raw, "#")
		return address + " (connection link, its token is hidden)" + found[len(raw):]
	})
	return out, failed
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

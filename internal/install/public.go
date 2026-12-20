package install

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/duq-ecosystem/duq/internal/install/screen"
)

// The questions of the public address of Duq and whether Duq serves it itself.
const (
	addressTitle       = "Public address of Duq"
	addressDescription = "https://<domain>, or empty for none. Needed to sign in to MCP servers that ask for it; " +
		"the domain's DNS record must point to this machine."
	addressPrompt = "Public address of Duq (https://<domain>, or empty for none): "
	edgeQuestion  = "Does Duq serve this address itself?"
)

// publicURL asks for the public address of Duq and, for an address, whether Duq serves it itself, which it keeps as
// DUQ_PUBLIC_EDGE; without an address DUQ_PUBLIC_EDGE is false. Input that has ended answers the address empty: a
// deployment, which runs the installer with no input, leaves an installation without an address as it is.
func (c *config) publicURL(ctx context.Context) (string, error) {
	question := screen.Question{Title: addressTitle, Description: addressDescription, Prompt: addressPrompt}
	address, err := c.o.Screen.Ask(ctx, question, checkPublicURL)
	if errors.Is(err, screen.ErrNoAnswer) {
		address, err = "", nil
	}
	if err != nil {
		return "", err
	}
	if address == "" {
		c.values[keyPublicEdge] = "false"
		return "", nil
	}
	served, err := c.o.Screen.Choose(ctx, edgeQuestion, []screen.Option{
		{Name: "yes", Description: "Duq takes the ports 80 and 443 and obtains the certificate"},
		{Name: "no", Description: "a web server of this machine forwards the address to Duq"},
	})
	if err != nil {
		return "", err
	}
	c.values[keyPublicEdge] = strconv.FormatBool(served == "yes")
	if served == "yes" {
		return address, nil
	}
	port, err := c.value(ctx, keyPublicPort)
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintf(c.o.Out, "Forward %s/oauth/ to http://127.0.0.1:%s\n", address, port)
	return address, err
}

// publicEdge returns whether Duq serves its public address itself: the answer to edgeQuestion when the address was
// asked for, otherwise the value of the variable by the order of preference, which is true or false.
func (c *config) publicEdge(ctx context.Context) (string, error) {
	if _, err := c.value(ctx, keyPublicURL); err != nil {
		return "", err
	}
	if edge, ok := c.values[keyPublicEdge]; ok {
		return edge, nil
	}
	edge, err := c.preferred(ctx, keyPublicEdge)
	if err == nil && edge != "true" && edge != "false" {
		return "", fmt.Errorf("%s: not true or false: %q", keyPublicEdge, edge)
	}
	return edge, err
}

// publicHost returns the host of the public address of Duq, which the service edge obtains the certificate of; empty
// without a public address.
func (c *config) publicHost(ctx context.Context) (string, error) {
	address, err := c.value(ctx, keyPublicURL)
	if err != nil || address == "" {
		return "", err
	}
	u, err := url.Parse(address)
	if err != nil {
		return "", fmt.Errorf("%s: %w", keyPublicURL, err)
	}
	return u.Host, nil
}

// PublicURL reports whether address is a public address of Duq: https://<host> without a path, a query or a fragment.
func PublicURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Host != "" && address == "https://"+u.Host
}

// checkPublicURL accepts an empty answer and a public address of Duq.
func checkPublicURL(_ context.Context, answer string) (string, error) {
	if answer != "" && !PublicURL(answer) {
		return "The address is not https://<domain> without a path.", nil
	}
	return "", nil
}

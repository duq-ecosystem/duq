package install

import (
	"context"
	"errors"

	"github.com/duq-ecosystem/duq/internal/publicaddress"
)

// The questions of the public address of Duq and whether Duq serves it itself.
const (
	addressTitle       = "Public address of Duq"
	addressDescription = "https://<domain>, or empty for none. Needed to sign in to MCP servers that ask for it; " +
		"the domain's DNS record must point to this machine."
	addressPrompt = "Public address of Duq (https://<domain>, or empty for none): "
	edgeQuestion  = "Does Duq serve this address itself?"
)

// loopback is the address of the machine's loopback interface, and Local the start of an HTTP address on it, before
// its port.
const (
	loopback = "127.0.0.1"
	Local    = "http://" + loopback + ":" // NOSONAR: the loopback address of the core's own port on this host, which no TLS guards.
)

// public asks for the public address of Duq and, for an address, whether Duq serves it itself, and returns both;
// without an address it asks nothing more. For an address a web server of the machine forwards, it shows where to
// forward it to: the port port of the loopback interface.
func public(ctx context.Context, s Screen, port string) (address string, edge bool, err error) {
	address, err = askAddress(ctx, s)
	if err != nil || address == "" {
		return address, false, err
	}
	if edge, err = askEdge(ctx, s); err != nil || edge {
		return address, edge, err
	}
	return address, false, s.Tell("Forward " + address + "/oauth/ to " + Local + port)
}

// askAddress asks for the public address of Duq. Input that has ended answers it empty: a deployment, which runs the
// installer with no input, leaves an installation without an address as it is.
func askAddress(ctx context.Context, s Screen) (string, error) {
	question := Question{Title: addressTitle, Description: addressDescription, Prompt: addressPrompt}
	address, err := s.Ask(ctx, question, func(_ context.Context, answer string) (string, error) {
		if answer != "" && !publicaddress.Valid(answer) {
			return "The address is not https://<domain> without a path.", nil
		}
		return "", nil
	})
	if errors.Is(err, ErrNoAnswer) {
		return "", nil
	}
	return address, err
}

// askEdge asks whether Duq serves its public address itself.
func askEdge(ctx context.Context, s Screen) (bool, error) {
	served, err := s.Choose(ctx, edgeQuestion, []Option{
		{Name: "yes", Description: "Duq takes the ports 80 and 443 and obtains the certificate"},
		{Name: "no", Description: "a web server of this machine forwards the address to Duq"},
	})
	return served == "yes", err
}

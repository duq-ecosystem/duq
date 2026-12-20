package connectors

import (
	"errors"
	"net/url"
	"strings"
)

// Address returns the address raw of a server Duq connects to: printable ASCII only, an internationalised host in its
// punycode form; https, with a host without a zone, without user information, query or fragment. Its error says what raw is not.
func Address(raw string) (*url.URL, error) {
	if strings.ContainsFunc(raw, func(r rune) bool { return r < '!' || r > '~' }) {
		return nil, errors.New("it has a character that is not ASCII")
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, err
	case u.Scheme != "https":
		return nil, errors.New("it is not https")
	case u.Host == "":
		return nil, errors.New("it has no host")
	case strings.Contains(u.Hostname(), "%"):
		return nil, errors.New("it has a zone")
	case u.User != nil:
		return nil, errors.New("it has user information")
	case u.RawQuery != "" || u.ForceQuery:
		return nil, errors.New("it has a query")
	case u.Fragment != "" || u.RawFragment != "":
		return nil, errors.New("it has a fragment")
	}
	return u, nil
}

// notAddress is the error of a server whose address Duq does not connect to.
type notAddress struct {
	reason error
}

func (n notAddress) Error() string {
	return "is not an address Duq connects to: " + n.reason.Error()
}

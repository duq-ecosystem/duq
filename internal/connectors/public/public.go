// Package public is the rule of the outside that Duq reaches for the connectors: an https address of a server, an
// https link Duq gives the owner, and a public IP address dialed.
package public

import (
	"errors"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// Flaw is what keeps a text from being an address Duq reaches. The connectors tell it to the owner in their words.
type Flaw int

// The flaws of an address.
const (
	NotASCII Flaw = iota + 1
	NotHTTPS
	NoHost
	Zone
	UserInformation
	Query
	Fragment
)

// FlawError is the error of a text that is not an address Duq reaches by its Flaw.
type FlawError struct {
	Flaw Flaw
}

func (e FlawError) Error() string {
	return "the address has the flaw " + strconv.Itoa(int(e.Flaw))
}

// Address returns the address raw of a server Duq connects to: an https address without a query or a fragment.
// Its error is the FlawError of raw, or the error of a text that does not parse as an address.
func Address(raw string) (*url.URL, error) {
	u, err := httpsAddress(raw)
	switch {
	case err != nil:
		return nil, err
	case u.RawQuery != "" || u.ForceQuery:
		return nil, FlawError{Query}
	}
	return u, unfragmented(u)
}

// Link returns the link raw Duq gives the owner to open: an https address, with any query, without a fragment. Its
// error is the FlawError of raw, or the error of a text that does not parse as an address.
func Link(raw string) (*url.URL, error) {
	u, err := httpsAddress(raw)
	if err != nil {
		return nil, err
	}
	return u, unfragmented(u)
}

// httpsAddress returns the address raw: printable ASCII only, an internationalised host in its punycode form; https,
// with a host without a zone, without user information.
func httpsAddress(raw string) (*url.URL, error) {
	if strings.ContainsFunc(raw, func(r rune) bool { return r < '!' || r > '~' }) {
		return nil, FlawError{NotASCII}
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, err
	case u.Scheme != "https":
		return nil, FlawError{NotHTTPS}
	case u.Host == "":
		return nil, FlawError{NoHost}
	case strings.Contains(u.Hostname(), "%"):
		return nil, FlawError{Zone}
	case u.User != nil:
		return nil, FlawError{UserInformation}
	}
	return u, nil
}

// unfragmented returns nil for the address u without a fragment, and otherwise the FlawError of a Fragment.
func unfragmented(u *url.URL) error {
	if u.Fragment != "" || u.RawFragment != "" {
		return FlawError{Fragment}
	}
	return nil
}

// notPublic holds the prefixes of the addresses a connector or the registry is never dialed at, parsed once.
var notPublic = parse([]string{ //nolint:gochecknoglobals // The prefixes, parsed once, read only.
	"0.0.0.0/8",      // this network, and the unspecified address (RFC 791)
	"10.0.0.0/8",     // private (RFC 1918)
	"100.64.0.0/10",  // shared address space, where some clouds serve their metadata (RFC 6598)
	"127.0.0.0/8",    // loopback (RFC 1122)
	"169.254.0.0/16", // link-local, where clouds serve their metadata (RFC 3927)
	"172.16.0.0/12",  // private (RFC 1918)
	"192.0.0.0/24",   // IETF protocol assignments (RFC 6890)
	"192.168.0.0/16", // private (RFC 1918)
	"198.18.0.0/15",  // benchmarking (RFC 2544)
	"224.0.0.0/4",    // multicast (RFC 5771)
	"240.0.0.0/4",    // reserved, and the limited broadcast 255.255.255.255 (RFC 1112, RFC 919)
	"::/96",          // the unspecified address, loopback and IPv4-compatible addresses (RFC 4291)
	"64:ff9b::/96",   // the well-known prefix of NAT64, which reaches an IPv4 address (RFC 6052)
	"64:ff9b:1::/48", // local-use NAT64 (RFC 8215)
	"2001::/32",      // Teredo, which reaches an IPv4 address (RFC 4380)
	"2002::/16",      // 6to4, which reaches an IPv4 address (RFC 3056)
	"fc00::/7",       // unique local (RFC 4193)
	"fe80::/10",      // link-local (RFC 4291)
	"ff00::/8",       // multicast (RFC 4291)
})

// parse returns the prefixes, each of which parses.
func parse(prefixes []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(prefixes))
	for _, p := range prefixes {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}

// Control is the control of a dialer that refuses a connection to a remote address with a zone, which no prefix
// contains, or of a prefix of notPublic; an IPv4-mapped IPv6 address is checked as its IPv4 address.
func Control(_, address string, _ syscall.RawConn) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := addrPort.Addr().Unmap()
	if ip.Zone() != "" || slices.ContainsFunc(notPublic, func(p netip.Prefix) bool { return p.Contains(ip) }) {
		return errors.New(ip.String() + " is not a public address")
	}
	return nil
}

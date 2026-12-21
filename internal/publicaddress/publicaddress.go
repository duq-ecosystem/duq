// Package publicaddress is the rule of the public address of Duq, DUQ_PUBLIC_URL: the core checks its configuration
// with it, and the installer the owner's answer.
package publicaddress

import "net/url"

// Valid reports whether address is a public address of Duq: https://<host> without a path, a query or a fragment.
func Valid(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Host != "" && address == "https://"+u.Host
}

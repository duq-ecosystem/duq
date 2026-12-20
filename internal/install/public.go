package install

import (
	"context"
	"fmt"
	"net/url"
)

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

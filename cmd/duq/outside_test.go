package main

import (
	"strings"
	"testing"
)

func TestPipelineASharedOrReservedAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	refused := map[string]string{
		"100.64.0.1:443": "tcp4", "198.18.0.1:443": "tcp4", "240.0.0.1:80": "tcp4", "[64:ff9b::7f00:1]:443": "tcp6",
		"127.0.0.1:80": "tcp4", "10.0.0.5:443": "tcp4", "169.254.169.254:80": "tcp4", "[::1]:443": "tcp6",
		"[::ffff:10.0.0.5]:443": "tcp6", "[fe80::1]:443": "tcp6", "224.0.0.1:80": "tcp4",
	}
	for address, network := range refused {
		if err := public()(network, address, nil); err == nil || !strings.Contains(err.Error(), address+" is not a public address") {
			t.Errorf("public(%s) returned %v, want it refused as not a public address", address, err)
		}
	}
}

func TestPipelineAPublicAddressOnAnotherPortIsDialed(t *testing.T) {
	t.Parallel()
	if err := public()("tcp4", "93.184.216.34:8443", nil); err != nil {
		t.Errorf("public(93.184.216.34:8443) returned %v, want it dialed", err)
	}
}

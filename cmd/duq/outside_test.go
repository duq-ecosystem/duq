package main

import "testing"

func TestAPrivateAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	refused := map[string]string{
		"127.0.0.1:80": "127.0.0.1", "10.0.0.5:443": "10.0.0.5", "169.254.169.254:80": "169.254.169.254", "[::1]:443": "::1",
		"[::ffff:10.0.0.5]:443": "10.0.0.5", "[fe80::1]:443": "fe80::1", "224.0.0.1:80": "224.0.0.1",
	}
	for address, host := range refused {
		if err := public("tcp", address, nil); err == nil || err.Error() != host+" is not a public address" {
			t.Errorf("public(%s) returned %v", address, err)
		}
	}
	if err := public("tcp", "93.184.216.34:443", nil); err != nil {
		t.Errorf("public(93.184.216.34:443) returned %v", err)
	}
}

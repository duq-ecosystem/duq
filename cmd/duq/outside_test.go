package main

import "testing"

func TestAPrivateAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"127.0.0.1:80", "10.0.0.5:443", "169.254.169.254:80", "[::1]:443"} {
		if err := publicOnly("tcp", address, nil); err == nil {
			t.Errorf("the check allowed %s, want it refused", address)
		}
	}
	if err := publicOnly("tcp", "93.184.216.34:443", nil); err != nil {
		t.Fatalf("the check refused 93.184.216.34:443 with %v, want it allowed", err)
	}
	if err := publicOnly("tcp", "127.0.0.1:80", nil); err == nil || err.Error() != "127.0.0.1 is not a public address" {
		t.Fatalf("the check refused 127.0.0.1:80 with %v, want 127.0.0.1 is not a public address", err)
	}
}

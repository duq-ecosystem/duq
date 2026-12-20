package public_test

import (
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors/public"
)

func TestAPrivateAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"127.0.0.1:80", "10.0.0.5:443", "169.254.169.254:80", "[::1]:443", "100.100.100.200:80"} {
		if err := public.Control("tcp", address, nil); err == nil {
			t.Errorf("the check allowed %s, want it refused", address)
		}
	}
	if err := public.Control("tcp", "93.184.216.34:443", nil); err != nil {
		t.Fatalf("the check refused 93.184.216.34:443 with %v, want it allowed", err)
	}
	if err := public.Control("tcp", "127.0.0.1:80", nil); err == nil || err.Error() != "127.0.0.1 is not a public address" {
		t.Fatalf("the check refused 127.0.0.1:80 with %v, want 127.0.0.1 is not a public address", err)
	}
}

func TestASpecialAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	for _, address := range []string{
		"0.1.2.3:443", "192.0.0.8:443", "198.18.0.1:443", "198.19.255.1:443", "240.0.0.1:443", "255.255.255.255:443",
		"[64:ff9b::a00:1]:443", "[64:ff9b:1::1]:443", "[2002:a00:1::1]:443", "[::a00:1]:443", "[fc00::1]:443",
		"[fe80::1]:443", "[ff02::1]:443", "[::]:443", "224.0.0.1:443", "172.16.0.1:443", "192.168.1.1:443",
		"[::1%lo]:443", "[2606:4700::1%eth0]:443", "[2001:0:4136:e378::1]:443",
	} {
		if err := public.Control("tcp", address, nil); err == nil {
			t.Errorf("the check allowed %s, want it refused", address)
		}
	}
	for _, address := range []string{"192.0.2.1:443", "198.51.100.1:443", "203.0.113.1:443", "[2001:db8::1]:443", "[2606:4700::1]:443"} {
		if err := public.Control("tcp", address, nil); err != nil {
			t.Errorf("the check refused %s with %v, want it allowed", address, err)
		}
	}
}

func TestALinkIsAnHTTPSAddressThatMayHaveAQuery(t *testing.T) {
	t.Parallel()
	if _, err := public.Link("https://auth.example/authorize?state=s"); err != nil {
		t.Fatalf("Link refused an https link with a query: %v", err)
	}
	for raw, want := range map[string]public.Flaw{
		"http://localhost:631/admin":         public.NotHTTPS,
		"https://u:p@auth.example/authorize": public.UserInformation,
		"https://auth.example/authorize#top": public.Fragment,
		"https:///authorize":                 public.NoHost,
	} {
		var flawed public.FlawError
		if _, err := public.Link(raw); !errors.As(err, &flawed) || flawed.Flaw != want {
			t.Errorf("Link(%q) returned %v, want %v", raw, err, want)
		}
	}
}

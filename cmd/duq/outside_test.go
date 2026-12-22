package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
)

func TestPipelineASharedOrReservedAddressIsRefusedAtTheDial(t *testing.T) {
	t.Parallel()
	connectors := realOutside().connectors
	for _, address := range []string{
		"100.64.0.1:443", "198.18.0.1:443", "240.0.0.1:80", "[64:ff9b::7f00:1]:443", "127.0.0.1:80", "10.0.0.5:443",
		"169.254.169.254:80", "[::1]:443", "[::ffff:10.0.0.5]:443", "[fe80::1]:443", "224.0.0.1:80",
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := connectors.RoundTrip(req)
		if err == nil {
			t.Errorf("RoundTrip(GET http://%s/) = %d, nil; want it refused as not a public address", address, resp.StatusCode)
			if err := resp.Body.Close(); err != nil {
				t.Error(err)
			}
		} else if !strings.Contains(err.Error(), " is not a public address") {
			t.Errorf("RoundTrip(GET http://%s/) = _, %v; want it refused as not a public address", address, err)
		}
	}
}

func TestPipelineACoreWithoutATransportOfTheConnectorsStopsAtStart(t *testing.T) {
	t.Parallel()
	open := inMemory(identitytest.New(), keptCredential(t))
	open.connectors = nil
	r := runCoreWith(t, open, "rev", coreEnvironment(t))
	if r.code != 1 || !strings.HasPrefix(r.stderr, "duq: ") || !strings.Contains(r.stderr, "has no transport") {
		t.Errorf("duq without a transport of the connectors left %+v; want 1 and the refusal of a client without a transport", r)
	}
}

func TestPipelineAPublicAddressOnAnotherPortIsDialed(t *testing.T) {
	t.Parallel()
	// A dial of a public address would leave the test's process; the control the dialer runs is asked alone.
	if err := public()("tcp4", "93.184.216.34:8443", nil); err != nil {
		t.Errorf("public()(tcp4, 93.184.216.34:8443) = %v; want nil", err)
	}
}

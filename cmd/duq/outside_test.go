package main

import (
	"net/http"
	"testing"
)

func TestTheConnectorsTransportDialsDirectlyWithTheDefaultDialer(t *testing.T) {
	t.Parallel()
	transport, ok := connectorsTransport().(*http.Transport)
	if !ok {
		t.Fatal("the connectors' transport is not an *http.Transport")
	}
	if transport.Proxy != nil {
		t.Fatal("the connectors' transport has a proxy, want it to dial the servers directly")
	}
	if dialer := connectorsDialer(); dialer.Timeout != 0 || dialer.KeepAlive != 0 || dialer.Control == nil {
		t.Fatalf("the connectors' dialer is %+v, want the standard dialer with the check", dialer)
	}
}

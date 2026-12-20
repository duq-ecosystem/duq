package main

import (
	"net/http"
	"testing"
	"time"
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
	if dialer := connectorsDialer(); dialer.Timeout != 30*time.Second || dialer.KeepAlive != 30*time.Second ||
		dialer.Control == nil {
		t.Fatalf("the connectors' dialer is %+v, want the timeouts of net/http's default transport and the check", dialer)
	}
}

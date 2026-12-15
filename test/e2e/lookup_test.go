package e2e

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nats-io/nats.go"
)

// respondWith subscribes a test responder on subject that answers every request with reply, and waits until the
// server has the subscription.
func respondWith(t *testing.T, subject string, reply *nats.Msg) {
	t.Helper()
	nc := connectBus(t)
	if _, err := nc.Subscribe(subject, func(msg *nats.Msg) {
		if err := msg.RespondMsg(reply); err != nil {
			t.Error(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := nc.Flush(); err != nil {
		t.Fatal(err)
	}
}

func assertJSONContentType(t *testing.T, got response) {
	t.Helper()
	if ct := got.header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("content type %q, want application/json", ct)
	}
}

func TestLookupOfAConnectedNode(t *testing.T) {
	_, addr := startCore(t, coreEnv(t))
	node := startNode(t, "alpha")
	got := get(t, "http://"+addr+"/nodes/alpha", nil)
	assertResponse(t, got, http.StatusOK, map[string]any{"name": "alpha", "version": revision})
	if line := node.waitFor("info request"); line["request_id"] != got.header.Get("X-Request-Id") {
		t.Errorf("info request line request_id %v, want %q", line["request_id"], got.header.Get("X-Request-Id"))
	}
}

func TestLookupWithAnInvalidName(t *testing.T) {
	_, addr := startCore(t, withEnv(coreEnv(t), "DUQ_NATS_URL", ptr("nats://127.0.0.1:"+closedPort(t))))
	got := get(t, "http://"+addr+"/nodes/Alpha.1", nil)
	assertResponse(t, got, http.StatusBadRequest, map[string]any{"error": "invalid node name"})
	assertJSONContentType(t, got)
}

func TestLookupWhileTheBusIsNotConnected(t *testing.T) {
	_, addr := startCore(t, withEnv(coreEnv(t), "DUQ_NATS_URL", ptr("nats://127.0.0.1:"+closedPort(t))))
	got := get(t, "http://"+addr+"/nodes/alpha", nil)
	assertResponse(t, got, http.StatusServiceUnavailable, map[string]any{"error": "bus not connected"})
}

func TestLookupOfAnAbsentNode(t *testing.T) {
	_, addr := startCore(t, coreEnv(t))
	got := get(t, "http://"+addr+"/nodes/beta", nil)
	assertResponse(t, got, http.StatusNotFound, map[string]any{"error": "node not found"})
	assertJSONContentType(t, got)
}

func TestLookupOfANodeThatRepliesWithAnError(t *testing.T) {
	reply := nats.NewMsg("")
	reply.Header.Set("Duq-Error", "boom")
	respondWith(t, "duq.node.gamma.info", reply)
	_, addr := startCore(t, coreEnv(t))
	got := get(t, "http://"+addr+"/nodes/gamma", nil)
	assertResponse(t, got, http.StatusBadGateway, map[string]any{"error": "node error: boom"})
}

func TestLookupOfANodeThatRepliesWithGarbage(t *testing.T) {
	respondWith(t, "duq.node.delta.info", &nats.Msg{Data: []byte{0xFF, 0xFF}})
	_, addr := startCore(t, coreEnv(t))
	got := get(t, "http://"+addr+"/nodes/delta", nil)
	if got.status != http.StatusBadGateway {
		t.Errorf("status %d, want 502", got.status)
	}
	text, ok := got.body["error"].(string)
	if len(got.body) != 1 || !ok || !strings.HasPrefix(text, "invalid node reply") {
		t.Errorf("body %v is not a single error field starting with %q", got.body, "invalid node reply")
	}
}

package e2e

import (
	"net/netip"
	"strings"
	"syscall"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/nats-io/nats.go"
	"github.com/testcontainers/testcontainers-go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// connectBus connects a test client to the shared bus.
func connectBus(t *testing.T) *nats.Conn {
	t.Helper()
	nc, err := nats.Connect(natsURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(nc.Close)
	return nc
}

// startNode starts a node named name on the shared bus and waits for its ready line.
func startNode(t *testing.T, name string) *proc {
	t.Helper()
	node := start(t, binary(t, "duq-node"), nodeEnv(t, name))
	node.waitFor("ready")
	return node
}

// request sends data to subject with the given headers and returns the reply.
func request(t *testing.T, nc *nats.Conn, subject string, data []byte, header nats.Header) *nats.Msg {
	t.Helper()
	reply, err := nc.RequestMsgWithContext(t.Context(), &nats.Msg{Subject: subject, Data: data, Header: header})
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func marshal(t *testing.T, m proto.Message) []byte {
	t.Helper()
	data, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNodeAnswersAnInformationRequest(t *testing.T) {
	node := startNode(t, "alpha")
	reply := request(t, connectBus(t), "duq.node.alpha.info", marshal(t, &nodev1.InfoRequest{}),
		nats.Header{"Duq-Request-Id": []string{"0123"}})
	if v := reply.Header.Get("Duq-Error"); v != "" {
		t.Fatalf("reply has Duq-Error %q", v)
	}
	var info nodev1.InfoResponse
	if err := proto.Unmarshal(reply.Data, &info); err != nil {
		t.Fatal(err)
	}
	if info.GetName() != "alpha" || info.GetVersion() != revision {
		t.Errorf("reply name %q version %q, want alpha %q", info.GetName(), info.GetVersion(), revision)
	}
	if line := node.waitFor("info request"); line["request_id"] != "0123" {
		t.Errorf("info request line request_id %v, want 0123", line["request_id"])
	}
}

func TestRequestWithoutAnIdentifierIsRefused(t *testing.T) {
	startNode(t, "alpha")
	reply := request(t, connectBus(t), "duq.node.alpha.info", marshal(t, &nodev1.InfoRequest{}), nil)
	if len(reply.Data) != 0 {
		t.Errorf("reply payload %x, want empty", reply.Data)
	}
	if v := reply.Header.Get("Duq-Error"); v != "missing Duq-Request-Id" {
		t.Errorf("Duq-Error %q, want %q", v, "missing Duq-Request-Id")
	}
}

func TestUndecodableRequestIsRefused(t *testing.T) {
	startNode(t, "alpha")
	reply := request(t, connectBus(t), "duq.node.alpha.info", []byte{0xFF, 0xFF},
		nats.Header{"Duq-Request-Id": []string{"0123"}})
	if len(reply.Data) != 0 {
		t.Errorf("reply payload %x, want empty", reply.Data)
	}
	if v := reply.Header.Get("Duq-Error"); !strings.HasPrefix(v, "cannot decode duq.node.v1.InfoRequest") {
		t.Errorf("Duq-Error %q does not start with %q", v, "cannot decode duq.node.v1.InfoRequest")
	}
}

func TestNodeConnectsWhenTheBusAppears(t *testing.T) {
	port := closedPort(t)
	node := start(t, binary(t, "duq-node"),
		withEnv(nodeEnv(t, "alpha"), "DUQ_NODE_NATS_URL", ptr("nats://127.0.0.1:"+port)))

	bus, err := tcnats.Run(t.Context(), natsImage,
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) {
			hc.PortBindings = network.PortMap{
				network.MustParsePort("4222/tcp"): {{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: port}},
			}
		}))
	testcontainers.CleanupContainer(t, bus)
	if err != nil {
		t.Fatal(err)
	}
	node.waitFor("ready")
}

func TestNodeStopsOnSIGTERM(t *testing.T) {
	node := startNode(t, "alpha")
	if err := node.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if _, code := node.exit(); code != 0 {
		t.Fatalf("exit code %d, want 0; stderr: %s", code, node.stderr)
	}
}

package integration

import (
	"net/netip"
	"path/filepath"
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

// nodeEnv is a configuration of the node named name on the NATS of the run.
func nodeEnv(name string) []string {
	return []string{"DUQ_NODE_NAME=" + name, "DUQ_NODE_NATS_URL=" + natsURL}
}

// startNode starts a node named name on the NATS of the run and waits for its ready line.
func startNode(t *testing.T, name string) *proc {
	t.Helper()
	node := start(t, binary(t, "duq-node"), nodeEnv(name))
	node.waitFor("ready")
	return node
}

func TestNodeAnswersAnInformationRequest(t *testing.T) {
	t.Parallel()
	name := uniqueName(t, "node")
	node := startNode(t, name)
	data, err := proto.Marshal(&nodev1.InfoRequest{})
	if err != nil {
		t.Fatal(err)
	}

	reply, err := connectBus(t).RequestMsgWithContext(t.Context(), &nats.Msg{
		Subject: "duq.node." + name + ".info", Data: data, Header: nats.Header{"Duq-Request-Id": []string{"0123"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	if v := reply.Header.Get("Duq-Error"); v != "" {
		t.Fatalf("reply has Duq-Error %q", v)
	}
	var info nodev1.InfoResponse
	if err := proto.Unmarshal(reply.Data, &info); err != nil {
		t.Fatal(err)
	}
	if info.GetName() != name || info.GetVersion() != revision {
		t.Errorf("reply name %q version %q, want %s %q", info.GetName(), info.GetVersion(), name, revision)
	}
	if line := node.waitFor("info request"); line["request_id"] != "0123" {
		t.Errorf("info request line request_id %v, want 0123", line["request_id"])
	}
}

func TestNodeStopsOnSIGTERM(t *testing.T) {
	t.Parallel()
	node := startNode(t, uniqueName(t, "node"))
	if err := node.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if _, code := node.exit(); code != 0 {
		t.Fatalf("exit code %d, want 0; stderr: %s", code, node.stderr)
	}
}

func TestNodeFailsWhenTheReadinessSocketIsMissing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "missing")
	node := start(t, binary(t, "duq-node"), append(nodeEnv(uniqueName(t, "node")), "NOTIFY_SOCKET="+path))
	for node.out.Scan() {
		if decodeLine(t, node.out.Text())["msg"] == "ready" {
			t.Fatalf("node wrote a ready line: %s", node.out.Text())
		}
	}
	if _, code := node.exit(); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if stderr := node.stderr.String(); !strings.HasPrefix(stderr, "duq-node: ") {
		t.Errorf("stderr %q does not start with %q", stderr, "duq-node: ")
	}
}

// TestNodeConnectsWhenTheBusAppears starts a NATS of its own, on a port the node already tries: the NATS of the run
// cannot appear after the node.
func TestNodeConnectsWhenTheBusAppears(t *testing.T) {
	t.Parallel()
	port := closedPort(t)
	node := start(t, binary(t, "duq-node"), []string{"DUQ_NODE_NAME=" + uniqueName(t, "node"), "DUQ_NODE_NATS_URL=nats://127.0.0.1:" + port})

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

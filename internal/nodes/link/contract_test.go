package link

import (
	"context"
	"errors"
	"testing"

	"github.com/jhump/grpctunnel"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
)

// TestLinkKeepsTheContract connects a node of the contract by opening its tunnel to the link, and takes it away by
// closing the tunnel from the node's side; leave returns once the link's handler has dropped the tunnel.
func TestLinkKeepsTheContract(t *testing.T) {
	t.Parallel()
	nodestest.Contract(t, func(t *testing.T) (nodes.Nodes, func(nodes.Name, nodestest.Peer) func()) {
		t.Helper()
		closed := make(chan struct{}, 1)
		// The handler calls the option before it drops the tunnel itself; Close drops it at once.
		c := newCore(t, func(ch grpctunnel.TunnelChannel) {
			ch.Close()
			closed <- struct{}{}
		})
		return c.link, func(name nodes.Name, p nodestest.Peer) func() {
			n := &peer{Peer: p, accepted: make(chan struct{}, 1)}
			opened := c.open(t, name.String(), alphaKey, n)
			<-n.accepted
			return func() {
				opened.close()
				if err := <-opened.ended; status.Code(err) != codes.Canceled {
					t.Errorf("the tunnel ends with %v; want the code %v of its close by the node", err, codes.Canceled)
				}
				<-closed
			}
		}
	})
}

// peer is the service of a node of the contract served over its tunnel.
type peer struct {
	nodev1.UnimplementedNodeServiceServer
	nodestest.Peer
	accepted chan struct{}
}

func (p *peer) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	p.accepted <- struct{}{}
	return &nodev1.AcceptedResponse{}, nil
}

func (p *peer) Info(ctx context.Context, _ *nodev1.InfoRequest) (*nodev1.InfoResponse, error) {
	return &nodev1.InfoResponse{Version: p.Version}, p.answer(ctx)
}

func (p *peer) SwitchEngine(ctx context.Context, _ *nodev1.SwitchEngineRequest) (*nodev1.SwitchEngineResponse, error) {
	return &nodev1.SwitchEngineResponse{}, p.answer(ctx)
}

// answer is the end of a request: it waits for the end of the request when the peer waits, and is the peer's cause.
func (p *peer) answer(ctx context.Context) error {
	if p.Waits {
		<-ctx.Done()
		return ctx.Err()
	}
	if p.Cause != "" {
		return errors.New(p.Cause)
	}
	return nil
}

// Package link is the core's side of the tunnels the nodes open: the tunnel service of grpctunnel, the check of a
// node's key, and the port nodes as a client of NodeService over the tunnel of a node's name.
package link

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"strings"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

// errRefused ends the tunnel of a node whose name or key the core does not accept.
var errRefused = status.Error(codes.Unauthenticated, "the node's name or key is refused")

// Link accepts the tunnels of the nodes and asks the nodes through them.
type Link struct {
	keys    secrets.Store
	log     *slog.Logger
	tunnels *grpctunnel.TunnelServiceHandler
}

var _ nodes.Nodes = (*Link)(nil)

// New returns the link that checks a node's key against the hash keys keeps under secrets.Node of its name, and logs
// to log the failure of a node to take its acceptance.
func New(keys secrets.Store, log *slog.Logger) *Link { return newLink(keys, log, nil) }

// newLink returns the link of New whose handler calls closed, the option OnReverseTunnelClose of grpctunnel, once a
// tunnel has ended and the handler no longer holds it; the tests of the package wait on it.
func newLink(keys secrets.Store, log *slog.Logger, closed func(grpctunnel.TunnelChannel)) *Link {
	l := &Link{keys: keys, log: log}
	l.tunnels = grpctunnel.NewTunnelServiceHandler(grpctunnel.TunnelServiceHandlerOptions{
		AffinityKey:          func(ch grpctunnel.TunnelChannel) any { return value(ch.Context(), tunnel.NameHeader) },
		OnReverseTunnelOpen:  l.accept,
		OnReverseTunnelClose: closed,
	})
	return l
}

// Service is the description and the implementation of the tunnel service the nodes open their tunnels on, for the
// RegisterService of a server.
func (l *Link) Service() (*grpc.ServiceDesc, any) {
	return &tunnelpb.TunnelService_ServiceDesc, l.tunnels.Service()
}

// accept closes every other tunnel of the name of ch the handler holds, and tells the node it is accepted; the
// failure of a node at that call is logged, as the library gives the hook nobody to return it to, and its tunnel is
// closed.
func (l *Link) accept(ch grpctunnel.TunnelChannel) {
	n := value(ch.Context(), tunnel.NameHeader)
	for _, older := range l.tunnels.AllReverseTunnels() {
		if older != ch && value(older.Context(), tunnel.NameHeader) == n {
			older.Close()
		}
	}
	if _, err := nodev1.NewNodeServiceClient(ch).Accepted(ch.Context(), &nodev1.AcceptedRequest{}); err != nil {
		l.log.Error("node not accepted", "node", n, "error", err)
		ch.Close()
	}
}

// Version asks the node name for the version it runs over its tunnel.
func (l *Link) Version(ctx context.Context, name nodes.Name, requestID string) (string, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return "", err
	}
	info, err := client.Info(ctx, &nodev1.InfoRequest{RequestId: requestID})
	if err != nil {
		return "", answered(ctx, err)
	}
	return info.GetVersion(), nil
}

// SwitchEngine asks the node name over its tunnel to switch the engine of its installation.
func (l *Link) SwitchEngine(ctx context.Context, name nodes.Name, requestID, engine string) error {
	client, err := l.client(ctx, name)
	if err != nil {
		return err
	}
	if _, err := client.SwitchEngine(ctx, &nodev1.SwitchEngineRequest{RequestId: requestID, Engine: engine}); err != nil {
		return answered(ctx, err)
	}
	return nil
}

// client is the client of the service of the node name over its tunnel, or the error of ctx when it has ended: a call
// in an ended context may still be answered. A call of a name with no tunnel is answered with the status Unavailable.
func (l *Link) client(ctx context.Context, name nodes.Name) (nodev1.NodeServiceClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nodev1.NewNodeServiceClient(l.tunnels.KeyAsChannel(name.String())), nil
}

// answered is the error of a call that failed: the error of ctx when it ended, the end of the tunnel for the status
// Canceled, nodes.ErrNotConnected for Unavailable, no tunnel at the call, and a nodes.RemoteError with the status's
// text for any other, what the node's side answered.
func answered(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s := status.Convert(err)
	if s.Code() == codes.Canceled {
		return nodes.ErrDisconnected
	}
	if s.Code() == codes.Unavailable {
		return nodes.ErrNotConnected
	}
	return &nodes.RemoteError{Cause: s.Message()}
}

// Authenticate is the stream interceptor of the server the nodes open their tunnels on. The name must be a
// nodes.Name and the key a nodes.Key whose hash equals the one kept under node/<name>; otherwise the stream ends with
// the status Unauthenticated before it reaches handler.
func (l *Link) Authenticate(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	ctx := ss.Context()
	text, bearer := strings.CutPrefix(value(ctx, tunnel.KeyHeader), tunnel.KeyScheme)
	n, nameErr := nodes.ParseName(value(ctx, tunnel.NameHeader))
	key, keyErr := nodes.ParseKey(text)
	if !bearer || nameErr != nil || keyErr != nil {
		return errRefused
	}
	kept, err := l.keys.Get(ctx, secrets.Node(n.String()))
	if errors.Is(err, secrets.ErrNotFound) {
		return errRefused
	}
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(key.Hash()), []byte(kept)) != 1 {
		return errRefused
	}
	return handler(srv, ss)
}

// value is the first value of key in the incoming metadata of ctx, or the empty text.
func value(ctx context.Context, key string) string {
	values := metadata.ValueFromIncomingContext(ctx, key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

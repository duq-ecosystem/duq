// Package link is the core's side of the tunnels the nodes open: the tunnel service of grpctunnel, the check of a
// node's key, and the port nodes as a client of NodeService over the tunnel of a node's name.
package link

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jhump/grpctunnel"
	"github.com/jhump/grpctunnel/tunnelpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	voicev1 "github.com/duq-ecosystem/duq/internal/gen/duq/voice/v1"
	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

// errRefused ends the tunnel of a node whose name or key the core does not accept.
var errRefused = status.Error(codes.Unauthenticated, "the node's name or key is refused")

// Option configures optional capabilities of Link.
type Option func(*Link)

// WithStore attaches a nodes.Store to persist node capabilities and last_seen_at.
func WithStore(store nodes.Store) Option {
	return func(l *Link) { l.store = store }
}

// WithVoiceClient attaches the P-7 VoiceService client for proxying NodeVoiceService.Stream.
func WithVoiceClient(client voicev1.VoiceServiceClient) Option {
	return func(l *Link) { l.voice = client }
}

// WithNestFiles attaches the server host nest.Files port so "nest" participates in file and directory transfers.
func WithNestFiles(files nest.Files) Option {
	return func(l *Link) { l.nestFiles = files }
}

// Link accepts the tunnels of the nodes and asks the nodes through them.
type Link struct {
	nodev1.UnimplementedNodeVoiceServiceServer
	nodev1.UnimplementedNodeUpdateServiceServer
	keys       secrets.Store
	log        *slog.Logger
	tunnels    *grpctunnel.TunnelServiceHandler
	store      nodes.Store
	voice      voicev1.VoiceServiceClient
	nestFiles  nest.Files
	readBinary func() ([]byte, error)
	// readSignature reads the signature of that binary.
	readSignature    func() ([]byte, error)
	readTargetBinary func(goos, goarch string) ([]byte, []byte, error)
	revision         string
	autoUpgrade      bool

	streamsMu sync.Mutex
	streams   map[string][]context.CancelFunc

	upgradeMu       sync.Mutex
	upgradeInFlight map[string]bool
	autoAttempts    map[string]int

	connectMu sync.Mutex
	nextSubID uint64
	onConnect map[uint64]func(string)
}

var (
	_ nodes.Nodes   = (*Link)(nil)
	_ nodes.Control = (*Link)(nil)
)

// New returns the link that checks a node's key against the hash keys keeps under secrets.Node of its name, and logs
// to log the failure of a node to take its acceptance.
func New(keys secrets.Store, log *slog.Logger, opts ...Option) *Link {
	return newLink(keys, log, nil, opts...)
}

// newLink returns the link of New whose handler calls closed, the option OnReverseTunnelClose of grpctunnel, once a
// tunnel has ended and the handler no longer holds it; the tests of the package wait on it.
func newLink(keys secrets.Store, log *slog.Logger, closed func(grpctunnel.TunnelChannel), opts ...Option) *Link {
	l := &Link{
		keys:            keys,
		log:             log,
		upgradeInFlight: make(map[string]bool),
		autoAttempts:    make(map[string]int),
	}
	for _, opt := range opts {
		opt(l)
	}
	l.tunnels = grpctunnel.NewTunnelServiceHandler(grpctunnel.TunnelServiceHandlerOptions{
		AffinityKey:          func(ch grpctunnel.TunnelChannel) any { return value(ch.Context(), tunnel.NameHeader) },
		OnReverseTunnelOpen:  l.accept,
		OnReverseTunnelClose: closed,
		InitialWindowSize:    16 << 20,
		MaxChunkSize:         1 << 20,
		MinWindowUpdateSize:  256 << 10,
	})
	return l
}

// Service is the description and the implementation of the tunnel service the nodes open their tunnels on, for the
// RegisterService of a server.
func (l *Link) Service() (*grpc.ServiceDesc, any) {
	return &tunnelpb.TunnelService_ServiceDesc, l.tunnels.Service()
}

// Connected returns a snapshot map of node names that currently have an open reverse tunnel.
func (l *Link) Connected() map[string]bool {
	tunnels := l.tunnels.AllReverseTunnels()
	out := make(map[string]bool, len(tunnels))
	for _, ch := range tunnels {
		if name := value(ch.Context(), tunnel.NameHeader); name != "" {
			out[name] = true
		}
	}
	return out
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
	client := nodev1.NewNodeServiceClient(ch)
	if _, err := client.Accepted(ch.Context(), &nodev1.AcceptedRequest{}); err != nil {
		l.log.Error("node not accepted", "node", n, "error", err)
		ch.Close()
		return
	}
	name, err := nodes.ParseName(n)
	if err != nil {
		return
	}
	if l.store == nil && !l.autoUpgrade {
		l.notifyConnect(name.String())
		return
	}
	info, err := client.Info(ch.Context(), &nodev1.InfoRequest{})
	if err != nil {
		l.log.Warn("node info failed on accept", "node", n, "error", err)
		l.notifyConnect(name.String())
		return
	}
	if l.store != nil {
		if err := l.store.Upsert(ch.Context(), nodes.Record{
			Name:       name,
			Title:      strings.TrimSpace(info.GetTitle()),
			AudioIn:    info.GetAudioIn(),
			AudioOut:   info.GetAudioOut(),
			WakeWord:   info.GetWakeWord(),
			Version:    info.GetVersion(),
			LastSeenAt: time.Now().UTC(),
		}); err != nil {
			l.log.Warn("persist node info failed", "node", n, "error", err)
		}
	}
	l.notifyConnect(name.String())
	l.maybeAutoUpgrade(ch, name, strings.TrimSpace(info.GetVersion()))
}

// OnConnect registers fn to run whenever a paired node's reverse tunnel is accepted and returns an unsubscribe function.
func (l *Link) OnConnect(fn func(name string)) func() {
	if fn == nil {
		return func() {}
	}
	l.connectMu.Lock()
	l.nextSubID++
	id := l.nextSubID
	if l.onConnect == nil {
		l.onConnect = make(map[uint64]func(string))
	}
	l.onConnect[id] = fn
	l.connectMu.Unlock()
	return func() {
		l.connectMu.Lock()
		delete(l.onConnect, id)
		l.connectMu.Unlock()
	}
}

func (l *Link) notifyConnect(name string) {
	l.connectMu.Lock()
	subs := make([]func(string), 0, len(l.onConnect))
	for _, fn := range l.onConnect {
		subs = append(subs, fn)
	}
	l.connectMu.Unlock()
	for _, fn := range subs {
		fn(name)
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
	if _, err := l.authenticate(ss.Context()); err != nil {
		return err
	}
	return handler(srv, ss)
}

func (l *Link) authenticate(ctx context.Context) (nodes.Name, error) {
	text, bearer := strings.CutPrefix(value(ctx, tunnel.KeyHeader), tunnel.KeyScheme)
	n, nameErr := nodes.ParseName(value(ctx, tunnel.NameHeader))
	key, keyErr := nodes.ParseKey(text)
	if !bearer || nameErr != nil || keyErr != nil {
		return nodes.Name{}, errRefused
	}
	kept, err := l.keys.Get(ctx, secrets.Node(n.String()))
	if errors.Is(err, secrets.ErrNotFound) {
		return nodes.Name{}, errRefused
	}
	if err != nil {
		return nodes.Name{}, err
	}
	if subtle.ConstantTimeCompare([]byte(key.Hash()), []byte(kept)) != 1 {
		return nodes.Name{}, errRefused
	}
	return n, nil
}

// Stream proxies an authenticated node's full-duplex audio stream to P-7 (VoiceService.Stream),
// overwriting AudioUp.node with the authenticated node name.
func (l *Link) Stream(stream grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown]) error {
	name, err := l.authenticate(stream.Context())
	if err != nil {
		return err
	}
	if l.voice == nil {
		return status.Error(codes.Unavailable, "voice service is not configured")
	}
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()
	untrack := l.trackStream(name.String(), cancel)
	defer untrack()
	upstream, err := l.voice.Stream(ctx)
	if err != nil {
		return err
	}

	downErr := make(chan error, 1)
	upErr := make(chan error, 1)
	go func() {
		downErr <- forwardDown(stream, upstream)
	}()
	go func() {
		upErr <- forwardUp(stream, upstream, name.String())
	}()
	var firstErr error
	select {
	case firstErr = <-downErr:
		cancel()
		return firstErr
	case firstErr = <-upErr:
		if firstErr == nil {
			err := <-downErr
			cancel()
			return err
		}
		cancel()
		return firstErr
	}
}

func forwardUp(
	src grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown],
	dst grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown],
	nodeName string,
) error {
	for {
		msg, err := src.Recv()
		if errors.Is(err, io.EOF) {
			return dst.CloseSend()
		}
		if err != nil {
			return err
		}
		msg.Node = nodeName
		if err := dst.Send(msg); err != nil {
			return err
		}
	}
}

func forwardDown(
	dst grpc.BidiStreamingServer[voicev1.AudioUp, voicev1.AudioDown],
	src grpc.BidiStreamingClient[voicev1.AudioUp, voicev1.AudioDown],
) error {
	for {
		msg, err := src.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := dst.Send(msg); err != nil {
			return err
		}
	}
}

// value is the first value of key in the incoming metadata of ctx, or the empty text.
func value(ctx context.Context, key string) string {
	values := metadata.ValueFromIncomingContext(ctx, key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

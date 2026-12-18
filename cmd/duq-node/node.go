package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/signal"
	"regexp"
	"syscall"

	"github.com/caarlos0/env/v11"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/version"
)

// namePattern is the pattern of a node name; the gateway and the core check names against the same pattern.
const namePattern = `^[a-z0-9]+(-[a-z0-9]+)*$`

// keySize is the length of the node's key in bytes; the key is written as twice as many hexadecimal digits.
const keySize = 32

var nodeName = regexp.MustCompile(namePattern)

var errRefused = errors.New("the gateway refused the node's key")

type config struct {
	Name        string `env:"DUQ_NODE_NAME,required,notEmpty"`
	GatewayAddr string `env:"DUQ_NODE_GATEWAY_ADDR,required,notEmpty"`
	Key         string `env:"DUQ_NODE_KEY,required,notEmpty"`
}

// Run reads the configuration through lookup and keeps the node's stream to the gateway until SIGTERM or SIGINT,
// logging to w.
func Run(lookup func(string) (string, bool), w io.Writer) error {
	cfg, err := readConfig(lookup)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	conn, err := grpc.NewClient(cfg.GatewayAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("DUQ_NODE_GATEWAY_ADDR: %w", err)
	}
	n := newNode(w, nodev1.NewLinkServiceClient(conn), cfg.Name, cfg.Key, version.Revision, notifier(lookup))
	return errors.Join(n.run(ctx), conn.Close())
}

func readConfig(lookup func(string) (string, bool)) (config, error) {
	var cfg config
	params, err := env.GetFieldParams(&cfg)
	if err != nil {
		return cfg, err
	}
	environment := map[string]string{}
	for _, p := range params {
		if value, ok := lookup(p.Key); ok {
			environment[p.Key] = value
		}
	}
	if err := env.ParseWithOptions(&cfg, env.Options{Environment: environment}); err != nil {
		return cfg, err
	}
	if !nodeName.MatchString(cfg.Name) {
		return cfg, fmt.Errorf("DUQ_NODE_NAME: must match %s", namePattern)
	}
	if raw, err := hex.DecodeString(cfg.Key); err != nil || len(raw) != keySize {
		return cfg, errors.New("DUQ_NODE_KEY: must be 64 hexadecimal digits")
	}
	return cfg, nil
}

// notifier returns the sending of the readiness datagram when the service manager asks for one, and nil when it
// does not.
func notifier(lookup func(string) (string, bool)) func() error {
	path, ok := lookup("NOTIFY_SOCKET")
	if !ok {
		return nil
	}
	return func() error { return notifyReady(path) }
}

// node keeps the node's stream to the gateway and answers the requests that come on it.
type node struct {
	log      *slog.Logger
	client   nodev1.LinkServiceClient
	name     string
	key      string
	revision string
	notify   func() error
}

func newNode(w io.Writer, client nodev1.LinkServiceClient, name, key, revision string, notify func() error) *node {
	return &node{
		log: slog.New(slog.NewJSONHandler(w, nil)), client: client, name: name, key: key, revision: revision,
		notify: notify,
	}
}

// stopError is a failure that ends the node rather than its stream.
type stopError struct {
	err error
}

func (e *stopError) Error() string { return e.err.Error() }

// run opens the stream again each time it ends, until ctx ends, the gateway refuses the key, or the node fails.
func (n *node) run(ctx context.Context) error {
	ctx = metadata.AppendToOutgoingContext(ctx, "duq-node-name", n.name, "authorization", "Bearer "+n.key)
	for {
		err := n.connect(ctx)
		var stop *stopError
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.As(err, &stop):
			return stop.err
		case status.Code(err) == codes.Unauthenticated:
			return errRefused
		}
		n.log.Warn("disconnected", "error", err)
	}
}

// connect opens one stream, waiting while the gateway is unreachable, and serves it until it ends.
func (n *node) connect(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := n.client.Connect(ctx, grpc.WaitForReady(true))
	if err != nil {
		return err
	}
	for {
		frame, err := stream.Recv()
		if err != nil {
			return err
		}
		switch f := frame.GetFrame().(type) {
		case *nodev1.ConnectResponse_Welcome:
			if err := n.ready(); err != nil {
				return &stopError{err}
			}
		case *nodev1.ConnectResponse_Info:
			if err := n.answer(stream, f.Info); err != nil {
				return err
			}
		default:
			return &stopError{fmt.Errorf("unexpected frame from the gateway: %v", frame)}
		}
	}
}

// ready writes the ready line; the first time, it first notifies the service manager when it asks for that.
func (n *node) ready() error {
	if n.notify != nil {
		if err := n.notify(); err != nil {
			return err
		}
		n.notify = nil
	}
	n.log.Info("ready", "name", n.name)
	return nil
}

// answer answers one information request with the node's name and build revision.
func (n *node) answer(stream grpc.BidiStreamingClient[nodev1.ConnectRequest, nodev1.ConnectResponse], info *nodev1.InfoCall) error {
	n.log.Info("info request", "request_id", info.GetRequestId())
	result := &nodev1.InfoResult{
		RequestId: info.GetRequestId(),
		Result:    &nodev1.InfoResult_Response{Response: &nodev1.InfoResponse{Name: n.name, Version: n.revision}},
	}
	return stream.Send(&nodev1.ConnectRequest{Frame: &nodev1.ConnectRequest_InfoResult{InfoResult: result}})
}

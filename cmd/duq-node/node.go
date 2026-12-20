package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"regexp"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/duq-ecosystem/duq/internal/environment"
	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

var nodeName = regexp.MustCompile(nodes.NamePattern)

type config struct {
	Name     string `env:"DUQ_NODE_NAME,required,notEmpty"`
	CoreAddr string `env:"DUQ_NODE_CORE_ADDR,required,notEmpty"`
	Key      string `env:"DUQ_NODE_KEY,required,notEmpty"`
}

// node reads the configuration from the environment and runs the node on its stream to the core until ctx ends,
// logging to the standard output.
func (p program) node(ctx context.Context) (err error) {
	var cfg config
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	if !nodeName.MatchString(cfg.Name) {
		return fmt.Errorf("DUQ_NODE_NAME: must match %s", nodes.NamePattern)
	}
	if _, err := hex.DecodeString(cfg.Key); len(cfg.Key) != nodes.KeyDigits || err != nil {
		return fmt.Errorf("DUQ_NODE_KEY: must be %d hexadecimal digits", nodes.KeyDigits)
	}
	log := slog.New(slog.NewJSONHandler(p.out, nil))
	conn, err := grpc.NewClient(cfg.CoreAddr,
		append([]grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}, p.dial...)...)
	if err != nil {
		return fmt.Errorf("DUQ_NODE_CORE_ADDR: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	l := &link{program: p, log: log, client: nodev1.NewLinkServiceClient(conn), cfg: cfg}
	l.notifySocket, l.notify = p.env("NOTIFY_SOCKET")
	retries := 0
	for {
		accepted, err := l.serve(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if status.Code(err) == codes.Unauthenticated {
			return errRefused
		}
		if errors.Is(err, errNotify) {
			return err
		}
		log.Info("disconnected", "error", err)
		if accepted {
			retries = 0
		}
		if !pause(ctx, retries) {
			return nil
		}
		retries++
	}
}

// pause waits before the next stream as gRPC's connection backoff of backoff.DefaultConfig waits after retries
// failed attempts: BaseDelay grown by Multiplier for each retry up to MaxDelay, spread by Jitter. It reports false
// when ctx ended first.
func pause(ctx context.Context, retries int) bool {
	cfg := backoff.DefaultConfig
	delay := float64(cfg.BaseDelay)
	for range retries {
		delay = min(delay*cfg.Multiplier, float64(cfg.MaxDelay))
	}
	delay *= 1 + cfg.Jitter*(rand.Float64()*2-1) //nolint:gosec // G404: the spread of a pause needs no secret randomness.
	timer := time.NewTimer(time.Duration(delay)) //nolint:forbidigo // the pause of node-link D-4: gRPC's backoff between streams.
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// errRefused is the end of a stream whose name or key the core does not accept.
var errRefused = errors.New("the core refused the node's key")

// errUnknownFrame ends a stream on which the core sent a frame of no kind the node knows.
var errUnknownFrame = errors.New("a frame of no known kind")

// errNotify marks a failure to send the readiness datagram, which ends the node.
var errNotify = errors.New("readiness notification")

// link is the node's link to the core over the streams it opens one after another. While notify, the readiness
// datagram is still to be sent to notifySocket, as the service manager asks.
type link struct {
	program
	log          *slog.Logger
	client       nodev1.LinkServiceClient
	cfg          config
	notifySocket string
	notify       bool
}

// serve opens one stream to the core and serves it until it ends, and returns whether the core accepted it and the
// reason of its end. On the first welcome while notify it sends the readiness datagram.
func (l *link) serve(ctx context.Context) (bool, error) {
	stream, err := l.client.Connect(
		metadata.AppendToOutgoingContext(ctx, "duq-node-name", l.cfg.Name, "authorization", "Bearer "+l.cfg.Key),
		grpc.WaitForReady(true))
	if err != nil {
		return false, err
	}
	accepted := false
	for {
		frame, err := stream.Recv()
		if err != nil {
			return accepted, err
		}
		switch {
		case frame.GetWelcome() != nil:
			if l.notify {
				if err := notifyReady(ctx, l.notifySocket); err != nil {
					return accepted, fmt.Errorf("%w: %w", errNotify, err)
				}
				l.notify = false
			}
			accepted = true
			l.log.Info("ready", "name", l.cfg.Name)
		case frame.GetInfo() != nil:
			if err := l.answerInfo(stream, frame.GetInfo().GetRequestId()); err != nil {
				return accepted, err
			}
		case frame.GetEngineSwitch() != nil:
			if err := l.answerSwitch(ctx, stream, frame.GetEngineSwitch()); err != nil {
				return accepted, err
			}
		default:
			return accepted, errUnknownFrame
		}
	}
}

// answerInfo answers the information request requestID with the node's name and build revision.
func (l *link) answerInfo(stream nodev1.LinkService_ConnectClient, requestID string) error {
	l.log.Info("info request", "request_id", requestID)
	return stream.Send(&nodev1.ConnectRequest{Frame: &nodev1.ConnectRequest_InfoResult{InfoResult: &nodev1.InfoResult{
		RequestId: requestID,
		Result:    &nodev1.InfoResult_Response{Response: &nodev1.InfoResponse{Name: l.cfg.Name, Version: l.revision}},
	}}})
}

// answerSwitch switches the engine of the node's installation as call asks and answers with the text of the switch's
// error, empty when the engine is switched.
func (l *link) answerSwitch(ctx context.Context, stream nodev1.LinkService_ConnectClient, call *nodev1.EngineSwitchCall) error {
	l.log.Info("engine switch request", "request_id", call.GetRequestId(), "engine", call.GetEngine())
	result := &nodev1.EngineSwitchResult{RequestId: call.GetRequestId()}
	if err := l.switchEngine(ctx, call.GetEngine()); err != nil {
		result.Error = err.Error()
	}
	return stream.Send(&nodev1.ConnectRequest{Frame: &nodev1.ConnectRequest_EngineSwitchResult{EngineSwitchResult: result}})
}

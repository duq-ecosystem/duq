package mcp

import (
	"context"
	"errors"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// listTools is the key of the stream of the changes of the server's lists, which is of no URI.
const listTools = ""

// errNotAcknowledged is the failure of a server that ended a stream without acknowledging it.
var errNotAcknowledged = errors.New("the server did not acknowledge the subscription")

// stream is a subscriptions/listen stream of a session, which the SDK opens and tells no one the end of. The mu of
// the session guards it.
type stream struct {
	// settled is closed at the first of the acknowledgement of the server and the end of the stream.
	settled      chan struct{}
	acknowledged bool
	// failed and err are what the stream ended as.
	failed connectors.Failure
	err    error
}

// settle closes settled, once.
func (t *stream) settle() {
	select {
	case <-t.settled:
	default:
		close(t.settled)
	}
}

// options returns the options of the SDK's client that hears the server for the session, and nil for no session.
func (s *session) options() *sdk.ClientOptions {
	if s == nil {
		return nil
	}
	return &sdk.ClientOptions{
		ToolListChangedHandler:     func(context.Context, *sdk.ToolListChangedRequest) { s.say() },
		ResourceListChangedHandler: func(context.Context, *sdk.ResourceListChangedRequest) { s.sayResources() },
		ResourceUpdatedHandler: func(_ context.Context, req *sdk.ResourceUpdatedNotificationRequest) {
			s.notifyResource(req.Session.InitializeResult(), req.Params.URI)
		},
	}
}

// stream returns the stream of the key, a new one when the session has none.
func (s *session) stream(key string) *stream {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.streams[key]
	if !ok {
		t = &stream{settled: make(chan struct{})}
		s.streams[key] = t
	}
	return t
}

// settleLists waits, within ctx, for the list-changed stream of a 2026-07-28 session to settle, and reports whether
// tool and resource list changes are heard.
func (s *session) settleLists(ctx context.Context, srv connectors.Server, init *sdk.InitializeResult) (tools, resources bool) {
	tools = hears(srv, init)
	resources = hearsResourcesList(srv, init)
	if init != nil && init.ProtocolVersion >= listChangedRevision && (tools || resources) {
		t := s.stream(listTools)
		select {
		case <-t.settled:
		case <-ctx.Done():
			return false, false
		}
		s.mu.Lock()
		ack := t.acknowledged
		s.mu.Unlock()
		tools = tools && ack
		resources = resources && ack
	}
	return tools, resources
}

// listen subscribes to updates of uri over a stream of its own, and waits, within the client's timeout, until the
// server acknowledges it; the failure is what the stream ended as before that.
func (s *session) listen(ctx context.Context, uri string) (connectors.Failure, error) {
	ctx, cancel := context.WithTimeout(ctx, s.client.Timeout)
	defer cancel()
	t := s.stream(uri)
	if err := s.session.Subscribe(ctx, &sdk.SubscribeParams{URI: uri}); err != nil {
		return connectors.Failure{}, err
	}
	select {
	case <-t.settled:
	case <-ctx.Done():
		return connectors.Failure{Cause: ctx.Err()}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t.acknowledged {
		return connectors.Failure{}, nil
	}
	return t.failed, t.err
}

// streaming is the SDK's sending middleware that sees each stream of the session end. The end of one the server had
// acknowledged, which Duq did not ask for, ends the session: nothing is heard over it any more, and the next session
// opens every stream again.
func (s *session) streaming(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		params, ok := req.GetParams().(*sdk.SubscriptionsListenParams)
		if !ok || params == nil {
			return next(ctx, method, req)
		}
		key := listTools
		if of := params.Notifications.ResourceSubscriptions; len(of) > 0 {
			key = of[0]
		}
		t := s.stream(key)
		noted, said := noting(ctx)
		res, err := next(noted, method, req)
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.streams, key)
		t.failed, t.err = said.ended(err)
		if !t.failed.Occurred() && t.err == nil {
			t.failed.Cause = errNotAcknowledged
		}
		if t.failed.Refused || t.acknowledged && ctx.Err() == nil {
			s.end()
		}
		t.settle()
		return res, err
	}
}

// acknowledging is the SDK's receiving middleware that hears the server acknowledge the streams of the session.
func (s *session) acknowledging(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		if params, ok := req.GetParams().(*sdk.SubscriptionsAcknowledgedParams); ok && params != nil {
			keys := slices.Clone(params.Notifications.ResourceSubscriptions)
			if params.Notifications.ToolsListChanged || params.Notifications.ResourcesListChanged {
				keys = append(keys, listTools)
			}
			s.acknowledge(keys)
		}
		return next(ctx, method, req)
	}
}

// acknowledge notes that the server acknowledged the streams of the keys.
func (s *session) acknowledge(keys []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range keys {
		if t, ok := s.streams[key]; ok {
			t.acknowledged = true
			t.settle()
		}
	}
}

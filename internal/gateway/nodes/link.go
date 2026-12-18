package nodes

import (
	"errors"
	"fmt"
	"io"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

var errDisconnected = errors.New("node disconnected")

// call is one information request handed to the node; result receives the node's result, or is closed when the
// stream ends first.
type call struct {
	requestID string
	request   *nodev1.InfoRequest
	result    chan *nodev1.InfoResult
}

// link is one accepted stream of a node.
type link struct {
	stream   grpc.BidiStreamingServer[nodev1.ConnectRequest, nodev1.ConnectResponse]
	calls    chan call
	replaced chan struct{}
	ended    chan struct{}
	done     chan struct{}

	mu      sync.Mutex
	waiting map[string][]chan *nodev1.InfoResult
}

func newLink(stream grpc.BidiStreamingServer[nodev1.ConnectRequest, nodev1.ConnectResponse]) *link {
	return &link{
		stream:   stream,
		calls:    make(chan call),
		replaced: make(chan struct{}),
		ended:    make(chan struct{}),
		done:     make(chan struct{}),
		waiting:  map[string][]chan *nodev1.InfoResult{},
	}
}

// respond hands one bus request to the node and returns the node's result.
func (l *link) respond(requestID string, payload []byte) ([]byte, error) {
	c := call{requestID: requestID, request: &nodev1.InfoRequest{}, result: make(chan *nodev1.InfoResult, 1)}
	if err := proto.Unmarshal(payload, c.request); err != nil {
		return nil, fmt.Errorf("cannot decode %s: %w", c.request.ProtoReflect().Descriptor().FullName(), err)
	}
	select {
	case l.calls <- c:
	case <-l.ended:
		return nil, errDisconnected
	}
	result, ok := <-c.result
	if !ok {
		return nil, errDisconnected
	}
	if response := result.GetResponse(); response != nil {
		return proto.Marshal(response)
	}
	return nil, errors.New(result.GetError())
}

// serve sends the welcome and then the calls to the node, and hands the node's results to their calls, until the
// stream ends or is replaced.
func (l *link) serve() error {
	if err := l.stream.Send(&nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Welcome{Welcome: &nodev1.Welcome{}}}); err != nil {
		return err
	}
	received := make(chan error, 1)
	go func() { received <- l.receive() }()
	for {
		select {
		case c := <-l.calls:
			l.wait(c)
			info := &nodev1.InfoCall{RequestId: c.requestID, Request: c.request}
			if err := l.stream.Send(&nodev1.ConnectResponse{Frame: &nodev1.ConnectResponse_Info{Info: info}}); err != nil {
				return err
			}
		case err := <-received:
			return err
		case <-l.replaced:
			return status.Error(codes.Aborted, "a newer stream of the node replaced this one")
		}
	}
}

// receive hands each result of the node to the call it answers until the node ends its side of the stream.
func (l *link) receive() error {
	for {
		frame, err := l.stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := l.deliver(frame.GetInfoResult()); err != nil {
			return err
		}
	}
}

func (l *link) wait(c call) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waiting[c.requestID] = append(l.waiting[c.requestID], c.result)
}

// deliver hands result to the oldest call waiting with its request identifier.
func (l *link) deliver(result *nodev1.InfoResult) error {
	if result.GetResult() == nil {
		return status.Error(codes.InvalidArgument, "a frame without an information result")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	waiting := l.waiting[result.GetRequestId()]
	if len(waiting) == 0 {
		return status.Errorf(codes.InvalidArgument, "a result of the request %q, which is not waiting", result.GetRequestId())
	}
	waiting[0] <- result
	if len(waiting) == 1 {
		delete(l.waiting, result.GetRequestId())
	} else {
		l.waiting[result.GetRequestId()] = waiting[1:]
	}
	return nil
}

// replace ends the stream in favour of a newer one.
func (l *link) replace() {
	close(l.replaced)
}

// close answers every waiting call with errDisconnected and refuses the calls that come later.
func (l *link) close() {
	close(l.ended)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, waiting := range l.waiting {
		for _, result := range waiting {
			close(result)
		}
	}
	clear(l.waiting)
}

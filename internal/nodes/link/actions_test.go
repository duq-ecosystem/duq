package link

import (
	"context"
	"errors"
	"testing"

	"github.com/jhump/grpctunnel"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/tunnel"
)

type fakeActionNode struct {
	nodev1.UnimplementedNodeServiceServer
	listResp *nodev1.ListDirResponse
	listErr  error
	execResp *nodev1.ExecCommandResponse
	execErr  error
}

func (f *fakeActionNode) Accepted(context.Context, *nodev1.AcceptedRequest) (*nodev1.AcceptedResponse, error) {
	return &nodev1.AcceptedResponse{}, nil
}

func (f *fakeActionNode) ListDir(_ context.Context, _ *nodev1.ListDirRequest) (*nodev1.ListDirResponse, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listResp, nil
}

func (f *fakeActionNode) ExecCommand(_ context.Context, _ *nodev1.ExecCommandRequest) (*nodev1.ExecCommandResponse, error) {
	if f.execErr != nil {
		return nil, f.execErr
	}
	return f.execResp, nil
}

func TestLinkDeviceActions(t *testing.T) {
	t.Parallel()

	c := newCore(t, nil)
	svc := &fakeActionNode{
		listResp: &nodev1.ListDirResponse{
			RootPath:  "/home/u",
			Truncated: true,
			Entries: []*nodev1.DirEntry{
				{Path: "/home/u/a.txt", Name: "a.txt", IsDir: false, Size: 10, ModTimeUnix: 123},
			},
		},
		execResp: &nodev1.ExecCommandResponse{
			ExitCode:  0,
			Stdout:    "ok\n",
			Stderr:    "note\n",
			Truncated: true,
		},
	}

	ctx, cancel := context.WithCancel(metadata.NewOutgoingContext(t.Context(), metadata.Pairs(
		tunnel.NameHeader, "alpha",
		tunnel.KeyHeader, tunnel.KeyScheme+alphaKey,
	)))
	rev := grpctunnel.NewReverseTunnelServer(c.stub)
	nodev1.RegisterNodeServiceServer(rev, svc)
	done := make(chan error, 1)
	go func() {
		_, err := rev.Serve(ctx)
		done <- err
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) && status.Code(err) != codes.Canceled {
			t.Errorf("rev.Serve: %v", err)
		}
	})

	for !c.link.Connected()["alpha"] {
		if t.Context().Err() != nil {
			t.Fatal("timeout waiting for alpha tunnel")
		}
	}

	alpha := nodestest.Name(t, "alpha")
	lr, err := c.link.ListDir(t.Context(), alpha, "", true, 50, "r1")
	if err != nil || lr.RootPath != "/home/u" || !lr.Truncated || len(lr.Entries) != 1 || lr.Entries[0].Name != "a.txt" {
		t.Fatalf("ListDir() = (%+v, %v)", lr, err)
	}
	er, err := c.link.ExecCommand(t.Context(), alpha, "echo ok", "/home/u", 10, "r2")
	if err != nil || er.ExitCode != 0 || er.Stdout != "ok\n" || er.Stderr != "note\n" || !er.Truncated {
		t.Fatalf("ExecCommand() = (%+v, %v)", er, err)
	}

	svc.listErr = status.Error(codes.FailedPrecondition, "missing")
	if _, err := c.link.ListDir(t.Context(), alpha, "/missing", false, 10, "r3"); err == nil {
		t.Fatal("ListDir(err) expected error")
	}
	svc.execErr = status.Error(codes.DeadlineExceeded, "timeout")
	if _, err := c.link.ExecCommand(t.Context(), alpha, "sleep 9", "", 1, "r4"); err == nil {
		t.Fatal("ExecCommand(err) expected error")
	}

	canceled, cancelNow := context.WithCancel(t.Context())
	cancelNow()
	if _, err := c.link.ListDir(canceled, alpha, "", false, 10, "r5"); !errors.Is(err, context.Canceled) {
		t.Fatalf("ListDir(canceled) = %v", err)
	}
	if _, err := c.link.ExecCommand(canceled, alpha, "echo", "", 10, "r6"); !errors.Is(err, context.Canceled) {
		t.Fatalf("ExecCommand(canceled) = %v", err)
	}
}

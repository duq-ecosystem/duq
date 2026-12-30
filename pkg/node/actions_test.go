package node_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/nodes/link"
	"github.com/duq-ecosystem/duq/internal/nodes/nodestest"
	"github.com/duq-ecosystem/duq/internal/secrets"
	"github.com/duq-ecosystem/duq/internal/secrets/secretstest"
	"github.com/duq-ecosystem/duq/pkg/node"
)

type fakeActionRunner struct {
	listRes node.ListDirResult
	listErr error
	execRes node.ExecResult
	execErr error
}

func (f *fakeActionRunner) ListDir(_ context.Context, _ string, _ bool, _ int32) (node.ListDirResult, error) {
	return f.listRes, f.listErr
}

func (f *fakeActionRunner) ExecCommand(_ context.Context, _, _ string, _ int32) (node.ExecResult, error) {
	return f.execRes, f.execErr
}

func startActionTestNode(t *testing.T, c *core, name string, key nodes.Key, actions node.ActionRunner) {
	t.Helper()
	ready := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	conn := dialCoreConn(t, c)
	go func() {
		done <- node.Run(ctx, conn, node.Node{
			Name:      node.FromNodesName(nodestest.Name(t, name)),
			Revision:  "test",
			Log:       slog.New(slog.DiscardHandler),
			TellReady: func(context.Context) error { ready <- struct{}{}; return nil },
			Actions:   actions,
		}, node.FromNodesKey(key))
	}()
	<-ready
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("node %s Run: %v", name, err)
		}
	})
}

// Pipeline: Core executes ListDir and ExecCommand over reverse tunnel
func TestPipelineCoreExecutesListDirAndExecCommandOverReverseTunnel(t *testing.T) {
	t.Parallel()

	keys := secretstest.New()
	key := mustKey(t, strings.Repeat("f6", 32))
	if err := keys.Put(t.Context(), secrets.Node("desktop"), key.Hash()); err != nil {
		t.Fatal(err)
	}

	runner := &fakeActionRunner{
		listRes: node.ListDirResult{
			RootPath:  "/home/u",
			Truncated: true,
			Entries: []node.DirEntry{
				{Path: "/home/u/Games", Name: "Games", IsDir: true, Size: 4096, ModTimeUnix: 1700000000},
			},
		},
		execRes: node.ExecResult{
			ExitCode:  0,
			Stdout:    "ok\n",
			Stderr:    "",
			Truncated: false,
		},
	}

	c := newIdleCore()
	l := link.New(keys, slog.New(slog.DiscardHandler))
	desc, impl := l.Service()
	c.serve(t, l.Authenticate, desc, impl)
	startActionTestNode(t, c, "desktop", key, runner)

	desktop := nodestest.Name(t, "desktop")
	listRes, err := l.ListDir(t.Context(), desktop, "", true, 100, "req-list")
	if err != nil {
		t.Fatalf("ListDir() error = %v", err)
	}
	if listRes.RootPath != "/home/u" || !listRes.Truncated || len(listRes.Entries) != 1 || listRes.Entries[0].Name != "Games" {
		t.Fatalf("ListDir() = %+v", listRes)
	}

	execRes, err := l.ExecCommand(t.Context(), desktop, "echo ok", "/home/u", 30, "req-exec")
	if err != nil {
		t.Fatalf("ExecCommand() error = %v", err)
	}
	if execRes.ExitCode != 0 || execRes.Stdout != "ok\n" || execRes.Truncated {
		t.Fatalf("ExecCommand() = %+v", execRes)
	}

	// Propagated remote error and canceled context.
	runner.listErr = errors.New("permission denied")
	if _, err := l.ListDir(t.Context(), desktop, "/root", false, 10, "req-err"); err == nil {
		t.Fatal("ListDir(error) expected error")
	}
	runner.execErr = context.DeadlineExceeded
	if _, err := l.ExecCommand(t.Context(), desktop, "sleep 9", "", 1, "req-timeout"); err == nil {
		t.Fatal("ExecCommand(timeout) expected error")
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := l.ListDir(canceled, desktop, "", false, 10, "req-cancel"); !errors.Is(err, context.Canceled) {
		t.Fatalf("ListDir(canceled) = %v, want context.Canceled", err)
	}
	if _, err := l.ExecCommand(canceled, desktop, "echo hi", "", 10, "req-cancel"); !errors.Is(err, context.Canceled) {
		t.Fatalf("ExecCommand(canceled) = %v, want context.Canceled", err)
	}
}

// Pipeline: Node rejects unconfigured actions and invalid exec arguments
func TestPipelineNodeRejectsUnconfiguredActionsAndInvalidExecArguments(t *testing.T) {
	t.Parallel()

	// Unconfigured ActionRunner returns codes.Unimplemented.
	nilSrv := grpc.NewServer()
	nodev1.RegisterNodeServiceServer(nilSrv, node.NewActionServiceForTest(nil, slog.New(slog.DiscardHandler)))
	c1 := newIdleCore()
	go func() {
		if err := nilSrv.Serve(c1.listener.Load()); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(nilSrv.Stop)
	nilClient := nodev1.NewNodeServiceClient(dialCoreConn(t, c1))
	if _, err := nilClient.ListDir(t.Context(), &nodev1.ListDirRequest{}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("ListDir(nil) code = %v, want Unimplemented", status.Code(err))
	}
	if _, err := nilClient.ExecCommand(t.Context(), &nodev1.ExecCommandRequest{Command: "echo"}); status.Code(err) != codes.Unimplemented {
		t.Fatalf("ExecCommand(nil) code = %v, want Unimplemented", status.Code(err))
	}

	// Configured runner checks empty command and error status mapping.
	runner := &fakeActionRunner{}
	srv := grpc.NewServer()
	nodev1.RegisterNodeServiceServer(srv, node.NewActionServiceForTest(runner, slog.New(slog.DiscardHandler)))
	c2 := newIdleCore()
	go func() {
		if err := srv.Serve(c2.listener.Load()); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()
	t.Cleanup(srv.Stop)
	client := nodev1.NewNodeServiceClient(dialCoreConn(t, c2))
	if _, err := client.ExecCommand(t.Context(), &nodev1.ExecCommandRequest{Command: ""}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("ExecCommand(empty) code = %v, want InvalidArgument", status.Code(err))
	}
	runner.execErr = context.Canceled
	if _, err := client.ExecCommand(t.Context(), &nodev1.ExecCommandRequest{Command: "echo"}); status.Code(err) != codes.Canceled {
		t.Fatalf("ExecCommand(canceled) code = %v, want Canceled", status.Code(err))
	}
	runner.execErr = errors.New("bad workdir")
	if _, err := client.ExecCommand(t.Context(), &nodev1.ExecCommandRequest{Command: "echo"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("ExecCommand(failed) code = %v, want FailedPrecondition", status.Code(err))
	}
	if _, err := node.ServeListDir(t.Context(), nil, runner, &nodev1.ListDirRequest{Path: "/tmp"}); err != nil {
		t.Fatalf("ServeListDir(nil log) = %v", err)
	}
}

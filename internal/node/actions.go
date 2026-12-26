package node

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

// ActionRunner performs directory listings and shell command execution without exposing os or os/exec to internal/node (A-3).
type ActionRunner interface {
	ListDir(ctx context.Context, path string, recursive bool, maxEntries int32) (nodes.ListDirResult, error)
	ExecCommand(ctx context.Context, command, workdir string, timeoutSeconds int32) (nodes.ExecResult, error)
}

// ListDir returns bounded directory entries for req.Path (or the user's home directory when empty).
func (s *service) ListDir(ctx context.Context, req *nodev1.ListDirRequest) (*nodev1.ListDirResponse, error) {
	if s.node.Actions == nil {
		return nil, status.Error(codes.Unimplemented, "device actions are not enabled on this node")
	}
	s.node.Log.Info("list dir request",
		"request_id", req.GetRequestId(),
		"path", req.GetPath(),
		"recursive", req.GetRecursive(),
		"max_entries", req.GetMaxEntries(),
	)
	res, err := s.node.Actions.ListDir(ctx, req.GetPath(), req.GetRecursive(), req.GetMaxEntries())
	if err != nil {
		return nil, status.Errorf(codes.FailedPrecondition, "list dir %q: %v", req.GetPath(), err)
	}
	entries := make([]*nodev1.DirEntry, 0, len(res.Entries))
	for _, e := range res.Entries {
		entries = append(entries, &nodev1.DirEntry{
			Path:        e.Path,
			Name:        e.Name,
			IsDir:       e.IsDir,
			Size:        e.Size,
			ModTimeUnix: e.ModTimeUnix,
		})
	}
	return &nodev1.ListDirResponse{
		RootPath:  res.RootPath,
		Entries:   entries,
		Truncated: res.Truncated,
	}, nil
}

// ExecCommand runs req.Command through the node's ActionRunner and returns its exit code and bounded output.
func (s *service) ExecCommand(ctx context.Context, req *nodev1.ExecCommandRequest) (*nodev1.ExecCommandResponse, error) {
	if s.node.Actions == nil {
		return nil, status.Error(codes.Unimplemented, "device actions are not enabled on this node")
	}
	if req.GetCommand() == "" {
		return nil, status.Error(codes.InvalidArgument, "command is required")
	}
	s.node.Log.Info("exec command request",
		"request_id", req.GetRequestId(),
		"workdir", req.GetWorkdir(),
		"timeout_seconds", req.GetTimeoutSeconds(),
	)
	res, err := s.node.Actions.ExecCommand(ctx, req.GetCommand(), req.GetWorkdir(), req.GetTimeoutSeconds())
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, status.Errorf(codes.DeadlineExceeded, "exec command: %v", err)
		}
		if errors.Is(err, context.Canceled) {
			return nil, status.Errorf(codes.Canceled, "exec command: %v", err)
		}
		return nil, status.Errorf(codes.FailedPrecondition, "exec command: %v", err)
	}
	return &nodev1.ExecCommandResponse{
		ExitCode:  res.ExitCode,
		Stdout:    res.Stdout,
		Stderr:    res.Stderr,
		Truncated: res.Truncated,
	}, nil
}

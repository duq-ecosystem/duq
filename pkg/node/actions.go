package node

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
)

// DirEntry describes one file or directory entry on a paired node.
type DirEntry struct {
	Path        string
	Name        string
	IsDir       bool
	Size        int64
	ModTimeUnix int64
}

// ListDirResult reports the resolved root directory and bounded entries listed on a paired node.
type ListDirResult struct {
	RootPath  string
	Entries   []DirEntry
	Truncated bool
}

// ExecResult reports the exit code and bounded stdout/stderr from a shell command on a paired node.
type ExecResult struct {
	ExitCode  int32
	Stdout    string
	Stderr    string
	Truncated bool
}

// DirLister lists directory entries without exposing os to pkg/node or internal/nest/daemon (A-3).
type DirLister interface {
	ListDir(ctx context.Context, path string, recursive bool, maxEntries int32) (ListDirResult, error)
}

// ActionRunner performs directory listings and shell command execution without exposing os or os/exec to pkg/node (A-3).
type ActionRunner interface {
	DirLister
	ExecCommand(ctx context.Context, command, workdir string, timeoutSeconds int32) (ExecResult, error)
}

// ListDir returns bounded directory entries for req.Path (or the user's home directory when empty).
func (s *service) ListDir(ctx context.Context, req *nodev1.ListDirRequest) (*nodev1.ListDirResponse, error) {
	return ServeListDir(ctx, s.node.Log, s.node.Actions, req)
}

// ServeListDir serves bounded directory listings against lister for NodeService and NestService.
func ServeListDir(ctx context.Context, log *slog.Logger, lister DirLister, req *nodev1.ListDirRequest) (*nodev1.ListDirResponse, error) {
	if lister == nil {
		return nil, status.Error(codes.Unimplemented, "device actions are not enabled on this node")
	}
	loggerOrDiscard(log).Info("list dir request",
		"request_id", req.GetRequestId(),
		"path", req.GetPath(),
		"recursive", req.GetRecursive(),
		"max_entries", req.GetMaxEntries(),
	)
	res, err := lister.ListDir(ctx, req.GetPath(), req.GetRecursive(), req.GetMaxEntries())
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

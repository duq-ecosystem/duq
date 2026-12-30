package link

import (
	"context"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

var _ nodes.DeviceActions = (*Link)(nil)

// ListDir lists entries in path (or the node user's home directory when empty) on the connected node name.
func (l *Link) ListDir(ctx context.Context, name nodes.Name, path string, recursive bool, maxEntries int32, requestID string) (nodes.ListDirResult, error) {
	if isNestEndpoint(name) {
		return l.listNestDir(ctx, path, recursive, maxEntries, requestID)
	}
	client, err := l.client(ctx, name)
	if err != nil {
		return nodes.ListDirResult{}, err
	}
	resp, err := client.ListDir(ctx, &nodev1.ListDirRequest{
		RequestId:  requestID,
		Path:       path,
		Recursive:  recursive,
		MaxEntries: maxEntries,
	})
	if err != nil {
		return nodes.ListDirResult{}, answered(ctx, err)
	}
	entries := make([]nodes.DirEntry, 0, len(resp.GetEntries()))
	for _, e := range resp.GetEntries() {
		entries = append(entries, nodes.DirEntry{
			Path:        e.GetPath(),
			Name:        e.GetName(),
			IsDir:       e.GetIsDir(),
			Size:        e.GetSize(),
			ModTimeUnix: e.GetModTimeUnix(),
		})
	}
	return nodes.ListDirResult{
		RootPath:  resp.GetRootPath(),
		Entries:   entries,
		Truncated: resp.GetTruncated(),
	}, nil
}

// ExecCommand executes command on the connected node name and returns its exit code and bounded stdout/stderr.
func (l *Link) ExecCommand(ctx context.Context, name nodes.Name, command, workdir string, timeoutSeconds int32, requestID string) (nodes.ExecResult, error) {
	client, err := l.client(ctx, name)
	if err != nil {
		return nodes.ExecResult{}, err
	}
	resp, err := client.ExecCommand(ctx, &nodev1.ExecCommandRequest{
		RequestId:      requestID,
		Command:        command,
		Workdir:        workdir,
		TimeoutSeconds: timeoutSeconds,
	})
	if err != nil {
		return nodes.ExecResult{}, answered(ctx, err)
	}
	return nodes.ExecResult{
		ExitCode:  resp.GetExitCode(),
		Stdout:    resp.GetStdout(),
		Stderr:    resp.GetStderr(),
		Truncated: resp.GetTruncated(),
	}, nil
}

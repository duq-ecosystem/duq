// Package local provides local filesystem, device action, and SPKI-pinned TLS helpers for pkg/node composition roots.
package local

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/keepalive"

	"github.com/duq-ecosystem/duq/internal/node/host"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
	"github.com/duq-ecosystem/duq/pkg/node"
)

const (
	nodeKeepaliveTime    = 15 * time.Second
	nodeKeepaliveTimeout = 5 * time.Second
)

// ClientCredentials returns gRPC TLS credentials that verify the core's SPKI SHA-256 pin without system CAs.
func ClientCredentials(tlsPin string) (credentials.TransportCredentials, error) {
	return tunneltls.ClientCredentials(tlsPin)
}

// KeepaliveParams returns the HTTP/2 PING keepalive client parameters used by DialOptions so idle streams
// stay alive across desktop Wi-Fi NAT and mobile 5G/LTE CGNAT timeouts.
func KeepaliveParams() keepalive.ClientParameters {
	return keepalive.ClientParameters{
		Time:                nodeKeepaliveTime,
		Timeout:             nodeKeepaliveTimeout,
		PermitWithoutStream: true,
	}
}

// DialOptions returns the standard gRPC transport, flow-control, message-size, and HTTP/2 PING keepalive
// options for dialing the core's node link across desktop Wi-Fi and mobile 5G/LTE CGNAT networks.
func DialOptions(creds credentials.TransportCredentials) []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithTransportCredentials(creds),
		grpc.WithInitialWindowSize(16 << 20),
		grpc.WithInitialConnWindowSize(32 << 20),
		grpc.WithReadBufferSize(1 << 20),
		grpc.WithWriteBufferSize(1 << 20),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(8<<20),
			grpc.MaxCallSendMsgSize(8<<20),
		),
		grpc.WithKeepaliveParams(KeepaliveParams()),
	}
}

type scopedFiles struct {
	root  string
	inner host.LocalFiles
}

// NewFiles returns a node.FileStore backed by host.LocalFiles, resolving relative paths under root when non-empty.
func NewFiles(root string) node.FileStore {
	return scopedFiles{root: cleanRoot(root)}
}

func cleanRoot(root string) string {
	trimmed := strings.TrimSpace(root)
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

func resolveScopedPath(root, raw string, allowEmpty bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if !allowEmpty {
			return "", fmt.Errorf("path %q must not be empty", raw)
		}
		return root, nil
	}
	if filepath.IsAbs(trimmed) || root == "" {
		return filepath.Clean(trimmed), nil
	}
	joined := filepath.Clean(filepath.Join(root, trimmed))
	rel, err := filepath.Rel(root, joined)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q escapes root %q", raw, root)
	}
	return joined, nil
}

func (f scopedFiles) resolve(path string) (string, error) {
	return resolveScopedPath(f.root, path, false)
}

func (f scopedFiles) OpenRead(path string) (io.ReadCloser, int64, uint32, error) {
	target, err := f.resolve(path)
	if err != nil {
		return nil, 0, 0, err
	}
	return f.inner.OpenRead(target)
}

func (f scopedFiles) StatPartial(path string) (int64, bool, error) {
	target, err := f.resolve(path)
	if err != nil {
		return 0, false, err
	}
	return f.inner.StatPartial(target)
}

func (f scopedFiles) OpenWrite(path string, mode uint32, overwrite bool, offset int64) (node.AtomicWriter, error) {
	target, err := f.resolve(path)
	if err != nil {
		return nil, err
	}
	w, err := f.inner.OpenWrite(target, mode, overwrite, offset)
	if err != nil {
		return nil, err
	}
	return w, nil
}

type localActions struct {
	root  string
	inner host.LocalActions
}

// NewActions returns a node.ActionRunner backed by host.LocalActions, resolving empty and relative paths and workdirs under root when non-empty.
func NewActions(root string) node.ActionRunner {
	return localActions{root: cleanRoot(root)}
}

func (a localActions) ListDir(_ context.Context, path string, recursive bool, maxEntries int32) (node.ListDirResult, error) {
	target, err := resolveScopedPath(a.root, path, true)
	if err != nil {
		return node.ListDirResult{}, err
	}
	res, err := a.inner.ListDir(target, recursive, maxEntries)
	if err != nil {
		return node.ListDirResult{}, err
	}
	entries := make([]node.DirEntry, 0, len(res.Entries))
	for _, e := range res.Entries {
		entries = append(entries, node.DirEntry{
			Path:        e.Path,
			Name:        e.Name,
			IsDir:       e.IsDir,
			Size:        e.Size,
			ModTimeUnix: e.ModTimeUnix,
		})
	}
	return node.ListDirResult{
		RootPath:  res.RootPath,
		Entries:   entries,
		Truncated: res.Truncated,
	}, nil
}

func (a localActions) ExecCommand(ctx context.Context, command, workdir string, timeoutSeconds int32) (node.ExecResult, error) {
	dir, err := resolveScopedPath(a.root, workdir, true)
	if err != nil {
		return node.ExecResult{}, err
	}
	res, err := a.inner.ExecCommand(ctx, command, dir, timeoutSeconds)
	if err != nil {
		return node.ExecResult{}, err
	}
	return node.ExecResult{
		ExitCode:  res.ExitCode,
		Stdout:    res.Stdout,
		Stderr:    res.Stderr,
		Truncated: res.Truncated,
	}, nil
}

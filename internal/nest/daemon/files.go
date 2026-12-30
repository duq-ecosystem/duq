package daemon

import (
	"context"

	"google.golang.org/grpc"

	nodev1 "github.com/duq-ecosystem/duq/internal/gen/duq/node/v1"
	"github.com/duq-ecosystem/duq/pkg/node"
)

// FileStore provides streaming local file I/O for NestService without exposing os to internal/nest/daemon (A-3).
type FileStore = node.FileStore

// DirLister provides bounded directory listings for NestService without exposing os to internal/nest/daemon (A-3).
type DirLister = node.DirLister

func (s *service) StatPartial(_ context.Context, req *nodev1.StatPartialRequest) (*nodev1.StatPartialResponse, error) {
	return node.ServeStatPartial(s.cfg.Files, req)
}

func (s *service) ReadFile(req *nodev1.ReadFileRequest, stream grpc.ServerStreamingServer[nodev1.FileChunk]) error {
	return node.ServeReadFile(s.cfg.Log, s.cfg.Files, req, stream)
}

func (s *service) WriteFile(stream grpc.ClientStreamingServer[nodev1.WriteFileRequest, nodev1.WriteFileResponse]) error {
	return node.ServeWriteFile(s.cfg.Log, s.cfg.Files, stream)
}

func (s *service) ListDir(ctx context.Context, req *nodev1.ListDirRequest) (*nodev1.ListDirResponse, error) {
	return node.ServeListDir(ctx, s.cfg.Log, s.cfg.DirLister, req)
}

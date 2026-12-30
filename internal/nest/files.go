package nest

import (
	"context"
	"errors"
)

// ErrDigestMismatch indicates that streamed file bytes did not match the expected SHA-256 digest.
var ErrDigestMismatch = errors.New("sha256 mismatch")

// FileChunk carries one streamed chunk of a file read from the nest; the final chunk sets EOF and SHA256.
type FileChunk struct {
	Data      []byte
	TotalSize int64
	Mode      uint32
	SHA256    string
	EOF       bool
}

// FileReader reads streamed chunks of a file from the nest.
type FileReader interface {
	Recv() (FileChunk, error)
	Close() error
}

// WriteOpen describes the target path and resume offset of a streaming WriteFile operation on the nest.
type WriteOpen struct {
	RequestID string
	Path      string
	Mode      uint32
	Overwrite bool
	Offset    int64
}

// WriteChunk carries one streamed chunk of a file to WriteFile; the final chunk sets EOF and SHA256.
type WriteChunk struct {
	Data   []byte
	SHA256 string
	EOF    bool
}

// WriteResult reports the committed byte count and verified SHA-256 digest of a completed WriteFile stream.
type WriteResult struct {
	BytesWritten int64
	SHA256       string
}

// FileWriter streams chunks of a file to the nest and commits or closes the stream.
type FileWriter interface {
	Send(chunk WriteChunk) error
	CloseAndRecv() (WriteResult, error)
}

// DirEntry describes one file or directory returned by a nest directory listing.
type DirEntry struct {
	Path        string
	Name        string
	IsDir       bool
	Size        int64
	ModTimeUnix int64
}

// ListDirResult reports the resolved root directory and bounded entries returned by the nest.
type ListDirResult struct {
	RootPath  string
	Entries   []DirEntry
	Truncated bool
}

// Files is what the core asks of the connected nest's filesystem for streaming transfers and directory inspection.
type Files interface {
	StatPartial(ctx context.Context, requestID, path string) (bytesWritten int64, exists bool, err error)
	ReadFile(ctx context.Context, requestID, path string, offset int64) (FileReader, error)
	WriteFile(ctx context.Context, open WriteOpen) (FileWriter, error)
	ListDir(ctx context.Context, requestID, path string, recursive bool, maxEntries int32) (ListDirResult, error)
}

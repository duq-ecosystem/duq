// Package nodes is the port through which the core asks a node, on the server or on another device.
package nodes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"
)

// namePattern is the pattern of a node name.
var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ErrInvalidName is the error of a name outside the node name pattern.
var ErrInvalidName = errors.New("invalid node name")

// ErrInvalidID is the error of a node identifier outside canonical lowercase UUID form.
var ErrInvalidID = errors.New("invalid node id")

// NewID generates a random lowercase RFC 4122/9562 UUIDv4 string.
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// ParseID validates a canonical lowercase UUID string.
func ParseID(text string) (string, error) {
	if !idPattern.MatchString(text) {
		return "", ErrInvalidID
	}
	return text, nil
}

// Name is the name of a node. Only ParseName builds one.
type Name struct{ text string }

// ParseName returns the name text, or ErrInvalidName for a text outside the node name pattern.
func ParseName(text string) (Name, error) {
	if !namePattern.MatchString(text) {
		return Name{}, ErrInvalidName
	}
	return Name{text: text}, nil
}

// UnmarshalText reads the name by ParseName.
func (n *Name) UnmarshalText(text []byte) error {
	name, err := ParseName(string(text))
	*n = name
	return err
}

// String returns the text of the name.
func (n Name) String() string { return n.text }

// KeyDigits is the number of hexadecimal digits of a node's key.
const KeyDigits = 64

// ErrInvalidKey is the error of a text that is not KeyDigits hexadecimal digits.
var ErrInvalidKey = fmt.Errorf("the node's key is not %d hexadecimal digits", KeyDigits)

// Key is a node's key: KeyDigits hexadecimal digits. Only ParseKey builds one.
type Key struct{ text string }

// ParseKey returns the key text, or ErrInvalidKey for a text that is not KeyDigits hexadecimal digits.
func ParseKey(text string) (Key, error) {
	if _, err := hex.DecodeString(text); len(text) != KeyDigits || err != nil {
		return Key{}, ErrInvalidKey
	}
	return Key{text: text}, nil
}

// UnmarshalText reads the key by ParseKey.
func (k *Key) UnmarshalText(text []byte) error {
	key, err := ParseKey(string(text))
	*k = key
	return err
}

// Text returns the text of the key.
func (k Key) Text() string { return k.text }

// hidden is what a formatted string and a log record hold of a key.
const hidden = "[node key]"

// String is hidden, so that no formatted string holds the key's text: fmt prints it for %v, %s, %q, %x and %X, and
// vet refuses any other verb of a key but %#v.
func (k Key) String() string { return hidden }

// GoString is hidden, for %#v.
func (k Key) GoString() string { return hidden }

// LogValue is hidden, so that no log record holds the key's text.
func (k Key) LogValue() slog.Value { return slog.StringValue(hidden) }

// Hash is what the store of secrets keeps of the key: the SHA-256 of its text, as lowercase hexadecimal digits.
func (k Key) Hash() string {
	sum := sha256.Sum256([]byte(k.text))
	return hex.EncodeToString(sum[:])
}

// ErrDisconnected is the error of a request whose node went away before it answered.
var ErrDisconnected = &RemoteError{Cause: "node disconnected"}

// ErrNotConnected is the error of a name with no connected node.
var ErrNotConnected = errors.New("the node is not connected")

// RemoteError is the error a node answered with, or the end of its stream while a request waited.
type RemoteError struct{ Cause string }

func (e *RemoteError) Error() string { return e.Cause }

// Nodes is what the core asks of a node.
type Nodes interface {
	// Version asks the node name for the version it runs, under the request identifier requestID.
	Version(ctx context.Context, name Name, requestID string) (string, error)
}

// Record holds the persisted metadata and audio capabilities of a paired node.
type Record struct {
	ID          string
	Name        Name
	Title       string
	Description string
	AudioIn     bool
	AudioOut    bool
	WakeWord    bool
	Version     string
	PairedAt    time.Time
	LastSeenAt  time.Time
}

// Store persists paired node capabilities and last-seen timestamps.
type Store interface {
	Upsert(ctx context.Context, r Record) error
	SetMeta(ctx context.Context, name Name, id, title string, description *string) error
	Touch(ctx context.Context, name Name, at time.Time) error
	List(ctx context.Context) ([]Record, error)
	Delete(ctx context.Context, name Name) error
}

// Invite holds a one-time hashed installation token for a node.
type Invite struct {
	TokenHash   string
	ID          string
	Name        Name
	Title       string
	Description string
	ExpiresAt   time.Time
}

// InviteStore persists single-use node installation invites.
type InviteStore interface {
	PutInvite(ctx context.Context, inv Invite) error
	GetInvite(ctx context.Context, tokenHash string, now time.Time) (Invite, bool, error)
	ClaimInvite(ctx context.Context, tokenHash string, now time.Time) (Invite, bool, error)
}

// Control performs lifecycle operations against connected nodes.
type Control interface {
	Upgrade(ctx context.Context, name Name, requestID string) error
	Disconnect(name Name)
}

// TransferResult reports the outcome of a streaming file transfer between two connected nodes.
type TransferResult struct {
	BytesWritten int64
	SHA256       string
	Via          string
}

// TransferProgress describes the current byte count and transport path of an active file transfer.
type TransferProgress struct {
	BytesTransferred int64
	TotalBytes       int64
	Via              string
}

type transferProgressKey struct{}

// WithTransferProgress attaches an optional progress callback to ctx for FileTransfer implementations.
func WithTransferProgress(ctx context.Context, fn func(TransferProgress)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, transferProgressKey{}, fn)
}

// ReportTransferProgress invokes any progress callback attached to ctx.
func ReportTransferProgress(ctx context.Context, p TransferProgress) {
	if fn, ok := ctx.Value(transferProgressKey{}).(func(TransferProgress)); ok && fn != nil {
		fn(p)
	}
}

// FileTransfer streams files directly between connected nodes without buffering the file in memory.
type FileTransfer interface {
	Transfer(ctx context.Context, src Name, srcPath string, dst Name, dstPath string, overwrite bool, requestID string) (TransferResult, error)
}

// TransferRecord persists a background file or directory transfer so active jobs survive core restarts.
type TransferRecord struct {
	ID         string
	SourceNode Name
	SourcePath string
	DestNode   Name
	DestPath   string
	Overwrite  bool
	Recursive  bool
	State      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// TransferStore persists background transfer jobs and their lifecycle state.
type TransferStore interface {
	SaveTransfer(ctx context.Context, r TransferRecord) error
	UpdateTransferState(ctx context.Context, id, state string, updatedAt time.Time) error
	ListRunningTransfers(ctx context.Context) ([]TransferRecord, error)
}

// DirEntry describes one file or directory returned by a node directory listing.
type DirEntry struct {
	Path        string
	Name        string
	IsDir       bool
	Size        int64
	ModTimeUnix int64
}

// ListDirResult reports the resolved root directory and bounded entries returned by a node.
type ListDirResult struct {
	RootPath  string
	Entries   []DirEntry
	Truncated bool
}

// ExecResult reports the exit code and bounded stdout/stderr of a command executed on a node.
type ExecResult struct {
	ExitCode  int32
	Stdout    string
	Stderr    string
	Truncated bool
}

// DeviceActions performs direct directory inspection and shell command execution on connected nodes.
type DeviceActions interface {
	ListDir(ctx context.Context, name Name, path string, recursive bool, maxEntries int32, requestID string) (ListDirResult, error)
	ExecCommand(ctx context.Context, name Name, command, workdir string, timeoutSeconds int32, requestID string) (ExecResult, error)
}

// Status describes a paired or currently connected node for management APIs and tools.
type Status struct {
	ID          string
	Name        string
	Title       string
	Description string
	Connected   bool
	Voice       bool
	Version     string
	Upgradable  bool
}

// AndroidApkURL is the signed edge APK download location for the separate duq-android repository.
const AndroidApkURL = "https://github.com/duq-ecosystem/duq-android/releases/download/edge/duq-node.apk"

// AndroidRevisionPrefix marks node revisions managed by Android APK releases rather than desktop binaries.
const AndroidRevisionPrefix = "android-"

// InviteOffer holds the generated one-line install commands for a new or reinstalled node.
type InviteOffer struct {
	ID                    string
	Name                  string
	Title                 string
	Description           string
	InstallCommand        string
	WindowsInstallCommand string
	AndroidInstallURL     string
	AndroidPairURL        string
	ExpiresAt             time.Time
}

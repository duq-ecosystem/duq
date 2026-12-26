// Package nodemobile exposes a mobile-friendly adapter over internal/node, internal/node/host, internal/nodes,
// and internal/tunnel/tls for gomobile composition roots.
package nodemobile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/nodes"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
)

const (
	// AndroidRevisionPrefix marks node revisions managed by Android APK releases rather than desktop binaries.
	AndroidRevisionPrefix = "android-"
	maxClaimBytes         = 16 << 10
)

var inviteURLPattern = regexp.MustCompile(`https?://[^\s"'<>]+/node-install/([A-Za-z0-9_-]+)`)

// InviteTarget holds the parsed core origin URL and one-time invite token.
type InviteTarget struct {
	Origin string
	Token  string
}

// ClaimedNode holds the credentials and metadata returned by claiming a one-time node invite.
type ClaimedNode struct {
	ID           string
	Name         string
	Title        string
	CoreAddr     string
	Key          string
	TLSPin       string
	ClientOrigin string
}

// HudUpdate describes a live connection, mute, audio level, and voice turn snapshot for the mobile UI.
type HudUpdate struct {
	Node          string
	Title         string
	Connected     bool
	Muted         bool
	Phase         string
	MicLevel      float32
	UserText      string
	AssistantText string
	StatusText    string
}

// AudioBridge connects native mobile audio capture, playback, and 20 ms Opus framing to node.Voice.
type AudioBridge interface {
	ReadPCM(buf []byte) (int, error)
	WritePCM(pcm []byte) error
	FlushPlayback() error
	EncodeOpus(pcm []byte) ([]byte, error)
	DecodeOpus(opus []byte) ([]byte, error)
}

// StatusListener receives live HUD state updates from the running node session.
type StatusListener interface {
	OnHud(snap HudUpdate)
}

// Config configures a mobile node session.
type Config struct {
	Name      string
	Title     string
	Revision  string
	FilesRoot string
	Log       *slog.Logger
}

// Session manages a running mobile node reverse tunnel and optional voice stream.
type Session struct {
	cancel context.CancelFunc
	ctrl   *node.VoiceController
	done   chan error
}

// ClientCredentials returns gRPC TLS credentials that verify the core's SPKI SHA-256 pin without system CAs.
func ClientCredentials(tlsPin string) (credentials.TransportCredentials, error) {
	return tunneltls.ClientCredentials(tlsPin)
}

// ParseInvite extracts a core origin URL and invite token from a duq://pair deep-link, invite URL, or install snippet.
func ParseInvite(raw string) (InviteTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return InviteTarget{}, errors.New("invite input is empty")
	}
	if strings.HasPrefix(trimmed, "duq://") {
		return parsePairDeepLink(trimmed)
	}
	m := inviteURLPattern.FindStringSubmatch(trimmed)
	if len(m) != 2 {
		return InviteTarget{}, errors.New("invalid node invite link")
	}
	u, err := url.Parse(m[0])
	if err != nil || u.Scheme == "" || u.Host == "" {
		return InviteTarget{}, errors.New("invalid node invite URL")
	}
	return InviteTarget{
		Origin: u.Scheme + "://" + u.Host,
		Token:  m[1],
	}, nil
}

func parsePairDeepLink(raw string) (InviteTarget, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return InviteTarget{}, fmt.Errorf("parse deep-link: %w", err)
	}
	if u.Scheme != "duq" || u.Host != "pair" {
		return InviteTarget{}, errors.New("unsupported deep-link")
	}
	q := u.Query()
	origin := strings.TrimRight(strings.TrimSpace(q.Get("origin")), "/")
	token := strings.TrimSpace(q.Get("token"))
	parsedOrigin, err := url.Parse(origin)
	if err != nil || (parsedOrigin.Scheme != "http" && parsedOrigin.Scheme != "https") || parsedOrigin.Host == "" {
		return InviteTarget{}, errors.New("invalid invite origin")
	}
	if token == "" || strings.ContainsAny(token, "/?#") {
		return InviteTarget{}, errors.New("invalid invite token")
	}
	return InviteTarget{
		Origin: parsedOrigin.Scheme + "://" + parsedOrigin.Host,
		Token:  token,
	}, nil
}

// Claim redeems a single-use node invite via do(req) and parses the returned node configuration.
func Claim(ctx context.Context, do func(*http.Request) (*http.Response, error), origin, token string) (ClaimedNode, error) {
	if do == nil {
		return ClaimedNode{}, errors.New("http request executor is required")
	}
	cleanOrigin := strings.TrimRight(strings.TrimSpace(origin), "/")
	cleanToken := strings.TrimSpace(token)
	if cleanOrigin == "" || cleanToken == "" {
		return ClaimedNode{}, errors.New("origin and token are required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cleanOrigin+"/node-install/"+url.PathEscape(cleanToken)+"/claim", http.NoBody)
	if err != nil {
		return ClaimedNode{}, err
	}
	resp, err := do(req)
	if err != nil {
		return ClaimedNode{}, err
	}
	defer func() { _ = resp.Body.Close() }() //nolint:errcheck // response body already read before close.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxClaimBytes))
	if err != nil {
		return ClaimedNode{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return ClaimedNode{}, fmt.Errorf("claim failed: status %d", resp.StatusCode)
	}
	return parseClaimPayload(string(body))
}

func parseClaimPayload(raw string) (ClaimedNode, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(normalized, "\n"), "\n")
	if len(lines) < 4 {
		return ClaimedNode{}, errors.New("incomplete claim payload")
	}
	name, err := nodes.ParseName(strings.TrimSpace(lines[0]))
	if err != nil {
		return ClaimedNode{}, err
	}
	coreAddr := strings.TrimSpace(lines[1])
	if coreAddr == "" {
		return ClaimedNode{}, errors.New("missing core address in claim payload")
	}
	key, err := nodes.ParseKey(strings.TrimSpace(lines[2]))
	if err != nil {
		return ClaimedNode{}, err
	}
	pin := strings.TrimSpace(lines[3])
	if pin == "" {
		return ClaimedNode{}, errors.New("missing TLS pin in claim payload")
	}
	return ClaimedNode{
		Name:         name.String(),
		CoreAddr:     coreAddr,
		Key:          key.Text(),
		TLSPin:       pin,
		Title:        lineAt(lines, 4),
		ClientOrigin: lineAt(lines, 5),
		ID:           lineAt(lines, 6),
	}, nil
}

func lineAt(lines []string, idx int) string {
	if idx < len(lines) {
		return strings.TrimSpace(lines[idx])
	}
	return ""
}

// Start launches a mobile node session over conn and returns its handle.
func Start(ctx context.Context, conn grpc.ClientConnInterface, cfg Config, rawKey string, audio AudioBridge, listener StatusListener) (*Session, error) {
	if conn == nil {
		return nil, errors.New("grpc connection is required")
	}
	name, err := nodes.ParseName(strings.TrimSpace(cfg.Name))
	if err != nil {
		return nil, err
	}
	key, err := nodes.ParseKey(strings.TrimSpace(rawKey))
	if err != nil {
		return nil, err
	}
	rev := strings.TrimSpace(cfg.Revision)
	if rev == "" {
		rev = "dev"
	}
	if !strings.HasPrefix(rev, AndroidRevisionPrefix) {
		rev = AndroidRevisionPrefix + rev
	}
	log := cfg.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	runCtx, cancel := context.WithCancel(ctx)
	ctrl := node.NewVoiceController()
	n := node.Node{
		Name:         name,
		Title:        strings.TrimSpace(cfg.Title),
		Revision:     rev,
		OS:           "android",
		Arch:         runtime.GOARCH,
		Log:          log,
		TellReady:    func(context.Context) error { return nil },
		VoiceControl: ctrl,
		Files:        NewFiles(cfg.FilesRoot),
		OnHud:        wrapHudListener(listener),
	}
	if audio != nil {
		n.Voice = &node.Voice{
			Recorder: bridgeRecorder{bridge: audio},
			Player:   bridgePlayer{bridge: audio},
			Codec:    bridgeCodec{bridge: audio},
		}
	}
	done := make(chan error, 1)
	go func() {
		done <- node.Run(runCtx, conn, n, key)
	}()
	return &Session{cancel: cancel, ctrl: ctrl, done: done}, nil
}

func wrapHudListener(listener StatusListener) func(node.HudSnapshot) {
	if listener == nil {
		return nil
	}
	return func(s node.HudSnapshot) {
		listener.OnHud(HudUpdate{
			Node:          s.Node,
			Title:         s.Title,
			Connected:     s.Connected,
			Muted:         s.Muted,
			Phase:         string(s.Phase),
			MicLevel:      s.MicLevel,
			UserText:      s.UserText,
			AssistantText: s.AssistantText,
			StatusText:    s.StatusText,
		})
	}
}

// Stop cancels the session context and waits for node.Run to exit.
func (s *Session) Stop() error {
	if s == nil {
		return nil
	}
	s.cancel()
	return <-s.done
}

// Wait blocks until node.Run returns.
func (s *Session) Wait() error {
	if s == nil {
		return nil
	}
	return <-s.done
}

// TriggerListen opens an active mic listening window immediately (Push-to-Talk).
func (s *Session) TriggerListen() {
	if s != nil {
		s.ctrl.TriggerListen()
	}
}

// StopListen closes the active mic listening window.
func (s *Session) StopListen() {
	if s != nil {
		s.ctrl.StopListen()
	}
}

// SetMuted sets the local microphone mute state.
func (s *Session) SetMuted(muted bool) {
	if s != nil {
		s.ctrl.SetMuted(muted)
	}
}

// ToggleMute flips the local microphone mute state and returns the new value.
func (s *Session) ToggleMute() bool {
	if s == nil {
		return false
	}
	return s.ctrl.ToggleMute()
}

// Muted reports whether local microphone capture is muted.
func (s *Session) Muted() bool {
	return s != nil && s.ctrl.Muted()
}

type bridgeRecorder struct {
	bridge AudioBridge
}

func (r bridgeRecorder) Capture(ctx context.Context) (io.ReadCloser, error) {
	return &pcmReader{done: ctx.Done(), ctxErr: ctx.Err, bridge: r.bridge}, nil
}

type pcmReader struct {
	done   <-chan struct{}
	ctxErr func() error
	bridge AudioBridge
	mu     sync.Mutex
	closed bool
}

func (p *pcmReader) Read(buf []byte) (int, error) {
	select {
	case <-p.done:
		return 0, p.ctxErr()
	default:
	}
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return 0, io.EOF
	}
	return p.bridge.ReadPCM(buf)
}

func (p *pcmReader) Close() error {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	return nil
}

type bridgePlayer struct {
	bridge AudioBridge
}

func (p bridgePlayer) WritePCM(_ context.Context, pcm []byte) error {
	return p.bridge.WritePCM(pcm)
}

func (p bridgePlayer) Flush() error {
	return p.bridge.FlushPlayback()
}

func (p bridgePlayer) Close() error {
	return nil
}

type bridgeCodec struct {
	bridge AudioBridge
}

func (c bridgeCodec) Encode(pcm []byte) ([]byte, error) {
	return c.bridge.EncodeOpus(pcm)
}

func (c bridgeCodec) Decode(opus []byte) ([]byte, error) {
	return c.bridge.DecodeOpus(opus)
}

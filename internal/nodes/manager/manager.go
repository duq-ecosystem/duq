// Package manager implements the paired-node lifecycle use cases (listing, one-time invites, claiming, renaming,
// upgrading, and removal) and exposes them as built-in tools.
package manager

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

const inviteTTL = 15 * time.Minute

// Dependencies configures a Manager with its ports and core metadata.
type Dependencies struct {
	Store         nodes.Store
	Invites       nodes.InviteStore
	Transfers     nodes.TransferStore
	Keys          secrets.Store
	Control       nodes.Control
	Files         nodes.FileTransfer
	Actions       nodes.DeviceActions
	Connected     func() map[string]bool
	NestConnected func() bool
	OnConnect     func(func(name string)) func()
	TLSPin        func(context.Context) (string, error)
	WorkCtx       context.Context //nolint:containedctx // core run context outlives individual model tool steps.
	Notify        func(ctx context.Context, text string)
	StartProgress func(ctx context.Context, title string) (channel.ProgressHandle, error)
	Revision      string
	Arch          string
	ClientOrigin  string
	CoreAddr      string
	Now           func() time.Time
}

// Manager coordinates the full lifecycle of paired nodes.
type Manager struct {
	deps         Dependencies
	transfers    *transferTracker
	connectWatch *connectBroadcaster
	unsubConnect func()
}

// New returns a Manager backed by deps.
func New(deps Dependencies) *Manager {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Arch == "" {
		deps.Arch = "amd64"
	}
	if deps.WorkCtx == nil {
		deps.WorkCtx = context.Background()
	}
	cw := newConnectBroadcaster()
	var unsub func()
	if deps.OnConnect != nil {
		unsub = deps.OnConnect(func(string) {
			cw.notify()
		})
	}
	return &Manager{
		deps:         deps,
		transfers:    newTransferTracker(deps.WorkCtx),
		connectWatch: cw,
		unsubConnect: unsub,
	}
}

// List returns all paired and connected nodes sorted online-first, voice-first, then by name.
func (m *Manager) List(ctx context.Context) ([]nodes.Status, error) {
	var live map[string]bool
	if m.deps.Connected != nil {
		live = m.deps.Connected()
	}
	byName := make(map[string]nodes.Status, len(live))
	if m.deps.Store != nil {
		records, err := m.deps.Store.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			st := m.statusFromRecord(r, live[r.Name.String()])
			byName[st.Name] = st
		}
	}
	for name, ok := range live {
		if ok {
			if _, exists := byName[name]; !exists {
				byName[name] = nodes.Status{Name: name, Connected: true}
			}
		}
	}
	out := make([]nodes.Status, 0, len(byName))
	for _, n := range byName {
		out = append(out, n)
	}
	slices.SortFunc(out, compareStatus)
	return out, nil
}

func (m *Manager) statusFromRecord(r nodes.Record, conn bool) nodes.Status {
	name := r.Name.String()
	return nodes.Status{
		ID:          r.ID,
		Name:        name,
		Title:       r.Title,
		Description: r.Description,
		Connected:   conn,
		Voice:       r.AudioIn || r.AudioOut,
		Version:     r.Version,
		Upgradable:  conn && r.Version != "" && !strings.HasPrefix(r.Version, nodes.AndroidRevisionPrefix) && m.deps.Revision != "" && r.Version != m.deps.Revision,
	}
}

func compareStatus(a, b nodes.Status) int {
	if a.Connected != b.Connected {
		if a.Connected {
			return -1
		}
		return 1
	}
	if a.Voice != b.Voice {
		if a.Voice {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.Name, b.Name)
}

// Invite creates a 15-minute single-use installation invite for a remote node.
func (m *Manager) Invite(ctx context.Context, rawName, rawTitle, rawDescription string) (nodes.InviteOffer, error) {
	if m.deps.Invites == nil {
		return nodes.InviteOffer{}, errors.New("node invites store is not configured")
	}
	title := strings.TrimSpace(rawTitle)
	desc := strings.TrimSpace(rawDescription)
	id, name, err := m.resolveInviteTarget(ctx, strings.TrimSpace(rawName), title)
	if err != nil {
		return nodes.InviteOffer{}, err
	}
	token, err := randomHex(16)
	if err != nil {
		return nodes.InviteOffer{}, err
	}
	exp := m.deps.Now().UTC().Add(inviteTTL)
	if err := m.deps.Invites.PutInvite(ctx, nodes.Invite{
		TokenHash:   HashToken(token),
		ID:          id,
		Name:        name,
		Title:       title,
		Description: desc,
		ExpiresAt:   exp,
	}); err != nil {
		return nodes.InviteOffer{}, err
	}
	origin := strings.TrimRight(m.deps.ClientOrigin, "/")
	return nodes.InviteOffer{
		ID:                    id,
		Name:                  name.String(),
		Title:                 title,
		Description:           desc,
		InstallCommand:        fmt.Sprintf("curl -fsSL %s/node-install/%s | sh", origin, token),
		WindowsInstallCommand: fmt.Sprintf("irm %s/node-install/%s/install.ps1 | iex", origin, token),
		AndroidInstallURL:     fmt.Sprintf("%s/node-install/%s/android", origin, token),
		AndroidPairURL:        fmt.Sprintf("duq://pair?origin=%s&token=%s", url.QueryEscape(origin), url.QueryEscape(token)),
		ExpiresAt:             exp,
	}, nil
}

func (m *Manager) resolveInviteTarget(ctx context.Context, rawRef, title string) (string, nodes.Name, error) {
	if rawRef != "" {
		return m.resolveExplicitInviteTarget(ctx, rawRef)
	}
	used := map[string]bool{"nest": true}
	if m.deps.Store != nil {
		records, err := m.deps.Store.List(ctx)
		if err != nil {
			return "", nodes.Name{}, err
		}
		for _, r := range records {
			used[r.Name.String()] = true
		}
	}
	name, err := deriveUniqueSlug(title, used)
	if err != nil {
		return "", nodes.Name{}, err
	}
	id, err := nodes.NewID()
	if err != nil {
		return "", nodes.Name{}, err
	}
	return id, name, nil
}

func (m *Manager) resolveExplicitInviteTarget(ctx context.Context, rawRef string) (string, nodes.Name, error) {
	if rawRef == "nest" {
		return "", nodes.Name{}, errors.New("nest is reserved for the server host daemon")
	}
	existing, ok, err := m.findRecord(ctx, rawRef)
	if err != nil {
		return "", nodes.Name{}, err
	}
	if ok {
		id := existing.ID
		if id == "" {
			id, err = nodes.NewID()
			if err != nil {
				return "", nodes.Name{}, err
			}
		}
		return id, existing.Name, nil
	}
	name, err := nodes.ParseName(rawRef)
	if err != nil {
		return "", nodes.Name{}, err
	}
	id, err := nodes.NewID()
	if err != nil {
		return "", nodes.Name{}, err
	}
	return id, name, nil
}

func (m *Manager) findRecord(ctx context.Context, ref string) (nodes.Record, bool, error) {
	if m.deps.Store == nil {
		return nodes.Record{}, false, nil
	}
	records, err := m.deps.Store.List(ctx)
	if err != nil {
		return nodes.Record{}, false, err
	}
	for _, r := range records {
		if r.ID == ref || r.Name.String() == ref {
			return r, true, nil
		}
	}
	return nodes.Record{}, false, nil
}

// ResolveName resolves a paired node slug or immutable UUID to its validated nodes.Name.
func (m *Manager) ResolveName(ctx context.Context, rawName string) (nodes.Name, error) {
	return m.resolveName(ctx, rawName)
}

func (m *Manager) resolveName(ctx context.Context, rawRef string) (nodes.Name, error) {
	ref := strings.TrimSpace(rawRef)
	if rec, ok, err := m.findRecord(ctx, ref); err != nil {
		return nodes.Name{}, err
	} else if ok {
		return rec.Name, nil
	}
	return nodes.ParseName(ref)
}

// ValidInvite reports whether rawToken names an unexpired invite without consuming it.
func (m *Manager) ValidInvite(ctx context.Context, rawToken string) (bool, error) {
	if m.deps.Invites == nil || rawToken == "" {
		return false, nil
	}
	_, ok, err := m.deps.Invites.GetInvite(ctx, HashToken(rawToken), m.deps.Now().UTC())
	return ok, err
}

// Claim atomically consumes rawToken, rotates the node key in secrets, persists title, and returns the 5-line claim payload.
func (m *Manager) Claim(ctx context.Context, rawToken string) (string, bool, error) {
	if m.deps.Invites == nil || m.deps.Keys == nil || m.deps.TLSPin == nil {
		return "", false, errors.New("node claim dependencies are not configured")
	}
	inv, ok, err := m.deps.Invites.ClaimInvite(ctx, HashToken(rawToken), m.deps.Now().UTC())
	if err != nil || !ok {
		return "", false, err
	}
	key, err := m.issueNodeKey(ctx, inv)
	if err != nil {
		return "", false, err
	}
	pin, err := m.deps.TLSPin(ctx)
	if err != nil {
		return "", false, err
	}
	if m.deps.Control != nil {
		m.deps.Control.Disconnect(inv.Name)
	}
	origin := strings.TrimRight(m.deps.ClientOrigin, "/")
	payload := strings.Join([]string{inv.Name.String(), m.deps.CoreAddr, key.Text(), pin, sanitizeLine(inv.Title), origin, inv.ID}, "\n") + "\n"
	return payload, true, nil
}

func (m *Manager) issueNodeKey(ctx context.Context, inv nodes.Invite) (nodes.Key, error) {
	rawKey, err := randomHex(nodes.KeyDigits / 2)
	if err != nil {
		return nodes.Key{}, err
	}
	key, err := nodes.ParseKey(rawKey)
	if err != nil {
		return nodes.Key{}, err
	}
	if err := m.deps.Keys.Put(ctx, secrets.Node(inv.Name.String()), key.Hash()); err != nil {
		return nodes.Key{}, err
	}
	if m.deps.Store != nil && (inv.ID != "" || inv.Title != "" || inv.Description != "") {
		var desc *string
		if inv.Description != "" {
			d := inv.Description
			desc = &d
		}
		if err := m.deps.Store.SetMeta(ctx, inv.Name, inv.ID, inv.Title, desc); err != nil {
			return nodes.Key{}, err
		}
	}
	return key, nil
}

// Rename updates the human-readable title and optional description for node rawName (slug or UUID) and returns its updated status.
func (m *Manager) Rename(ctx context.Context, rawName, rawTitle string, description *string) (nodes.Status, error) {
	name, err := m.resolveName(ctx, rawName)
	if err != nil {
		return nodes.Status{}, err
	}
	title := strings.TrimSpace(rawTitle)
	if m.deps.Store != nil {
		if err := m.deps.Store.SetMeta(ctx, name, "", title, description); err != nil {
			return nodes.Status{}, err
		}
	}
	list, err := m.List(ctx)
	if err != nil {
		return nodes.Status{}, err
	}
	for _, item := range list {
		if item.Name == name.String() {
			return item, nil
		}
	}
	var desc string
	if description != nil {
		desc = strings.TrimSpace(*description)
	}
	return nodes.Status{Name: name.String(), Title: title, Description: desc}, nil
}

// Upgrade triggers a remote binary upgrade on connected node rawName (slug or UUID) and returns the target core revision.
func (m *Manager) Upgrade(ctx context.Context, rawName, requestID string) (string, error) {
	name, err := m.resolveName(ctx, rawName)
	if err != nil {
		return "", err
	}
	if m.deps.Control == nil {
		return "", errors.New("node control is not configured")
	}
	if err := m.deps.Control.Upgrade(ctx, name, requestID); err != nil {
		return "", err
	}
	return m.deps.Revision, nil
}

// Remove revokes the node's secret key, deletes its database record, and disconnects active tunnels/streams.
func (m *Manager) Remove(ctx context.Context, rawName string) error {
	name, err := m.resolveName(ctx, rawName)
	if err != nil {
		return err
	}
	if m.deps.Keys != nil {
		if err := m.deps.Keys.Delete(ctx, secrets.Node(name.String())); err != nil {
			return err
		}
	}
	if m.deps.Store != nil {
		if err := m.deps.Store.Delete(ctx, name); err != nil {
			return err
		}
	}
	if m.deps.Control != nil {
		m.deps.Control.Disconnect(name)
	}
	return nil
}

// Transfer streams a file from srcRef:srcPath to dstRef:dstPath between two connected nodes.
func (m *Manager) Transfer(ctx context.Context, srcRef, srcPath, dstRef, dstPath string, overwrite bool, requestID string) (nodes.TransferResult, error) {
	srcName, dstName, err := m.validateTransfer(ctx, srcRef, srcPath, dstRef, dstPath)
	if err != nil {
		return nodes.TransferResult{}, err
	}
	return m.deps.Files.Transfer(ctx, srcName, srcPath, dstName, dstPath, overwrite, requestID)
}

func (m *Manager) validateTransfer(ctx context.Context, srcRef, srcPath, dstRef, dstPath string) (nodes.Name, nodes.Name, error) {
	if m.deps.Files == nil {
		return nodes.Name{}, nodes.Name{}, errors.New("node file transfer is not configured")
	}
	srcName, err := m.resolveName(ctx, srcRef)
	if err != nil {
		return nodes.Name{}, nodes.Name{}, fmt.Errorf("source node: %w", err)
	}
	dstName, err := m.resolveName(ctx, dstRef)
	if err != nil {
		return nodes.Name{}, nodes.Name{}, fmt.Errorf("destination node: %w", err)
	}
	if strings.TrimSpace(srcPath) == "" || strings.TrimSpace(dstPath) == "" {
		return nodes.Name{}, nodes.Name{}, errors.New("source_path and dest_path are required")
	}
	return srcName, dstName, nil
}

// ListDir lists entries inside path (or the node user's home directory when empty) on connected node ref.
func (m *Manager) ListDir(ctx context.Context, ref, path string, recursive bool, maxEntries int32, requestID string) (nodes.ListDirResult, error) {
	if m.deps.Actions == nil {
		return nodes.ListDirResult{}, errors.New("node device actions are not configured")
	}
	name, err := m.resolveName(ctx, ref)
	if err != nil {
		return nodes.ListDirResult{}, err
	}
	return m.deps.Actions.ListDir(ctx, name, path, recursive, maxEntries, requestID)
}

// ExecCommand executes a shell command on connected node ref with bounded timeout and output.
func (m *Manager) ExecCommand(ctx context.Context, ref, command, workdir string, timeoutSeconds int32, requestID string) (nodes.ExecResult, error) {
	if m.deps.Actions == nil {
		return nodes.ExecResult{}, errors.New("node device actions are not configured")
	}
	if strings.TrimSpace(command) == "" {
		return nodes.ExecResult{}, errors.New("command is required")
	}
	name, err := m.resolveName(ctx, ref)
	if err != nil {
		return nodes.ExecResult{}, err
	}
	return m.deps.Actions.ExecCommand(ctx, name, command, workdir, timeoutSeconds, requestID)
}

// HashToken returns the lowercase hex SHA-256 hash of a raw invite token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func sanitizeLine(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " "))
}

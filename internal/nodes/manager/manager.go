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
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/secrets"
)

const inviteTTL = 15 * time.Minute

// Dependencies configures a Manager with its ports and core metadata.
type Dependencies struct {
	Store        nodes.Store
	Invites      nodes.InviteStore
	Keys         secrets.Store
	Control      nodes.Control
	Connected    func() map[string]bool
	TLSPin       func(context.Context) (string, error)
	LocalNode    nodes.Name
	Revision     string
	Arch         string
	ClientOrigin string
	CoreAddr     string
	Now          func() time.Time
}

// Manager coordinates the full lifecycle of paired nodes.
type Manager struct {
	deps Dependencies
}

// New returns a Manager backed by deps.
func New(deps Dependencies) *Manager {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Arch == "" {
		deps.Arch = "amd64"
	}
	return &Manager{deps: deps}
}

// List returns all paired and connected nodes sorted online-first, voice-first, then by name.
func (m *Manager) List(ctx context.Context) ([]nodes.Status, error) {
	var live map[string]bool
	if m.deps.Connected != nil {
		live = m.deps.Connected()
	}
	localName := m.deps.LocalNode.String()
	byName := make(map[string]nodes.Status, len(live))
	if m.deps.Store != nil {
		records, err := m.deps.Store.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range records {
			st := m.statusFromRecord(r, live[r.Name.String()], localName)
			byName[st.Name] = st
		}
	}
	for name, ok := range live {
		if ok {
			if _, exists := byName[name]; !exists {
				byName[name] = nodes.Status{Name: name, Connected: true, Local: localName != "" && name == localName}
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

func (m *Manager) statusFromRecord(r nodes.Record, conn bool, localName string) nodes.Status {
	name := r.Name.String()
	local := localName != "" && name == localName
	return nodes.Status{
		Name:       name,
		Title:      r.Title,
		Connected:  conn,
		Voice:      r.AudioIn || r.AudioOut,
		Local:      local,
		Version:    r.Version,
		Upgradable: conn && !local && r.Version != "" && m.deps.Revision != "" && r.Version != m.deps.Revision,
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
func (m *Manager) Invite(ctx context.Context, rawName, rawTitle string) (nodes.InviteOffer, error) {
	if m.deps.Invites == nil {
		return nodes.InviteOffer{}, errors.New("node invites store is not configured")
	}
	title := strings.TrimSpace(rawTitle)
	name, err := m.resolveInviteName(ctx, strings.TrimSpace(rawName), title)
	if err != nil {
		return nodes.InviteOffer{}, err
	}
	if name == m.deps.LocalNode && m.deps.LocalNode.String() != "" {
		return nodes.InviteOffer{}, fmt.Errorf("cannot overwrite the server's own local node %q", name.String())
	}
	token, err := randomHex(16)
	if err != nil {
		return nodes.InviteOffer{}, err
	}
	exp := m.deps.Now().UTC().Add(inviteTTL)
	if err := m.deps.Invites.PutInvite(ctx, nodes.Invite{
		TokenHash: HashToken(token),
		Name:      name,
		Title:     title,
		ExpiresAt: exp,
	}); err != nil {
		return nodes.InviteOffer{}, err
	}
	origin := strings.TrimRight(m.deps.ClientOrigin, "/")
	return nodes.InviteOffer{
		Name:           name.String(),
		Title:          title,
		InstallCommand: fmt.Sprintf("curl -fsSL %s/node-install/%s | sh", origin, token),
		ExpiresAt:      exp,
	}, nil
}

func (m *Manager) resolveInviteName(ctx context.Context, rawName, title string) (nodes.Name, error) {
	if rawName != "" {
		return nodes.ParseName(rawName)
	}
	used := make(map[string]bool)
	if m.deps.LocalNode.String() != "" {
		used[m.deps.LocalNode.String()] = true
	}
	if m.deps.Store != nil {
		records, err := m.deps.Store.List(ctx)
		if err != nil {
			return nodes.Name{}, err
		}
		for _, r := range records {
			used[r.Name.String()] = true
		}
	}
	return deriveUniqueSlug(title, used)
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
	payload := strings.Join([]string{inv.Name.String(), m.deps.CoreAddr, key.Text(), pin, sanitizeLine(inv.Title)}, "\n") + "\n"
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
	if inv.Title != "" && m.deps.Store != nil {
		if err := m.deps.Store.SetTitle(ctx, inv.Name, inv.Title); err != nil {
			return nodes.Key{}, err
		}
	}
	return key, nil
}

// Rename updates the human-readable title for node rawName and returns its updated status.
func (m *Manager) Rename(ctx context.Context, rawName, rawTitle string) (nodes.Status, error) {
	name, err := nodes.ParseName(strings.TrimSpace(rawName))
	if err != nil {
		return nodes.Status{}, err
	}
	title := strings.TrimSpace(rawTitle)
	if m.deps.Store != nil {
		if err := m.deps.Store.SetTitle(ctx, name, title); err != nil {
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
	return nodes.Status{Name: name.String(), Title: title}, nil
}

// Upgrade triggers a remote binary upgrade on connected node rawName and returns the target core revision.
func (m *Manager) Upgrade(ctx context.Context, rawName, requestID string) (string, error) {
	name, err := nodes.ParseName(strings.TrimSpace(rawName))
	if err != nil {
		return "", err
	}
	if name == m.deps.LocalNode && m.deps.LocalNode.String() != "" {
		return "", errors.New("cannot remotely upgrade the server's own local node")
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
	name, err := nodes.ParseName(strings.TrimSpace(rawName))
	if err != nil {
		return err
	}
	if name == m.deps.LocalNode && m.deps.LocalNode.String() != "" {
		return fmt.Errorf("cannot remove the server's own local node %q", name.String())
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

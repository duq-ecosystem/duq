package identitytest

import (
	"context"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/identity"
)

var _ identity.Locations = (*Identity)(nil)

// GetLocation returns the stored location of userID in memory and whether one is set.
func (i *Identity) GetLocation(_ context.Context, userID string) (identity.Location, bool, error) {
	id := strings.TrimSpace(userID)
	if id == "" {
		return identity.Location{}, false, nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	loc, ok := i.locations[id]
	return loc, ok, nil
}

// SetLocation validates and stores loc for userID in memory when userID is a known user.
func (i *Identity) SetLocation(_ context.Context, userID string, loc identity.Location) error {
	norm, err := identity.NormalizeLocation(loc, time.Now().UTC())
	if err != nil {
		return err
	}
	id := strings.TrimSpace(userID)
	if id == "" {
		return identity.ErrInvalidLocation
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.knownUserLocked(id) {
		return nil
	}
	if i.locations == nil {
		i.locations = map[string]identity.Location{}
	}
	i.locations[id] = norm
	return nil
}

// ClearLocation removes any stored location of userID in memory.
func (i *Identity) ClearLocation(_ context.Context, userID string) error {
	id := strings.TrimSpace(userID)
	if id == "" {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	delete(i.locations, id)
	return nil
}

func (i *Identity) knownUserLocked(id string) bool {
	if id == ownerID && len(i.accounts) > 0 {
		return true
	}
	for idx := range i.others {
		if i.other(idx).ID == id {
			return true
		}
	}
	return false
}

package identitytest

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// ownerID is the identifier of the owner in memory.
const ownerID = "owner"

// Identity is the identity in memory: the owner, at most one, with its accounts, and the people a test has it know
// who are not the owner.
type Identity struct {
	mu       sync.Mutex
	accounts []identity.Account
	// others holds the account of each person who is not the owner; the person's identifier is the account's place.
	others      []identity.Account
	languages   map[string]string
	voiceprints map[string][]byte
	locations   map[string]identity.Location
	chats       map[chatKey]identity.ChatPolicy
}

var _ identity.Identity = (*Identity)(nil)

// New returns an identity in memory that knows nobody.
func New() *Identity {
	return &Identity{
		languages:   map[string]string{},
		voiceprints: map[string][]byte{},
		locations:   map[string]identity.Location{},
		chats:       map[chatKey]identity.ChatPolicy{},
	}
}

// Know makes the account that of a new person who is not the owner, and returns the person. No method of the port
// makes one: a test calls Know for what the port's type and its table allow.
func (i *Identity) Know(account identity.Account) identity.User {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.others = append(i.others, account)
	return i.other(len(i.others) - 1)
}

// other returns the person who is not the owner whose account is the n-th of the others.
func (i *Identity) other(n int) identity.User {
	id := "user-" + strconv.Itoa(n+1)
	return identity.User{ID: id, Language: i.lang(id), Voiceprint: i.vp(id)}
}

func (i *Identity) lang(id string) string {
	if i.languages == nil {
		return ""
	}
	return i.languages[id]
}

func (i *Identity) vp(id string) []byte {
	if len(i.voiceprints) == 0 {
		return nil
	}
	raw := i.voiceprints[id]
	if len(raw) == 0 {
		return nil
	}
	return slices.Clone(raw)
}

// Resolve returns the owner when the account is one of the owner's, and the person when it is one a test made known.
func (i *Identity) Resolve(_ context.Context, channel, externalID string) (identity.User, bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	same := func(a identity.Account) bool { return a.Channel == channel && a.ExternalID == externalID }
	if slices.ContainsFunc(i.accounts, same) {
		return identity.User{ID: ownerID, Owner: true, Language: i.lang(ownerID), Voiceprint: i.vp(ownerID)}, true, nil
	}
	if n := slices.IndexFunc(i.others, same); n >= 0 {
		return i.other(n), true, nil
	}
	return identity.User{}, false, nil
}

// Owner returns the owner, its accounts ordered by channel, and whether there is an owner.
func (i *Identity) Owner(context.Context) (identity.User, []identity.Account, bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if len(i.accounts) == 0 {
		return identity.User{}, nil, false, nil
	}
	accounts := slices.SortedFunc(slices.Values(i.accounts), func(a, b identity.Account) int {
		return strings.Compare(a.Channel, b.Channel)
	})
	return identity.User{ID: ownerID, Owner: true, Language: i.lang(ownerID), Voiceprint: i.vp(ownerID)}, accounts, true, nil
}

// PairOwner makes the account the owner's, creating the owner when there is none and replacing the owner's account of
// the same channel when there is one.
func (i *Identity) PairOwner(_ context.Context, account identity.Account) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.accounts = slices.DeleteFunc(i.accounts, func(a identity.Account) bool { return a.Channel == account.Channel })
	i.accounts = append(i.accounts, account)
	return nil
}

// SetLanguage sets the stored language tag of userID when trimmed language is non-empty.
func (i *Identity) SetLanguage(_ context.Context, userID, language string) error {
	lang := strings.TrimSpace(language)
	if lang == "" {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.languages == nil {
		i.languages = map[string]string{}
	}
	i.languages[userID] = lang
	return nil
}

// SetVoiceprint sets (or clears when empty) the stored speaker voiceprint of userID.
func (i *Identity) SetVoiceprint(_ context.Context, userID string, voiceprint []byte) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.voiceprints == nil {
		i.voiceprints = map[string][]byte{}
	}
	if len(voiceprint) == 0 {
		delete(i.voiceprints, userID)
		return nil
	}
	i.voiceprints[userID] = slices.Clone(voiceprint)
	return nil
}

package identitytest

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// ownerID is the identifier of the owner in memory, the one user it knows.
const ownerID = "owner"

// Identity is the identity in memory: at most one user, the owner, and its accounts.
type Identity struct {
	mu       sync.Mutex
	paired   bool
	accounts []identity.Account
}

var _ identity.Identity = (*Identity)(nil)

// New returns an identity in memory that knows nobody.
func New() *Identity {
	return &Identity{}
}

// Resolve returns the owner when the account is one of the owner's.
func (i *Identity) Resolve(_ context.Context, channel, externalID string) (identity.User, bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	for _, a := range i.accounts {
		if a.Channel == channel && a.ExternalID == externalID {
			return identity.User{ID: ownerID, Owner: true}, true, nil
		}
	}
	return identity.User{}, false, nil
}

// Owner returns the owner, its accounts ordered by channel, and whether there is an owner.
func (i *Identity) Owner(context.Context) (identity.User, []identity.Account, bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.paired {
		return identity.User{}, nil, false, nil
	}
	accounts := slices.SortedFunc(slices.Values(i.accounts), func(a, b identity.Account) int {
		return strings.Compare(a.Channel, b.Channel)
	})
	return identity.User{ID: ownerID, Owner: true}, accounts, true, nil
}

// PairOwner makes the account the owner's, creating the owner when there is none and replacing the owner's account of
// the same channel when there is one.
func (i *Identity) PairOwner(_ context.Context, account identity.Account) (identity.User, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.paired = true
	i.accounts = slices.DeleteFunc(i.accounts, func(a identity.Account) bool { return a.Channel == account.Channel })
	i.accounts = append(i.accounts, account)
	return identity.User{ID: ownerID, Owner: true}, nil
}

package identitytest

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/identity"
)

type chatKey struct {
	channel string
	address string
}

var _ identity.Allowlist = (*Identity)(nil)

// ResolveChat returns the stored policy for (channel, address) and whether one exists.
func (i *Identity) ResolveChat(_ context.Context, channel, address string) (identity.ChatPolicy, bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.chats == nil {
		return identity.ChatPolicy{}, false, nil
	}
	policy, ok := i.chats[chatKey{channel: channel, address: address}]
	if !ok {
		return identity.ChatPolicy{}, false, nil
	}
	return policy, true, nil
}

// PutChat validates and inserts or replaces the stored policy for (policy.Channel, policy.Address).
func (i *Identity) PutChat(_ context.Context, policy identity.ChatPolicy) error {
	if err := identity.ValidateChatPolicy(policy); err != nil {
		return err
	}
	if policy.UpdatedAt.IsZero() {
		policy.UpdatedAt = time.Now().UTC()
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.chats == nil {
		i.chats = map[chatKey]identity.ChatPolicy{}
	}
	i.chats[chatKey{channel: policy.Channel, address: policy.Address}] = policy
	return nil
}

// DeleteChat removes any stored policy for (channel, address).
func (i *Identity) DeleteChat(_ context.Context, channel, address string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	delete(i.chats, chatKey{channel: channel, address: address})
	return nil
}

// ListChats returns stored policies ordered by (Channel, Address), filtered to channel when non-empty.
func (i *Identity) ListChats(_ context.Context, channel string) ([]identity.ChatPolicy, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	out := make([]identity.ChatPolicy, 0, len(i.chats))
	for _, policy := range i.chats {
		if channel != "" && policy.Channel != channel {
			continue
		}
		out = append(out, policy)
	}
	slices.SortFunc(out, func(a, b identity.ChatPolicy) int {
		return cmp.Or(strings.Compare(a.Channel, b.Channel), strings.Compare(a.Address, b.Address))
	})
	return out, nil
}

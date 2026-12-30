package identity

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ChatKind classifies a conversation policy target.
type ChatKind string

const (
	// ChatKindDM is a private direct-message conversation.
	ChatKindDM ChatKind = "dm"
	// ChatKindGroup is a group or forum-topic conversation.
	ChatKindGroup ChatKind = "group"
)

// ChatStatus is the allowlist gate state of a chat.
type ChatStatus string

const (
	// ChatStatusAllowed permits Duq to process messages in the chat.
	ChatStatusAllowed ChatStatus = "allowed"
	// ChatStatusPending marks an unapproved DM awaiting an owner decision.
	ChatStatusPending ChatStatus = "pending"
	// ChatStatusBlocked silently drops messages from the chat.
	ChatStatusBlocked ChatStatus = "blocked"
)

// ErrInvalidChatPolicy reports a ChatPolicy missing required channel/address or carrying an invalid kind/status.
var ErrInvalidChatPolicy = errors.New("identity: invalid chat policy")

// ChatPolicy records the owner-governed entry and prompt policy of one chat address in a channel.
type ChatPolicy struct {
	Channel        string
	Address        string
	ParentAddress  string
	Kind           ChatKind
	Status         ChatStatus
	Title          string
	SenderID       string
	RequireMention bool
	Prompt         string
	PendingText    string
	UpdatedAt      time.Time
}

// Allowlist keeps owner-governed entry policies for group chats and non-owner DMs.
type Allowlist interface {
	// ResolveChat returns the stored policy for (channel, address) and whether one exists.
	ResolveChat(ctx context.Context, channel, address string) (ChatPolicy, bool, error)
	// PutChat inserts or replaces the stored policy for (policy.Channel, policy.Address).
	PutChat(ctx context.Context, policy ChatPolicy) error
	// DeleteChat removes any stored policy for (channel, address); deleting an absent row succeeds.
	DeleteChat(ctx context.Context, channel, address string) error
	// ListChats returns stored policies ordered by (channel, address), filtered to channel when channel is non-empty.
	ListChats(ctx context.Context, channel string) ([]ChatPolicy, error)
}

// ValidateChatPolicy checks that policy has non-blank channel and address and valid kind and status values.
func ValidateChatPolicy(policy ChatPolicy) error {
	if strings.TrimSpace(policy.Channel) == "" || strings.TrimSpace(policy.Address) == "" {
		return ErrInvalidChatPolicy
	}
	switch policy.Kind {
	case ChatKindDM, ChatKindGroup:
	default:
		return ErrInvalidChatPolicy
	}
	switch policy.Status {
	case ChatStatusAllowed, ChatStatusPending, ChatStatusBlocked:
		return nil
	default:
		return ErrInvalidChatPolicy
	}
}

// Package identity is the port of the people Duq knows: each is a user with an identifier of Duq's own, known in a
// channel by an account. A platform's identifier is the key of an account, never of a user. At most one user is the
// owner (A-1).
package identity

import "context"

// User is a person Duq knows.
type User struct {
	// ID is Duq's identifier of the person.
	ID string
	// Owner reports whether the person is the owner.
	Owner bool
	// Language is the person's stored IETF language tag; empty when unknown.
	Language string
	// Voiceprint is the person's stored encoded speaker embedding; empty when unenrolled.
	Voiceprint []byte
}

// Account is how a person is known in a channel.
type Account struct {
	// Channel is the name of the channel.
	Channel string
	// ExternalID is the platform's identifier of the person.
	ExternalID string
	// Address is where an answer to the person goes in the channel.
	Address string
}

// Identity keeps the users and their accounts.
type Identity interface {
	// Resolve returns the user of the account of the channel with the platform's identifier externalID, and whether
	// there is one. A user it returns may be a person who is not the owner: only User.Owner tells the owner.
	Resolve(ctx context.Context, channel, externalID string) (User, bool, error)
	// Owner returns the owner, its accounts ordered by channel, and whether there is an owner.
	Owner(ctx context.Context) (User, []Account, bool, error)
	// PairOwner makes the account the owner's, in one transaction: it creates the owner when there is none, and
	// replaces the owner's account of the same channel when there is one.
	PairOwner(ctx context.Context, account Account) error
	// SetLanguage sets the stored IETF language tag of userID when trimmed language is non-empty.
	SetLanguage(ctx context.Context, userID, language string) error
	// SetVoiceprint sets (or clears when empty) the stored speaker voiceprint of userID.
	SetVoiceprint(ctx context.Context, userID string, voiceprint []byte) error
}

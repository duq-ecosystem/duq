package channel

import "context"

// MembershipChange reports that Duq joined/was added to, changed admin status in, or left/was removed from a group chat.
type MembershipChange struct {
	// Joined is true when the bot is an active member/administrator of the group, false when it left or was kicked.
	Joined bool
	// IsAdmin reports whether the bot holds administrator privileges in the group when Joined is true.
	IsAdmin bool
	// AddedBy is the platform's identifier of the user who performed the membership change.
	AddedBy string
	// Title is the group chat's title at the time of the event.
	Title string
}

// GroupLeaver is an optional extension for channels where Duq can leave an unauthorized group chat (1 method, <= 5).
type GroupLeaver interface {
	LeaveChat(ctx context.Context, address string) error
}

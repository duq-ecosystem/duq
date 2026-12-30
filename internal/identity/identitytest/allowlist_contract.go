package identitytest

import (
	"errors"
	"testing"
	"time"

	"github.com/duq-ecosystem/duq/internal/identity"
)

// AllowlistContract runs the contract of identity.Allowlist against the store returned by newStore.
func AllowlistContract(t *testing.T, newStore func(*testing.T) identity.Allowlist) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, store identity.Allowlist)
	}{
		{name: "resolve_missing_returns_false", run: allowlistResolveMissing},
		{name: "put_and_upsert_round_trip", run: allowlistPutAndUpsert},
		{name: "put_rejects_invalid_policies", run: allowlistRejectsInvalid},
		{name: "list_orders_and_filters_by_channel", run: allowlistListAndFilter},
		{name: "delete_removes_and_is_idempotent", run: allowlistDeleteIdempotent},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			scenario.run(t, newStore(t))
		})
	}
}

func allowlistResolveMissing(t *testing.T, store identity.Allowlist) {
	t.Helper()
	got, ok, err := store.ResolveChat(t.Context(), "telegram", "-1001")
	if err != nil {
		t.Fatalf("ResolveChat(missing) = %v; want nil", err)
	}
	if ok || got != (identity.ChatPolicy{}) {
		t.Errorf("ResolveChat(missing) = %+v, %v; want zero, false", got, ok)
	}
}

func allowlistPutAndUpsert(t *testing.T, store identity.Allowlist) {
	t.Helper()
	initial := identity.ChatPolicy{
		Channel:        "telegram",
		Address:        "-1001/topic/9",
		ParentAddress:  "-1001",
		Kind:           identity.ChatKindGroup,
		Status:         identity.ChatStatusPending,
		Title:          "Initial Room",
		SenderID:       "77",
		RequireMention: true,
		Prompt:         "Keep answers brief",
		PendingText:    "hello there",
	}
	if err := store.PutChat(t.Context(), initial); err != nil {
		t.Fatalf("PutChat(initial) = %v; want nil", err)
	}
	got := mustResolveChat(t, store, initial.Channel, initial.Address)
	assertSamePolicy(t, got, initial)
	if got.UpdatedAt.IsZero() {
		t.Error("ResolveChat(initial).UpdatedAt is zero; want non-zero")
	}

	updatedAt := time.Date(2026, 6, 1, 12, 30, 0, 0, time.UTC)
	updated := identity.ChatPolicy{
		Channel:        "telegram",
		Address:        "-1001/topic/9",
		ParentAddress:  "-1002",
		Kind:           identity.ChatKindGroup,
		Status:         identity.ChatStatusAllowed,
		Title:          "Renamed Room",
		SenderID:       "88",
		RequireMention: false,
		Prompt:         "Be thorough",
		PendingText:    "",
		UpdatedAt:      updatedAt,
	}
	if err := store.PutChat(t.Context(), updated); err != nil {
		t.Fatalf("PutChat(updated) = %v; want nil", err)
	}
	got = mustResolveChat(t, store, updated.Channel, updated.Address)
	assertSamePolicy(t, got, updated)
	if !got.UpdatedAt.Equal(updatedAt) {
		t.Errorf("ResolveChat(updated).UpdatedAt = %v; want %v", got.UpdatedAt, updatedAt)
	}
}

func allowlistRejectsInvalid(t *testing.T, store identity.Allowlist) {
	t.Helper()
	cases := []struct {
		name   string
		policy identity.ChatPolicy
	}{
		{name: "empty_channel", policy: identity.ChatPolicy{Channel: "", Address: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed}},
		{name: "whitespace_channel", policy: identity.ChatPolicy{Channel: "   ", Address: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed}},
		{name: "empty_address", policy: identity.ChatPolicy{Channel: "telegram", Address: "", Kind: identity.ChatKindDM, Status: identity.ChatStatusPending}},
		{name: "whitespace_address", policy: identity.ChatPolicy{Channel: "telegram", Address: "\t ", Kind: identity.ChatKindDM, Status: identity.ChatStatusPending}},
		{name: "invalid_kind", policy: identity.ChatPolicy{Channel: "telegram", Address: "42", Kind: identity.ChatKind("channel"), Status: identity.ChatStatusAllowed}},
		{name: "invalid_status", policy: identity.ChatPolicy{Channel: "telegram", Address: "42", Kind: identity.ChatKindDM, Status: identity.ChatStatus("muted")}},
	}
	for _, tc := range cases {
		if err := store.PutChat(t.Context(), tc.policy); !errors.Is(err, identity.ErrInvalidChatPolicy) {
			t.Errorf("%s: PutChat(%+v) = %v; want ErrInvalidChatPolicy", tc.name, tc.policy, err)
		}
	}
	list, err := store.ListChats(t.Context(), "")
	if err != nil {
		t.Fatalf("ListChats() after invalid puts = %v; want nil", err)
	}
	if len(list) != 0 {
		t.Errorf("ListChats() after invalid puts = %+v; want empty", list)
	}
}

func allowlistListAndFilter(t *testing.T, store identity.Allowlist) {
	t.Helper()
	inputs := []identity.ChatPolicy{
		{Channel: "telegram", Address: "77", Kind: identity.ChatKindDM, Status: identity.ChatStatusPending, SenderID: "77"},
		{Channel: "discord", Address: "room-b", Kind: identity.ChatKindGroup, Status: identity.ChatStatusBlocked},
		{Channel: "telegram", Address: "-1001", Kind: identity.ChatKindGroup, Status: identity.ChatStatusAllowed, RequireMention: true},
		{Channel: "alpha", Address: "1", Kind: identity.ChatKindDM, Status: identity.ChatStatusAllowed},
	}
	for _, p := range inputs {
		if err := store.PutChat(t.Context(), p); err != nil {
			t.Fatalf("PutChat(%+v) = %v; want nil", p, err)
		}
	}

	all, err := store.ListChats(t.Context(), "")
	if err != nil {
		t.Fatalf("ListChats(\"\") = %v; want nil", err)
	}
	assertChatKeys(t, "ListChats(\"\")", all, [][2]string{
		{"alpha", "1"},
		{"discord", "room-b"},
		{"telegram", "-1001"},
		{"telegram", "77"},
	})

	tg, err := store.ListChats(t.Context(), "telegram")
	if err != nil {
		t.Fatalf("ListChats(\"telegram\") = %v; want nil", err)
	}
	assertChatKeys(t, "ListChats(\"telegram\")", tg, [][2]string{{"telegram", "-1001"}, {"telegram", "77"}})
}

func assertChatKeys(t *testing.T, label string, got []identity.ChatPolicy, want [][2]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len(%s) = %d; want %d (%+v)", label, len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Channel != w[0] || got[i].Address != w[1] {
			t.Errorf("%s[%d] = (%q, %q); want (%q, %q)", label, i, got[i].Channel, got[i].Address, w[0], w[1])
		}
	}
}

func allowlistDeleteIdempotent(t *testing.T, store identity.Allowlist) {
	t.Helper()
	policy := identity.ChatPolicy{
		Channel:        "telegram",
		Address:        "-1002",
		Kind:           identity.ChatKindGroup,
		Status:         identity.ChatStatusAllowed,
		RequireMention: true,
	}
	if err := store.PutChat(t.Context(), policy); err != nil {
		t.Fatalf("PutChat() = %v; want nil", err)
	}
	if err := store.DeleteChat(t.Context(), policy.Channel, policy.Address); err != nil {
		t.Fatalf("DeleteChat(existing) = %v; want nil", err)
	}
	if _, ok, err := store.ResolveChat(t.Context(), policy.Channel, policy.Address); err != nil || ok {
		t.Errorf("ResolveChat after DeleteChat = ok %v, %v; want false, nil", ok, err)
	}
	if err := store.DeleteChat(t.Context(), policy.Channel, policy.Address); err != nil {
		t.Errorf("DeleteChat(missing) = %v; want nil", err)
	}
}

func mustResolveChat(t *testing.T, store identity.Allowlist, channel, address string) identity.ChatPolicy {
	t.Helper()
	got, ok, err := store.ResolveChat(t.Context(), channel, address)
	if err != nil {
		t.Fatalf("ResolveChat(%q, %q) = %v; want nil", channel, address, err)
	}
	if !ok {
		t.Fatalf("ResolveChat(%q, %q) = false; want true", channel, address)
	}
	return got
}

func assertSamePolicy(t *testing.T, got, want identity.ChatPolicy) {
	t.Helper()
	if got.Channel != want.Channel ||
		got.Address != want.Address ||
		got.ParentAddress != want.ParentAddress ||
		got.Kind != want.Kind ||
		got.Status != want.Status ||
		got.Title != want.Title ||
		got.SenderID != want.SenderID ||
		got.RequireMention != want.RequireMention ||
		got.Prompt != want.Prompt ||
		got.PendingText != want.PendingText {
		t.Errorf("ChatPolicy = %+v; want %+v", got, want)
	}
}

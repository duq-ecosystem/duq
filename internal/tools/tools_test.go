package tools

import (
	"context"
	"errors"
	"testing"
)

func TestTheArgumentsOfACallThatNamesNoneAreAnEmptyObject(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ raw, want string }{
		{raw: "", want: `{}`},
		{raw: " \n", want: `{}`},
		{raw: `{"path":"a"}`, want: `{"path":"a"}`},
	} {
		if got := Arguments(c.raw); string(got) != c.want {
			t.Errorf("Arguments(%q) = %s; want %s", c.raw, got, c.want)
		}
	}
}

func TestGroupOfSplitsAtFirstUnderscore(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, want string
		ok         bool
	}{
		{"a_x", "a", true},
		{"my-srv_foo_bar", "my-srv", true},
		{"core", "", false},
		{"_leading", "", false},
		{"", "", false},
	} {
		got, ok := GroupOf(c.name)
		if got != c.want || ok != c.ok {
			t.Errorf("GroupOf(%q) = %q, %t; want %q, %t", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestFindChecksHeldBeforeReadAndReadsTargetGroupOnly(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	var readHeld, readUnread, readOther int
	groups := []Group{
		{
			Name: "held",
			Held: []Tool{{Name: "held_a"}},
			Read: func(context.Context) ([]Tool, string, error) { readHeld++; return nil, "", nil },
		},
		{
			Name: "unread",
			Read: func(context.Context) ([]Tool, string, error) {
				readUnread++
				return []Tool{{Name: "unread_x"}}, "", nil
			},
		},
		{
			Name: "other",
			Read: func(context.Context) ([]Tool, string, error) { readOther++; return nil, "", nil },
		},
		{
			Name: "down",
			Read: func(context.Context) ([]Tool, string, error) { return nil, "down refused", nil },
		},
		{
			Name: "broken",
			Read: func(context.Context) ([]Tool, string, error) { return nil, "", boom },
		},
	}

	if got, _, ok, err := Find(t.Context(), groups, "held_a"); err != nil || !ok || got.Name != "held_a" || readHeld != 0 {
		t.Errorf("Find(held_a) = %+v, %t, %v, readHeld=%d; want held_a without Read", got, ok, err, readHeld)
	}
	if _, _, ok, err := Find(t.Context(), groups, "held_missing"); err != nil || ok || readHeld != 0 {
		t.Errorf("Find(held_missing) = %t, %v, readHeld=%d; want false, nil, 0", ok, err, readHeld)
	}
	if got, _, ok, err := Find(t.Context(), groups, "unread_x"); err != nil || !ok || got.Name != "unread_x" || readUnread != 1 || readOther != 0 {
		t.Errorf("Find(unread_x) = %+v, %t, %v, readUnread=%d, readOther=%d", got, ok, err, readUnread, readOther)
	}
	if _, _, ok, err := Find(t.Context(), groups, "unread_missing"); err != nil || ok {
		t.Errorf("Find(unread_missing) = %t, %v; want false, nil", ok, err)
	}
	if _, refused, ok, err := Find(t.Context(), groups, "down_x"); err != nil || ok || refused != "down refused" {
		t.Errorf("Find(down_x) = %q, %t, %v; want refusal", refused, ok, err)
	}
	if _, _, _, err := Find(t.Context(), groups, "broken_x"); !errors.Is(err, boom) {
		t.Errorf("Find(broken_x) err = %v; want %v", err, boom)
	}
	if _, _, ok, err := Find(t.Context(), groups, "no_group"); err != nil || ok {
		t.Errorf("Find(no_group) = %t, %v; want false, nil", ok, err)
	}
	if _, _, ok, err := Find(t.Context(), groups, "nogroup"); err != nil || ok {
		t.Errorf("Find(nogroup) = %t, %v; want false, nil", ok, err)
	}
}

func TestCallIndexRoundTripsOnContext(t *testing.T) {
	t.Parallel()
	if idx, ok := CallIndex(t.Context()); ok || idx != 0 {
		t.Errorf("CallIndex(empty) = %d, %t; want 0, false", idx, ok)
	}
	ctx := WithCallIndex(t.Context(), 3)
	if idx, ok := CallIndex(ctx); !ok || idx != 3 {
		t.Errorf("CallIndex(WithCallIndex(3)) = %d, %t; want 3, true", idx, ok)
	}
}

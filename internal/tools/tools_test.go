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

func TestResultEqualComparesContentErrorAndBlobs(t *testing.T) {
	t.Parallel()
	base := Result{
		Content: "ok",
		IsError: false,
		Blobs:   []Blob{{Name: "a.png", MimeType: "image/png", Data: []byte("png")}},
	}
	if !(Result{Content: "ok"}).Equal(Result{Content: "ok", Blobs: []Blob{}}) {
		t.Error("Equal(nil blobs, empty blobs) = false; want true")
	}
	if !base.Equal(Result{
		Content: "ok",
		Blobs:   []Blob{{Name: "a.png", MimeType: "image/png", Data: []byte("png")}},
	}) {
		t.Error("Equal(matching blobs) = false; want true")
	}
	for _, diff := range []struct {
		name string
		val  Result
	}{
		{"Content", Result{Content: "other", Blobs: base.Blobs}},
		{"IsError", Result{Content: "ok", IsError: true, Blobs: base.Blobs}},
		{"Name", Result{Content: "ok", Blobs: []Blob{{Name: "b.png", MimeType: "image/png", Data: []byte("png")}}}},
		{"MimeType", Result{Content: "ok", Blobs: []Blob{{Name: "a.png", MimeType: "image/jpeg", Data: []byte("png")}}}},
		{"Data", Result{Content: "ok", Blobs: []Blob{{Name: "a.png", MimeType: "image/png", Data: []byte("jpg")}}}},
	} {
		if base.Equal(diff.val) {
			t.Errorf("Equal(%s mismatch) = true; want false", diff.name)
		}
	}
}

func TestBlobImageNoteAndMime(t *testing.T) {
	t.Parallel()
	if got, want := (Blob{MimeType: "image/jpeg", Data: []byte("abc")}).ImageNote(), "[image: image/jpeg, 3 bytes]"; got != want {
		t.Errorf("ImageNote(image/jpeg) = %q; want %q", got, want)
	}
	if got, want := (Blob{Data: []byte("ab")}).ImageNote(), "[image: application/octet-stream, 2 bytes]"; got != want {
		t.Errorf("ImageNote(empty mime) = %q; want %q", got, want)
	}
	for _, c := range []struct {
		mime string
		want string
		ok   bool
	}{
		{"image/jpeg", "image/jpeg", true},
		{"IMAGE/PNG; charset=binary", "image/png", true},
		{"image/gif", "image/gif", true},
		{"image/webp", "image/webp", true},
		{"application/pdf", "", false},
		{"audio/wav", "", false},
		{"", "", false},
	} {
		got, ok := (Blob{MimeType: c.mime}).ImageMime()
		if got != c.want || ok != c.ok {
			t.Errorf("ImageMime(%q) = %q, %t; want %q, %t", c.mime, got, ok, c.want, c.ok)
		}
	}
}

func TestResultJournalContent(t *testing.T) {
	t.Parallel()
	jpg := Blob{MimeType: "image/jpeg", Data: []byte("1234")}
	png := Blob{MimeType: "image/png", Data: []byte("12345")}
	for _, c := range []struct {
		name string
		res  Result
		want string
	}{
		{
			name: "no_blobs",
			res:  Result{Content: "done"},
			want: "done",
		},
		{
			name: "empty_content_with_blob",
			res:  Result{Blobs: []Blob{jpg}},
			want: "[image: image/jpeg, 4 bytes]",
		},
		{
			name: "unnoted_content_with_blob",
			res:  Result{Content: "captured", Blobs: []Blob{png}},
			want: "captured\n[image: image/png, 5 bytes]",
		},
		{
			name: "pre_noted_from_mcp",
			res:  Result{Content: "before\n[image: image/jpeg, 4 bytes]\nafter", Blobs: []Blob{jpg}},
			want: "before\n[image: image/jpeg, 4 bytes]\nafter",
		},
		{
			name: "two_identical_size_blobs_one_pre_noted",
			res:  Result{Content: "[image: image/jpeg, 4 bytes]", Blobs: []Blob{jpg, jpg}},
			want: "[image: image/jpeg, 4 bytes]\n[image: image/jpeg, 4 bytes]",
		},
		{
			name: "two_identical_size_blobs_unnoted",
			res:  Result{Content: "pair", Blobs: []Blob{jpg, jpg}},
			want: "pair\n[image: image/jpeg, 4 bytes]\n[image: image/jpeg, 4 bytes]",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := c.res.JournalContent(); got != c.want {
				t.Errorf("JournalContent() = %q; want %q", got, c.want)
			}
		})
	}
}

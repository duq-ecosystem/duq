package version

import (
	"reflect"
	"testing"
)

func TestTheNotesAfterTheLastGreetedVersionUpToTheCurrentAreGivenInOrder(t *testing.T) {
	t.Parallel()
	all := []Note{{"1.2.0.0", "c"}, {"1.0.0.0", "a"}, {"1.10.0.0", "e"}, {"1.1.0.0", "b"}, {"1.3.0.0", "d"}}
	for _, c := range []struct {
		name, current, last string
		want                []Note
	}{
		{"no version greeted", "1.2.0.0", "", []Note{{"1.2.0.0", "c"}}},
		{"the previous version greeted", "1.2.0.0", "1.1.0.0", []Note{{"1.2.0.0", "c"}}},
		{"two versions jumped over", "1.2.0.0", "1.0.0.0", []Note{{"1.1.0.0", "b"}, {"1.2.0.0", "c"}}},
		{"the current version greeted", "1.2.0.0", "1.2.0.0", []Note{{"1.2.0.0", "c"}}},
		{"an older version", "1.1.0.0", "1.2.0.0", []Note{{"1.1.0.0", "b"}}},
		{"parts compared as numbers", "1.10.0.0", "1.2.0.0", []Note{{"1.3.0.0", "d"}, {"1.10.0.0", "e"}}},
		{"a version without notes is absent", "1.3.0.0", "0.9.0.0", []Note{{"1.0.0.0", "a"}, {"1.1.0.0", "b"}, {"1.2.0.0", "c"}, {"1.3.0.0", "d"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := since(all, c.current, c.last)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("since(%s, %s) = %+v, want %+v", c.current, c.last, got, c.want)
			}
		})
	}
}

func TestACurrentVersionWithoutNotesIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := since([]Note{{"1.0.0.0", "a"}}, "1.1.0.0", ""); err == nil {
		t.Fatal("since returned no error although the current version has no notes")
	}
}

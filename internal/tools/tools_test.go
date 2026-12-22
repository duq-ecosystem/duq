package tools

import (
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

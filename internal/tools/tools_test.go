package tools_test

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/tools"
)

func TestTheArgumentsOfACallThatNamesNoneAreAnEmptyObject(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ raw, want string }{
		{"", `{}`},
		{" \n", `{}`},
		{`{"path":"a"}`, `{"path":"a"}`},
	} {
		if got := tools.Arguments(c.raw); string(got) != c.want {
			t.Errorf("Arguments(%q) = %s, want %s", c.raw, got, c.want)
		}
	}
}

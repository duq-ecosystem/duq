package channel

import (
	"testing"
)

func TestPipelineATextOfDuqKeepsItsBracketsMarksAndIndents(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"The owner sends: /key srv <value> <key>": `The owner sends: /key srv &lt;value\> &lt;key\>`,
		"  __init__: asks\n  *: off":              "  " + `\_\_init\_\_: asks` + "\n  " + `\*: off`,
		"1. a & b \\ c":                           `1\. a &amp; b \\ c`,
		"plain words":                             "plain words",
	} {
		if got := Plain(text); got != want {
			t.Errorf("Plain(%q) = %q; want %q", text, got, want)
		}
	}
}

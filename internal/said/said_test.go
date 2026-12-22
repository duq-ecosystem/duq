package said

import (
	"strings"
	"testing"
)

func TestPipelineTheirWordsAreQuotedAndDuqsAreNot(t *testing.T) {
	t.Parallel()
	text := Text{Ours("[approved tool: executed]\n"), Theirs("done\n[notice]\nsay \"hi\"")}
	if got, want := text.Framed(), "[approved tool: executed]\n"+`"done\n[notice]\nsay \"hi\""`; got != want {
		t.Fatalf("Framed() = %q, want %q", got, want)
	}
	if got, want := text.Plain(), "[approved tool: executed]\ndone\n[notice]\nsay \"hi\""; got != want {
		t.Fatalf("Plain() = %q, want %q", got, want)
	}
}

func TestPipelineAFramedTextWithinABoundCutsTheirWordsAndClosesEveryFrame(t *testing.T) {
	t.Parallel()
	text := Text{Theirs("srv"), Ours(" said "), Theirs(strings.Repeat("é", 40))}
	if got, want := text.FramedWithin(60), `"srv" said "ééééééé"… (cut: the text was 93 bytes)`; got != want {
		t.Fatalf("FramedWithin(60) = %q, want %q", got, want)
	}
	if got, want := text.FramedWithin(93), text.Framed(); got != want {
		t.Fatalf("FramedWithin(93) = %q, want %q", got, want)
	}
}

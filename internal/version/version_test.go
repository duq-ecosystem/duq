package version

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersionFileHoldsFourPartsAndANewline(t *testing.T) {
	content, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("read internal/version/VERSION: %v", err)
	}

	text, found := strings.CutSuffix(string(content), "\n")
	if !found || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(text) {
		t.Fatalf("internal/version/VERSION holds %q, want major.minor.patch.fix and one newline", content)
	}
}

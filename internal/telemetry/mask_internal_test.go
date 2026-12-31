package telemetry

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMaskingAndParsingInternals(t *testing.T) {
	t.Parallel()

	// truncateUTF8 handles maxBytes <= 0, 1, 2, 3, and multi-byte rune boundaries.
	cases := []struct {
		name string
		s    string
		max  int
		want string
	}{
		{"zero", "abc", 0, ""},
		{"negative", "abc", -5, ""},
		{"fits", "Привет", 12, "Привет"},
		{"one_byte_multibyte", "Привет", 1, ""},
		{"two_bytes_multibyte", "Привет", 2, "П"},
		{"three_bytes_multibyte", "Привет", 3, "П"},
		{"ellipsis_cut", "Привет", 5, "П…"},
		{"exact_ellipsis_len", "abcdef", 3, "abc"},
	}
	for _, tc := range cases {
		got := truncateUTF8(tc.s, tc.max)
		if got != tc.want || !utf8.ValidString(got) || len(got) > max(tc.max, 0) {
			t.Errorf("truncateUTF8(%s, %d) = %q (len=%d, valid=%v), want %q",
				tc.name, tc.max, got, len(got), utf8.ValidString(got), tc.want)
		}
	}

	// looksLikeBase64 requires at least 3 character classes.
	if looksLikeBase64(strings.Repeat("a", 260)) {
		t.Error("pure lowercase should not look like base64")
	}
	if looksLikeBase64(strings.Repeat("aA", 130)) {
		t.Error("two classes should not look like base64")
	}
	if !looksLikeBase64(strings.Repeat("aA0", 90)) {
		t.Error("three classes should look like base64")
	}

	// scrubLongBase64 boundaries: 255 untouched, 256 redacted.
	b255 := strings.Repeat("aA0+", 63) + "aA0" // len 255
	if got := scrubString(b255); got != b255 {
		t.Errorf("255-byte base64 should remain intact, got %q", got)
	}
	b256 := b255 + "=" // len 256
	if got := scrubString(b256); got != "[redacted base64 191 bytes]" {
		t.Errorf("256-byte base64 = %q, want [redacted base64 191 bytes]", got)
	}

	// data:...;base64, with MIME header > 64 bytes is left alone; <= 64 bytes is redacted.
	longHeader := "data:" + strings.Repeat("a", 65) + ";base64,QUJD"
	if got := scrubString(longHeader); got != longHeader {
		t.Errorf("data URI header > 64 bytes mutated: %q", got)
	}
	shortHeader := "DATA:image/png;BASE64,QUJD"
	if got := scrubString(shortHeader); got != "[redacted base64 3 bytes]" {
		t.Errorf("short uppercase data URI = %q, want [redacted base64 3 bytes]", got)
	}

	// parseTurnAttr invalid values return 0.
	for _, attrs := range []map[string]string{
		nil,
		{"duq.turn": ""},
		{"duq.turn": "0"},
		{"duq.turn": "-4"},
		{"duq.turn": "nope"},
	} {
		if got := parseTurnAttr(attrs); got != 0 {
			t.Errorf("parseTurnAttr(%v) = %d, want 0", attrs, got)
		}
	}
	if got := parseTurnAttr(map[string]string{"duq.turn": "42"}); got != 42 {
		t.Errorf("parseTurnAttr(42) = %d, want 42", got)
	}

	// parseExitCode and isShellTool boundaries.
	if code, ok := parseExitCode("plain output without header"); ok || code != 0 {
		t.Errorf("plain text parseExitCode = (%d, %v)", code, ok)
	}
	if code, ok := parseExitCode("exit_code=abc\nout"); ok || code != 0 {
		t.Errorf("non-numeric parseExitCode = (%d, %v)", code, ok)
	}
	if code, ok := parseExitCode("exit_code=0 truncated=false\nout"); !ok || code != 0 {
		t.Errorf("host_exec parseExitCode = (%d, %v)", code, ok)
	}
	if code, ok := parseExitCode("exit_code=-1\nstderr:\nkilled"); !ok || code != -1 {
		t.Errorf("negative parseExitCode = (%d, %v)", code, ok)
	}
	for _, name := range []string{"bash", "node_exec", "host_exec"} {
		if !isShellTool(name) {
			t.Errorf("isShellTool(%q) = false", name)
		}
	}
	for _, name := range []string{"read_file", "web_search", "tool_call"} {
		if isShellTool(name) {
			t.Errorf("isShellTool(%q) = true", name)
		}
	}

	// ring.Recent on empty ring returns non-nil empty slice.
	r := newSpanRing(4)
	if got := r.Recent(10, false); got == nil || len(got) != 0 {
		t.Errorf("empty ring Recent = %#v, want non-nil empty slice", got)
	}
	if got := r.Recent(0, false); got == nil || len(got) != 0 {
		t.Errorf("limit=0 ring Recent = %#v, want non-nil empty slice", got)
	}
}

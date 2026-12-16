package claude

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/duq-ecosystem/duq/internal/engine"
)

func TestEngineReportsAnAnswerWithoutUsage(t *testing.T) {
	var line outputLine
	if err := json.Unmarshal([]byte(`{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s"}`), &line); err != nil {
		t.Fatal(err)
	}
	if _, err := line.outcome(""); !errors.Is(err, engine.ErrNoUsage) {
		t.Fatalf("outcome returned %v, want %v", err, engine.ErrNoUsage)
	}
}

func TestSigninTakesTheTokenTheCLIPrinted(t *testing.T) {
	// What a terminal 40 columns wide shows: colours around the text, and the token broken into lines.
	printed := "\x1b[2K\x1b[1G \x1b[32m✓\x1b[39m Long-lived authentication token created\r\n\r\n" +
		" Your OAuth token (valid for 1 year):\r\n\r\n" +
		"\x1b[33msk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAA\x1b[39m\r\n\x1b[33mBBBBBBBB_CC-DD\x1b[39m\r\n\r\n" +
		" Store this token securely.\r\n Use this token by setting: export CLAUDE_CODE_OAUTH_TOKEN=<token>\r\n"
	token, ok := printedToken([]byte(printed))
	if want := "sk-ant-oat01-AAAAAAAAAAAAAAAAAAAAAAAAAAABBBBBBBB_CC-DD"; !ok || token != want {
		t.Fatalf("printedToken returned %q, %v; want %q", token, ok, want)
	}
	if _, ok := printedToken([]byte("Paste code here if prompted\r\n")); ok {
		t.Fatal("printedToken found a token where the CLI printed none")
	}
}

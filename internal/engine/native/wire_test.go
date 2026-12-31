package native

import (
	"strings"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine/step"
)

func TestNilUsageIsUnavailable(t *testing.T) {
	t.Parallel()
	var u *usage
	if got, want := u.dialog(), (dialog.Usage{UsageState: dialog.UsageUnavailable}); got != want {
		t.Errorf("(*usage)(nil).dialog() = %+v; want %+v", got, want)
	}
}

func TestReadStreamPreservesUsageOnError(t *testing.T) {
	t.Parallel()
	usageChunk := "data: " + `{"choices":[],"usage":{"prompt_tokens":150,"completion_tokens":25,"prompt_tokens_details":{"cached_tokens":90,"cache_write_tokens":20},"completion_tokens_details":{"reasoning_tokens":7}}}` + "\n\n"
	want := dialog.Usage{InputTokens: 150, OutputTokens: 25, CacheReadInputTokens: 90, CacheCreationInputTokens: 20, ReasoningOutputTokens: 7}
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "early_eof", body: usageChunk},
		{name: "done_without_finish_reason", body: usageChunk + "data: [DONE]\n\n"},
		{name: "malformed_json", body: usageChunk + "data: {bad\n\n"},
		{name: "bad_tool_call_index", body: usageChunk + `data: {"choices":[{"delta":{"tool_calls":[{"index":2,"id":"c0"}]}}]}` + "\n\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := readStream(strings.NewReader(tc.body), step.NewWritten(nil))
			if err == nil || got.Usage.dialog() != want {
				t.Errorf("readStream(%s) = %+v, %v; want usage %+v and error", tc.name, got.Usage.dialog(), err, want)
			}
		})
	}
}

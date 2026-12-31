package native

import (
	"strings"
	"testing"

	engnative "github.com/duq-ecosystem/engine/native"

	"github.com/duq-ecosystem/duq/internal/dialog"
	"github.com/duq-ecosystem/duq/internal/engine/step"
)

func TestNilUsageIsUnavailable(t *testing.T) {
	t.Parallel()
	var u *engnative.APIUsage
	if got, want := dialogUsage(u), (dialog.Usage{UsageState: dialog.UsageUnavailable}); got != want {
		t.Errorf("dialogUsage(nil) = %+v; want %+v", got, want)
	}
}

// Pipeline: native engine tests pass using shared github.com/duq-ecosystem/engine/native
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
			if err == nil || dialogUsage(got.Usage) != want {
				t.Errorf("readStream(%s) = %+v, %v; want usage %+v and error", tc.name, dialogUsage(got.Usage), err, want)
			}
		})
	}
}

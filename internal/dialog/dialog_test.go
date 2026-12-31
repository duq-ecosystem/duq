package dialog

import (
	"encoding/json"
	"reflect"
	"testing"
)

// answer is a message with a part of every type.
var answer = Message{
	Role: Assistant,
	Parts: []Part{
		{Type: Reasoning, Content: "Checking the note first."},
		{Type: ToolCall, ID: "call-1", Name: "read_note", Arguments: json.RawMessage(`{"path":"daily.md"}`)},
		{Type: ToolResponse, ID: "call-1", Name: "read_note", Content: "note missing", IsError: true},
		{Type: Text, Content: "Done. "},
		{Type: Text, Content: "All clear."},
	},
}

// Pipeline: Message parts carry tool calls and tool responses.
func TestTextIsTheTextPartsConcatenated(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatalf("json.Marshal(answer) = %v; want nil", err)
	}
	var got Message
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal(raw) = %v; want nil", err)
	}
	if !reflect.DeepEqual(got, answer) {
		t.Errorf("JSON round-trip = %+v; want %+v", got, answer)
	}
	if text := got.Text(); text != "Done. All clear." {
		t.Errorf("Text() = %q; want %q", text, "Done. All clear.")
	}
}

func TestUsageReportedAddAndJSON(t *testing.T) {
	t.Parallel()
	unavail := Usage{UsageState: UsageUnavailable}
	t.Run("reported", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			u    Usage
			want bool
		}{
			{name: "zero_value_is_reported", u: Usage{}, want: true},
			{name: "unavailable_empty", u: unavail, want: false},
			{name: "unavailable_with_tokens", u: Usage{InputTokens: 5, UsageState: UsageUnavailable}, want: false},
			{name: "input_only", u: Usage{InputTokens: 1}, want: true},
			{name: "output_only", u: Usage{OutputTokens: 1}, want: true},
			{name: "cache_read_only", u: Usage{CacheReadInputTokens: 1}, want: true},
			{name: "cache_write_only", u: Usage{CacheCreationInputTokens: 1}, want: true},
			{name: "reasoning_only", u: Usage{ReasoningOutputTokens: 1}, want: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := tc.u.Reported(); got != tc.want {
					t.Errorf("%+v.Reported() = %v; want %v", tc.u, got, tc.want)
				}
			})
		}
	})

	t.Run("add", func(t *testing.T) {
		t.Parallel()
		a := Usage{InputTokens: 100, OutputTokens: 17, CacheReadInputTokens: 60, CacheCreationInputTokens: 11, ReasoningOutputTokens: 7}
		b := Usage{InputTokens: 200, OutputTokens: 23, CacheReadInputTokens: 90, CacheCreationInputTokens: 13, ReasoningOutputTokens: 5}
		unavailDirty := Usage{InputTokens: 999, OutputTokens: 888, CacheReadInputTokens: 777, CacheCreationInputTokens: 666, ReasoningOutputTokens: 555, UsageState: UsageUnavailable}
		wantSum := Usage{InputTokens: 300, OutputTokens: 40, CacheReadInputTokens: 150, CacheCreationInputTokens: 24, ReasoningOutputTokens: 12}
		for _, tc := range []struct {
			name  string
			left  Usage
			right Usage
			want  Usage
		}{
			{name: "zero_plus_zero_stays_reported", left: Usage{}, right: Usage{}, want: Usage{}},
			{name: "unavailable_plus_unavailable", left: unavail, right: unavailDirty, want: unavail},
			{name: "zero_plus_unavailable", left: Usage{}, right: unavailDirty, want: Usage{}},
			{name: "unavailable_plus_zero", left: unavailDirty, right: Usage{}, want: Usage{}},
			{name: "zero_plus_reported", left: Usage{}, right: a, want: a},
			{name: "unavailable_plus_reported", left: unavailDirty, right: a, want: a},
			{name: "reported_plus_unavailable", left: a, right: unavailDirty, want: a},
			{name: "reported_plus_reported", left: a, right: b, want: wantSum},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if got := tc.left.Add(tc.right); got != tc.want {
					t.Errorf("%+v.Add(%+v) = %+v; want %+v", tc.left, tc.right, got, tc.want)
				}
			})
		}
	})

	t.Run("json", func(t *testing.T) {
		t.Parallel()
		legacy, err := json.Marshal(Usage{InputTokens: 12, OutputTokens: 3, CacheReadInputTokens: 5})
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"input_tokens":12,"output_tokens":3,"cache_read_input_tokens":5}`; string(legacy) != want {
			t.Errorf("legacy JSON = %s; want %s", legacy, want)
		}
		full := Usage{
			InputTokens: 120, OutputTokens: 30, CacheReadInputTokens: 50,
			CacheCreationInputTokens: 20, ReasoningOutputTokens: 10, UsageState: UsageUnavailable,
		}
		raw, err := json.Marshal(full)
		if err != nil {
			t.Fatal(err)
		}
		var roundTrip Usage
		if err := json.Unmarshal(raw, &roundTrip); err != nil {
			t.Fatal(err)
		}
		if roundTrip != full {
			t.Errorf("Usage JSON round-trip = %+v; want %+v (raw=%s)", roundTrip, full, raw)
		}
	})
}

// Pipeline: A message with a tool part says so.
func TestHasToolPartsIsWhetherAToolCallOrResponseIsThere(t *testing.T) {
	t.Parallel()
	if !answer.HasToolParts() {
		t.Error("HasToolParts() of a message with tool parts = false; want true")
	}
	if TextMessage(User, "hi").HasToolParts() {
		t.Error("HasToolParts() of a text message = true; want false")
	}
}

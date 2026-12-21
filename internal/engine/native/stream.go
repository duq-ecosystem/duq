package native

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// errStreamEnded is the error of a stream that ends before the provider has said it is done.
var errStreamEnded = errors.New("the model provider's stream ended early.") //nolint:staticcheck,revive // ST1005, error-strings: a sentence for the owner.

// readStream reads the provider's server-sent events up to data: [DONE] into the response they make up together, and
// gives watch, when set, the model's message as it stands after every chunk of it. A data: line carries one chunk;
// every other line is ignored.
func readStream(body io.Reader, watch func(dialog.Message)) (completionResponse, error) {
	var resp completionResponse
	var content, reasoning strings.Builder
	lines := bufio.NewReader(body)
	for {
		data, err := nextData(lines)
		switch {
		case err != nil:
			return completionResponse{}, err
		case data == "[DONE]":
			return resp, nil
		}
		var c chunk
		if err := json.Unmarshal([]byte(data), &c); err != nil {
			return completionResponse{}, fmt.Errorf("the model provider sent %q: %w", data, err)
		}
		if c.Usage != nil {
			resp.Usage = c.Usage
		}
		if len(c.Choices) == 0 {
			continue
		}
		if len(resp.Choices) == 0 {
			resp.Choices = make([]choice, 1)
		}
		got, delta := &resp.Choices[0], c.Choices[0].Delta
		content.WriteString(delta.Content)
		reasoning.WriteString(delta.ReasoningContent)
		got.Message.Content, got.Message.ReasoningContent = content.String(), reasoning.String()
		if err := mergeToolCalls(&got.Message.ToolCalls, delta.ToolCalls); err != nil {
			return completionResponse{}, err
		}
		if c.Choices[0].FinishReason != "" {
			got.FinishReason = c.Choices[0].FinishReason
		}
		if watch != nil {
			watch(got.Message.message())
		}
	}
}

func mergeToolCalls(dst *[]toolCall, deltas []toolCallDelta) error {
	for _, d := range deltas {
		if d.Index < 0 {
			return fmt.Errorf("the model provider sent negative tool call index %d", d.Index)
		}
		for len(*dst) <= d.Index {
			*dst = append(*dst, toolCall{Type: "function"})
		}
		tc := &(*dst)[d.Index]
		if d.ID != "" {
			tc.ID = d.ID
		}
		if d.Type != "" {
			tc.Type = d.Type
		}
		tc.Function.Name += d.Function.Name
		tc.Function.Arguments += d.Function.Arguments
	}
	return nil
}

// nextData returns the data of the next data: line of the stream; a stream that ends first is errStreamEnded.
func nextData(lines *bufio.Reader) (string, error) {
	for {
		line, err := lines.ReadString('\n')
		switch {
		case errors.Is(err, io.EOF) && line == "":
			return "", errStreamEnded
		case err != nil && !errors.Is(err, io.EOF):
			return "", err
		}
		if data, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "data:"); ok {
			return strings.TrimPrefix(data, " "), nil
		}
	}
}

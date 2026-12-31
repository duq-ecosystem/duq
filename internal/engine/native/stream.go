package native

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/duq-ecosystem/duq/internal/engine/step"
)

// errStreamEnded is the error of a stream that ends before the provider has said it is done, or that names no finish
// reason.
var errStreamEnded = errors.New("the model provider's stream ended early.")

// readStream reads the provider's server-sent events up to data: [DONE] into the message of one choice they make up
// together, and gives written the reasoning and the text of every chunk. A data: line carries one chunk; every other
// line is ignored.
func readStream(body io.Reader, written *step.Written) (chunk, error) {
	var got chunk
	lines := bufio.NewReader(body)
	for {
		data, err := nextData(lines)
		switch {
		case err != nil:
			return chunk{Usage: got.Usage}, err
		case data == "[DONE]" && (len(got.Choices) == 0 || got.Choices[0].FinishReason == ""):
			return chunk{Usage: got.Usage}, errStreamEnded
		case data == "[DONE]":
			return got, nil
		}
		var c chunk
		if err := json.Unmarshal([]byte(data), &c); err != nil {
			return chunk{Usage: got.Usage}, fmt.Errorf("the model provider sent %q: %w", data, err)
		}
		if err := got.add(c, written); err != nil {
			return chunk{Usage: got.Usage}, err
		}
	}
}

// add adds the usage and the piece of the first choice the chunk c carries to the message m, and gives written the
// piece's reasoning and text.
func (m *chunk) add(c chunk, written *step.Written) error {
	if c.Usage != nil {
		m.Usage = c.Usage
	}
	if len(c.Choices) == 0 {
		return nil
	}
	piece := c.Choices[0]
	if len(m.Choices) == 0 {
		m.Choices = c.Choices[:1:1]
		m.Choices[0].Delta = delta{}
	}
	into := &m.Choices[0]
	think := piece.Delta.reasoningText()
	into.Delta.Content += piece.Delta.Content
	into.Delta.ReasoningContent += think
	if piece.FinishReason != "" {
		into.FinishReason = piece.FinishReason
	}
	if think != "" {
		written.Reasoning(think)
	}
	if piece.Delta.Content != "" {
		written.Text(piece.Delta.Content)
	}
	return mergeToolCalls(&into.Delta.ToolCalls, piece.Delta.ToolCalls)
}

// mergeToolCalls adds the pieces deltas of a chunk to the tool calls dst of the message. A piece names its call by
// its index: one of the calls dst holds, or the next free one, which begins a call.
func mergeToolCalls(dst *[]toolCallDelta, deltas []toolCallDelta) error {
	for _, d := range deltas {
		switch {
		case d.Index < 0 || d.Index > len(*dst):
			return fmt.Errorf("the model provider sent tool call index %d after %d calls", d.Index, len(*dst))
		case d.Index == len(*dst):
			*dst = append(*dst, toolCallDelta{toolCall: toolCall{Type: "function"}, Index: d.Index})
		}
		tc := &(*dst)[d.Index]
		if d.ID != "" {
			tc.ID = d.ID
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

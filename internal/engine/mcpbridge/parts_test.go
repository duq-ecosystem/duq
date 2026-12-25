package mcpbridge_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

// note is the line that ends a part before the last, with the arguments of the next one.
var note = regexp.MustCompile(`\n\[part \d+ of \d+ of this result; for the next one call result_part with (\{.*\})\]$`)

// giving is a provider of the tool long, which returns the content.
func giving(content string, isError bool) *toolstest.Memory {
	provider := toolstest.New()
	provider.Add(tools.Tool{Name: "long"}, func(context.Context, json.RawMessage) (tools.Result, error) {
		return tools.Result{Content: content, IsError: isError}, nil
	})
	return provider
}

// call calls the tool and returns its text and whether it is an error of the tool.
func call(t *testing.T, session *mcp.ClientSession, name string, args any) (string, bool) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s %v) = %v; want nil", name, args, err)
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("CallTool(%s %v) = %T; want a text", name, args, res.Content[0])
	}
	return text.Text, res.IsError
}

// Pipeline: A result longer than the runtime gives whole is read in parts to its end.
func TestALongResultIsReadInPartsToItsEnd(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"lines":              strings.Repeat("Coding/Vault Sync.md\n", 100),
		"one line":           strings.Repeat("a", 5000),
		"characters of many": strings.Repeat("\u044f\u20ac\U0001F511", 300),
		"a byte too long":    strings.Repeat("b", resultBytes+1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			provider := giving(content, false)
			s, session := offered(t, slog.New(slog.DiscardHandler), provider)
			var read strings.Builder
			var given []string
			text, isError := call(t, session, "long", nil)
			for {
				given = append(given, text)
				if isError || len(text) > resultBytes || !utf8.ValidString(text) {
					t.Fatalf("a part is %d bytes, an error: %v, valid text: %v; want at most %d, false, true", len(text), isError, utf8.ValidString(text), resultBytes)
				}
				next := note.FindStringSubmatchIndex(text)
				if next == nil {
					read.WriteString(text)
					break
				}
				read.WriteString(text[:next[0]])
				text, isError = call(t, session, "result_part", json.RawMessage(text[next[2]:next[3]]))
			}
			if read.String() != content {
				t.Errorf("the %d parts together are %d bytes and not the result; want its %d", len(given), read.Len(), len(content))
			}
			if len(provider.Calls()) != 1 {
				t.Errorf("the provider was called %d times; want once", len(provider.Calls()))
			}
			parts := taken(t, s)
			if len(parts) != 2*len(given) {
				t.Fatalf("Taken() = %d parts; want a call and a response for each of the %d", len(parts), len(given))
			}
			for i, text := range given {
				if parts[2*i+1].Content != text {
					t.Errorf("the response %d is recorded as %q; want what the runtime was given, %q", i, parts[2*i+1].Content, text)
				}
			}
		})
	}
}

// Pipeline: A result the runtime gives whole is given as it is.
func TestAResultWithinTheBoundIsGivenAsItIs(t *testing.T) {
	t.Parallel()
	content := strings.Repeat("a", resultBytes)
	_, session := offered(t, slog.New(slog.DiscardHandler), giving(content, false))
	if text, isError := call(t, session, "long", nil); text != content || isError {
		t.Errorf("CallTool(long) = %d bytes, an error: %v; want the %d as they are, false", len(text), isError, len(content))
	}
}

func TestALongErrorOfAToolStaysAnError(t *testing.T) {
	t.Parallel()
	_, session := offered(t, slog.New(slog.DiscardHandler), giving(strings.Repeat("a", 2*resultBytes), true))
	if text, isError := call(t, session, "long", nil); !isError || note.FindString(text) == "" {
		t.Errorf("CallTool(long) = %q, an error: %v; want a part that names the next one, true", text, isError)
	}
}

// Pipeline: A part that is not kept is an error the model can act on.
func TestAPartThatIsNotKeptIsAnErrorOfTheTool(t *testing.T) {
	t.Parallel()
	provider := giving(strings.Repeat("a", 2*resultBytes), false)
	s, session := offered(t, slog.New(slog.DiscardHandler), provider)
	call(t, session, "long", nil)
	for _, args := range []string{`{"result":2,"part":1}`, `{"result":0,"part":1}`, `{"result":1,"part":0}`, `{"result":1,"part":99}`, `{}`} {
		if text, isError := call(t, session, "result_part", json.RawMessage(args)); !isError || !strings.Contains(text, "call the tool again") {
			t.Errorf("CallTool(result_part %s) = %q, an error: %v; want one that says to call the tool again", args, text, isError)
		}
	}
	if text, isError := call(t, session, "result_part", json.RawMessage(`{"result":"one"}`)); !isError || !strings.Contains(text, "whole numbers") {
		t.Errorf("CallTool(result_part one) = %q, an error: %v; want one that asks for whole numbers", text, isError)
	}
	taken(t, s)
	offer, err := s.Offer(t.Context(), provider, unfailed(t))
	if err != nil {
		t.Fatal(fmt.Errorf("the next offer: %w", err))
	}
	if text, isError := call(t, s.connect(t, offer), "result_part", json.RawMessage(`{"result":1,"part":2}`)); !isError {
		t.Errorf("CallTool(result_part) of the step before = %q; want an error", text)
	}
}

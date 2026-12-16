// Command chatapi is a double of a model provider's chat completion API for tests, written from the provider's
// documentation. It never calls a model.
//
// It serves on 127.0.0.1 at a free port and prints "listening http://127.0.0.1:<port>" as its first line. It accepts
// the keys listed, one per line, in the file named by CHATAPI_KEYS, read on every request, and answers any other key
// with 401 and {"error":{"message":"Authentication Fails"}}.
//
// "GET /models" answers 200 with an empty list. "POST /chat/completions" answers 400 to a body with a field other than
// model, messages and stream, or with two neighbouring messages of one role. It splits the user messages at empty
// lines; the last part is the message X it acts on, a summary block is the summary, and every other part is an
// earlier user message. It answers "echo: X" with the reasoning "thinking: X", the finish reason stop and the usage
// 100 and 10. Special messages, whose answers also start with "echo: ":
//
//	!history     answers the earlier user messages, joined by "|"
//	!summary     answers the summary, or "none"
//	!usage <n>   answers "!usage <n>" with the usage <n> and 10
//	!hold <name> answers only after the test has opened the FIFO <name> in the directory of CHATAPI_KEYS for writing
//	             and closed it
//	!system      answers the content of the system message
//	!tools       answers "none": a request with tools is refused
//	!model       answers the model of the request
//	!act         ends with the finish reason tool_calls
//	!cut         ends with the finish reason length
//	!refuse      ends with the finish reason content_filter
//	!silent      ends with the finish reason stop and an empty content
//	!fail        answers 500 with {"error":{"message":"the double failed the call"}}
//	!balance     answers 402 with {"error":{"message":"Insufficient Balance"}}
//	!exit        closes the connection without a response
//
// A message whose first line is the summarising instruction answers "summary: " and, joined by "|", the summary when
// there is one, then the earlier user messages.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "chatapi double:", err)
		os.Exit(2)
	}
}

func run() error {
	keys := os.Getenv("CHATAPI_KEYS")
	if keys == "" {
		return errors.New("CHATAPI_KEYS is not set")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(os.Stdout, "listening http://%s\n", listener.Addr()); err != nil {
		return err
	}
	d := &double{keys: keys}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /models", d.authorized(d.models))
	mux.HandleFunc("POST /chat/completions", d.authorized(d.completion))
	return http.Serve(listener, mux) //nolint:gosec // G114: a double on loopback, for tests.
}

type double struct {
	// keys is the path of the file of the accepted keys.
	keys string
}

// apiError is the body of an answer other than 200.
type apiError struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

// fail answers the status with the message as the provider's error.
func fail(w http.ResponseWriter, status int, message string) {
	var body apiError
	body.Error.Message = message
	write(w, status, body)
}

// write answers the status with body as JSON.
func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		fmt.Fprintln(os.Stderr, "chatapi double:", err)
	}
}

// authorized calls next when the request's bearer token is a key of the keys file, and answers 401 otherwise.
func (d *double) authorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := os.ReadFile(d.keys)
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || key == "" || !slices.Contains(strings.Split(string(data), "\n"), key) {
			fail(w, http.StatusUnauthorized, "Authentication Fails")
			return
		}
		next(w, r)
	}
}

func (d *double) models(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, map[string]any{"object": "list", "data": []any{}})
}

// message is one message of a request.
type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// request is the only body the double takes.
type request struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
	Stream   bool      `json:"stream"`
}

// summaryBlock matches a summary block.
var summaryBlock = regexp.MustCompile(`(?s)^<conversation_summary>\n(.*)\n</conversation_summary>$`)

// instruction is the first line of the summarising instruction.
const instruction = "Summarise the conversation above."

// conversation is what the double reads from the messages of a request.
type conversation struct {
	system  string
	summary string
	// before holds the earlier user messages.
	before []string
	// last is the message the double acts on.
	last string
}

// read returns the conversation of the messages, or an error when two neighbouring messages have one role.
func read(messages []message) (conversation, error) {
	var c conversation
	var parts []string
	for n, m := range messages {
		if n > 0 && messages[n-1].Role == m.Role {
			return c, fmt.Errorf("messages %d and %d both have the role %s", n-1, n, m.Role)
		}
		switch m.Role {
		case "system":
			c.system = m.Content
		case "user":
			parts = append(parts, strings.Split(m.Content, "\n\n")...)
		}
	}
	if len(parts) == 0 {
		return c, errors.New("no user message")
	}
	c.last = parts[len(parts)-1]
	for _, part := range parts[:len(parts)-1] {
		if m := summaryBlock.FindStringSubmatch(part); m != nil {
			c.summary = m[1]
			continue
		}
		c.before = append(c.before, part)
	}
	return c, nil
}

// summarised returns what the summarising instruction summarises: the summary when there is one, then the earlier
// user messages.
func (c conversation) summarised() []string {
	if c.summary == "" {
		return c.before
	}
	return append([]string{c.summary}, c.before...)
}

func (d *double) completion(w http.ResponseWriter, r *http.Request) {
	req, c, err := decode(r)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	switch c.last {
	case "!fail":
		fail(w, http.StatusInternalServerError, "the double failed the call")
		return
	case "!balance":
		fail(w, http.StatusPaymentRequired, "Insufficient Balance")
		return
	case "!exit":
		panic(http.ErrAbortHandler)
	}
	answer, err := d.act(req, c)
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	write(w, http.StatusOK, answer)
}

// decode returns the request of the body and its conversation.
func decode(r *http.Request) (request, conversation, error) {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var req request
	if err := decoder.Decode(&req); err != nil {
		return req, conversation{}, err
	}
	c, err := read(req.Messages)
	return req, c, err
}

// act acts on the last message of the conversation and returns the answer.
func (d *double) act(req request, c conversation) (completion, error) {
	answer := choice{FinishReason: "stop", Message: reply{Role: "assistant", Content: "echo: " + c.last, Reasoning: "thinking: " + c.last}}
	input := int64(100)
	switch text := c.last; {
	case strings.HasPrefix(text, instruction):
		answer.Message.Content = "summary: " + strings.Join(c.summarised(), "|")
	case text == "!history":
		answer.Message.Content = "echo: " + strings.Join(c.before, "|")
	case text == "!summary":
		answer.Message.Content = "echo: " + cmp.Or(c.summary, "none")
	case strings.HasPrefix(text, "!usage "):
		n, err := strconv.ParseInt(strings.TrimPrefix(text, "!usage "), 10, 64)
		if err != nil {
			return completion{}, err
		}
		input = n
	case strings.HasPrefix(text, "!hold "):
		if err := hold(filepath.Join(filepath.Dir(d.keys), strings.TrimPrefix(text, "!hold "))); err != nil {
			return completion{}, err
		}
	case text == "!system":
		answer.Message.Content = "echo: " + c.system
	case text == "!tools":
		answer.Message.Content = "echo: none"
	case text == "!model":
		answer.Message.Content = "echo: " + req.Model
	case text == "!act":
		answer.FinishReason, answer.Message.Content = "tool_calls", ""
	case text == "!cut":
		answer.FinishReason = "length"
	case text == "!refuse":
		answer.FinishReason = "content_filter"
	case text == "!silent":
		answer.Message.Content = ""
	}
	return completion{
		Object:  "chat.completion",
		Model:   req.Model,
		Choices: []choice{answer},
		Usage:   usage{PromptTokens: input, CompletionTokens: 10, TotalTokens: input + 10},
	}, nil
}

// hold blocks until the test has opened the FIFO at path for writing and closed it.
func hold(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(io.Discard, f)
	return errors.Join(err, f.Close())
}

type reply struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Reasoning string `json:"reasoning_content"`
}

type choice struct {
	Index        int    `json:"index"`
	Message      reply  `json:"message"`
	FinishReason string `json:"finish_reason"`
}

type usage struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
}

type completion struct {
	Object  string   `json:"object"`
	Model   string   `json:"model"`
	Choices []choice `json:"choices"`
	Usage   usage    `json:"usage"`
}

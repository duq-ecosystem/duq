package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/duq-ecosystem/duq/internal/dialog"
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

// exitLog returns a configuration whose log is written to the returned buffer.
func exitLog() (engine.Config, *bytes.Buffer) {
	var log bytes.Buffer
	return engine.Config{Log: slog.New(slog.NewJSONHandler(&log, nil))}, &log
}

// awaiting starts a process that runs until its input is closed or it is killed, and then closes its outputs.
func awaiting() (started, error) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()
	killed := make(chan struct{})
	var kill sync.Once
	return started{
		stdin: inW, stdout: outR, stderr: errR,
		kill: func() error {
			kill.Do(func() { close(killed) })
			return nil
		},
		wait: func() error {
			read := make(chan error, 1)
			go func() {
				_, err := io.Copy(io.Discard, inR)
				read <- err
			}()
			select {
			case err := <-read:
				return errors.Join(err, outW.Close(), errW.Close())
			case <-killed:
				return errors.Join(inR.Close(), <-read, outW.Close(), errW.Close(), errors.New("signal: killed"))
			}
		},
	}, nil
}

// exiting starts a process that exits at once.
func exiting() (started, error) {
	_, inW := io.Pipe()
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()
	return started{
		stdin: inW, stdout: outR, stderr: errR,
		kill: func() error { return nil },
		wait: func() error { return errors.Join(outW.Close(), errW.Close()) },
	}, nil
}

func TestEngineDoesNotReportAnExitItAskedFor(t *testing.T) {
	t.Parallel()
	cfg, log := exitLog()
	closed, err := launch(cfg, awaiting)
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.close(); err != nil {
		t.Fatal(err)
	}
	stopped, err := launch(cfg, awaiting)
	if err != nil {
		t.Fatal(err)
	}
	if err := stopped.stop(); err != nil {
		t.Fatal(err)
	}
	if log.Len() != 0 {
		t.Fatalf("the log holds %q after a close and a stop", log.String())
	}
}

func TestEngineReportsAnExitItDidNotAskFor(t *testing.T) {
	t.Parallel()
	cfg, log := exitLog()
	p, err := launch(cfg, exiting)
	if err != nil {
		t.Fatal(err)
	}
	<-p.exited
	if err := p.stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), `"msg":"engine exited"`) {
		t.Fatalf("the log holds %q, without the exit", log.String())
	}
}

// reports feeds the literal output lines to a progress and returns the messages it reported.
func reports(t *testing.T, lines ...string) []dialog.Message {
	t.Helper()
	var got []dialog.Message
	p := progress{watch: func(m dialog.Message) { got = append(got, m) }}
	for _, l := range lines {
		var line outputLine
		if err := json.Unmarshal([]byte(l), &line); err != nil {
			t.Fatal(err)
		}
		p.read(line)
	}
	return got
}

// said is an assistant message with a reasoning part when thought, and a text part when text is not empty.
func said(thought bool, reasoning, text string) dialog.Message {
	m := dialog.Message{Role: dialog.Assistant}
	if thought {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Reasoning, Content: reasoning})
	}
	if text != "" {
		m.Parts = append(m.Parts, dialog.Part{Type: dialog.Text, Content: text})
	}
	return m
}

func TestTheClaudeStreamLinesBecomeReports(t *testing.T) {
	got := reports(t,
		`{"type":"stream_event","event":{"type":"message_start"}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}}`,
		`{"type":"system","subtype":"thinking_tokens","estimated_tokens":5}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Count"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"x"}}}`,
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"Count"}]}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Hel"}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"lo"}}}`,
		`{"type":"system","subtype":"post_turn_summary"}`,
	)
	want := []dialog.Message{
		said(true, "", ""),
		said(true, "", ""),
		said(true, "Count", ""),
		said(true, "Count", "Hel"),
		said(true, "Count", "Hello"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the lines were reported as %v, want %v", got, want)
	}
}

func TestANewThoughtAfterTextShowsTheThinkingAgain(t *testing.T) {
	got := reports(t,
		`{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}}`,
		`{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Let me think."}}}`,
		`{"type":"stream_event","event":{"type":"content_block_start","index":1,"content_block":{"type":"thinking","thinking":""}}}`,
	)
	want := []dialog.Message{said(false, "", "Let me think."), said(true, "", "")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the lines were reported as %v, want %v", got, want)
	}
}

func TestACallWithoutAWatcherReportsNothing(t *testing.T) {
	var p progress
	var line outputLine
	if err := json.Unmarshal([]byte(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hi"}}}`), &line); err != nil {
		t.Fatal(err)
	}
	p.read(line)
}

func TestTheClaudeCLIIsAskedForItsThinking(t *testing.T) {
	args := arguments("claude-opus-5-5", "system", "session", true)
	for _, flag := range [][]string{{"--include-partial-messages"}, {"--thinking-display", "summarized"}} {
		i := slices.Index(args, flag[0])
		if i < 0 || !slices.Equal(args[i:i+len(flag)], flag) {
			t.Errorf("the arguments %q do not hold %q", args, flag)
		}
	}
}

func TestTheClaudeCLIsCacheReadsBecomeTheCacheCount(t *testing.T) {
	var line outputLine
	data := `{"type":"result","result":"pong","stop_reason":"end_turn","session_id":"s","usage":` +
		`{"input_tokens":20,"cache_creation_input_tokens":100,"cache_read_input_tokens":1000,"output_tokens":50}}`
	if err := json.Unmarshal([]byte(data), &line); err != nil {
		t.Fatal(err)
	}
	reply, err := line.outcome("")
	if err != nil {
		t.Fatal(err)
	}
	if want := (dialog.Usage{InputTokens: 1120, OutputTokens: 50, CacheReadInputTokens: 1000}); reply.Usage != want {
		t.Fatalf("the usage is %+v, want %+v", reply.Usage, want)
	}
}

// Package tools provides the built-in server bash tool backed by nest.Nest.
package tools

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

type bashArgs struct {
	Command        string `json:"command" jsonschema:"Bash command to execute on Duq's own server host (bash -c)"`
	Workdir        string `json:"workdir,omitempty" jsonschema:"Optional working directory on the server host (defaults to the installation directory)"`
	TimeoutSeconds int32  `json:"timeout_seconds,omitempty" jsonschema:"Command timeout in seconds (default 60, max 600)"`
	Background     bool   `json:"background,omitempty" jsonschema:"Detach command in a new host session and return its PID immediately"`
}

func failResult(msg string) (tools.Result, error) {
	return tools.Result{Content: msg, IsError: true}, nil
}

// Bash returns the built-in server bash tool (Consequences: false) executing on the server host via n.
func Bash(n nest.Nest) (tools.Tool, error) {
	if n == nil {
		return tools.Tool{}, errors.New("nest tools: nil nest")
	}
	schema, err := toolschema.For[bashArgs]()
	if err != nil {
		return tools.Tool{}, err
	}
	return tools.Tool{
		Name:        "bash",
		Description: "Execute a non-GUI bash command on Duq's own server host (via duq nest) in a sanitized environment to inspect server state, containers, services, logs, files, or run CLI host operations (never use bash for browser/GUI automation — call ui_task directly).",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			reason, err := toolschema.Check(schema, raw)
			if err != nil {
				return tools.Result{}, err
			}
			if reason != "" {
				return failResult(reason)
			}
			var args bashArgs
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error())
			}
			if strings.TrimSpace(args.Command) == "" {
				return failResult("command is required")
			}
			res, err := n.ExecCommand(ctx, nest.ExecRequest{
				RequestID:      "bash:" + rand.Text(),
				Command:        args.Command,
				Workdir:        args.Workdir,
				TimeoutSeconds: args.TimeoutSeconds,
				Background:     args.Background,
			})
			if err != nil {
				return failResult(err.Error())
			}
			return tools.Result{Content: formatOutput(res), IsError: res.ExitCode != 0}, nil
		},
	}, nil
}

func formatOutput(res nest.ExecResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "exit_code=%d", res.ExitCode)
	if res.Stdout != "" {
		b.WriteString("\nstdout:\n")
		b.WriteString(res.Stdout)
	}
	if res.Stderr != "" {
		b.WriteString("\nstderr:\n")
		b.WriteString(res.Stderr)
	}
	if res.Truncated {
		b.WriteString("\n[output truncated]")
	}
	return b.String()
}

package manager

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/toolschema"
)

type emptyArgs struct{}

type inviteArgs struct {
	Name        string `json:"name,omitempty" jsonschema:"Optional node slug (lowercase letters, digits, hyphens)"`
	Title       string `json:"title,omitempty" jsonschema:"Human-readable display name, e.g. Living room PC"`
	Description string `json:"description,omitempty" jsonschema:"Optional description of what the device is and where it sits for Duq"`
}

type renameArgs struct {
	Name        string  `json:"name" jsonschema:"Technical node slug or UUID"`
	Title       string  `json:"title" jsonschema:"New human-readable display name"`
	Description *string `json:"description,omitempty" jsonschema:"Optional updated device description for Duq"`
}

type nodeNameArgs struct {
	Name string `json:"name" jsonschema:"Technical node slug or UUID"`
}

type transferArgs struct {
	SourceNode string `json:"source_node" jsonschema:"Source node slug, UUID, or \"nest\" for the server host"`
	SourcePath string `json:"source_path" jsonschema:"File or directory path on the source node (absolute path, or relative to FilesRoot on mobile nodes)"`
	DestNode   string `json:"dest_node" jsonschema:"Destination node slug, UUID, or \"nest\" for the server host"`
	DestPath   string `json:"dest_path" jsonschema:"Destination file or directory path on the destination node (absolute path, or relative to FilesRoot on mobile nodes)"`
	Overwrite  bool   `json:"overwrite,omitempty" jsonschema:"Allow replacing existing files at dest_path"`
	Recursive  bool   `json:"recursive,omitempty" jsonschema:"Transfer source_path recursively as a directory (directories are also detected automatically)"`
}

type transferStatusArgs struct {
	TransferID string `json:"transfer_id,omitempty" jsonschema:"Optional transfer ID (omit to list active and recent transfers)"`
}

type transferCancelArgs struct {
	TransferID string `json:"transfer_id" jsonschema:"Active (running or waiting) transfer ID to cancel"`
}

type listDirArgs struct {
	Node       string `json:"node" jsonschema:"Node slug, UUID, or \"nest\" for the server host"`
	Path       string `json:"path,omitempty" jsonschema:"Directory path on the node or \"nest\" (absolute path, or relative to FilesRoot on mobile nodes; defaults to FilesRoot or home directory when omitted)"`
	Recursive  bool   `json:"recursive,omitempty" jsonschema:"Walk subdirectories recursively"`
	MaxEntries int32  `json:"max_entries,omitempty" jsonschema:"Maximum number of entries to return (default 500, max 50000)"`
}

type execArgs struct {
	Node           string `json:"node" jsonschema:"Node slug or UUID"`
	Command        string `json:"command" jsonschema:"Shell command to execute (sh -c on Unix, PowerShell on Windows)"`
	Workdir        string `json:"workdir,omitempty" jsonschema:"Optional working directory on the node (absolute path, or relative to FilesRoot on mobile nodes)"`
	TimeoutSeconds int32  `json:"timeout_seconds,omitempty" jsonschema:"Command timeout in seconds (default 60, max 600)"`
}

// Tools returns the built-in node management tools for the model, with Consequences: true on mutating actions.
func (m *Manager) Tools() ([]tools.Tool, error) {
	emptySchema, e1 := toolschema.For[emptyArgs]()
	inviteSchema, e2 := toolschema.For[inviteArgs]()
	renameSchema, e3 := toolschema.For[renameArgs]()
	nameSchema, e4 := toolschema.For[nodeNameArgs]()
	transferSchema, e5 := toolschema.For[transferArgs]()
	transferStatusSchema, e6 := toolschema.For[transferStatusArgs]()
	transferCancelSchema, e7 := toolschema.For[transferCancelArgs]()
	listDirSchema, e8 := toolschema.For[listDirArgs]()
	execSchema, e9 := toolschema.For[execArgs]()
	if err := errors.Join(e1, e2, e3, e4, e5, e6, e7, e8, e9); err != nil {
		return nil, err
	}
	return []tools.Tool{
		m.listTool(emptySchema),
		m.inviteTool(inviteSchema),
		m.renameTool(renameSchema),
		m.upgradeTool(nameSchema),
		m.removeTool(nameSchema),
		m.transferTool(transferSchema),
		m.transferStatusTool(transferStatusSchema),
		m.transferCancelTool(transferCancelSchema),
		m.listDirTool(listDirSchema),
		m.execTool(execSchema),
	}, nil
}

func failResult(msg string) tools.Result {
	return tools.Result{Content: msg, IsError: true}
}

func (m *Manager) listTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "nodes_list",
		Description: "List paired and connected nodes with their display titles, connection state, voice capability, and version.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			if _, wrong, err := decodeArgs[emptyArgs](schema, raw); err != nil || wrong != "" {
				return failResult(wrong), err
			}
			list, err := m.List(ctx)
			if err != nil {
				return tools.Result{}, err
			}
			return tools.Result{Content: formatStatuses(list)}, nil
		},
	}
}

func (m *Manager) inviteTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:         "nodes_invite",
		Description:  "Create a 15-minute one-command install invite for a new or existing remote node. Owner confirms first.",
		InputSchema:  schema,
		Consequences: true,
		Card: func(_ context.Context, raw json.RawMessage) (string, json.RawMessage, string, error) {
			args, wrong, err := decodeArgs[inviteArgs](schema, raw)
			if err != nil || wrong != "" {
				return "", nil, wrong, err
			}
			label := args.Title
			if label == "" {
				label = args.Name
			}
			if label == "" {
				label = "new node"
			}
			return fmt.Sprintf("Create 15-minute install command for node %q", label), raw, "", nil
		},
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args inviteArgs
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error()), nil
			}
			offer, err := m.Invite(ctx, args.Name, args.Title, args.Description)
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: fmt.Sprintf("node=%s id=%s title=%q expires=%s\nlinux: %s\nwindows (PowerShell): %s\nandroid: %s",
				offer.Name, offer.ID, offer.Title, offer.ExpiresAt.Format("15:04 UTC"), offer.InstallCommand, offer.WindowsInstallCommand, offer.AndroidInstallURL)}, nil
		},
	}
}

func (m *Manager) renameTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "nodes_rename",
		Description: "Set or change the human-readable display title of a paired node.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, wrong, err := decodeArgs[renameArgs](schema, raw)
			if err != nil || wrong != "" {
				return failResult(wrong), err
			}
			st, err := m.Rename(ctx, args.Name, args.Title, args.Description)
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: fmt.Sprintf("node %s renamed to %q", st.Name, st.Title)}, nil
		},
	}
}

func (m *Manager) upgradeTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "nodes_upgrade",
		Description: "Upgrade a connected remote node to the server's latest duq-node binary.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, wrong, err := decodeArgs[nodeNameArgs](schema, raw)
			if err != nil || wrong != "" {
				return failResult(wrong), err
			}
			ver, err := m.Upgrade(ctx, args.Name, "tool:"+args.Name+":"+rand.Text())
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: fmt.Sprintf("upgraded node %s to %s", args.Name, ver)}, nil
		},
	}
}

func (m *Manager) removeTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:         "nodes_remove",
		Description:  "Revoke a paired remote node's key, remove its record, and disconnect it. Owner confirms first.",
		InputSchema:  schema,
		Consequences: true,
		Card:         nodeNameCard("Remove node %q and revoke its access key", schema),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args nodeNameArgs
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error()), nil
			}
			if err := m.Remove(ctx, args.Name); err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: "removed node " + args.Name}, nil
		},
	}
}

func (m *Manager) transferTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "node_transfer",
		Description: "Start a background streaming file or directory transfer of any size between any paired nodes or the server host (\"nest\") with end-to-end SHA-256 verification, .duqpart resume across disconnects, and direct LAN/relay transport. Paths are absolute, or relative to FilesRoot on mobile nodes. Directories are detected automatically (or enforced with recursive=true). Returns transfer_id immediately and notifies you on completion.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, wrong, err := decodeArgs[transferArgs](schema, raw)
			if err != nil || wrong != "" {
				return failResult(wrong), err
			}
			job, err := m.StartTransferWithOptions(ctx, args.SourceNode, args.SourcePath, args.DestNode, args.DestPath, args.Overwrite, args.Recursive)
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: fmt.Sprintf("started transfer %s: %s:%s -> %s:%s (running in background; you will be notified on completion)",
				job.ID, job.SourceNode, job.SourcePath, job.DestNode, job.DestPath)}, nil
		},
	}
}

func (m *Manager) listDirTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "node_list_dir",
		Description: "List files and directories on a connected node or \"nest\" (defaults to FilesRoot on mobile nodes or the user's home directory when path is omitted).",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, wrong, err := decodeArgs[listDirArgs](schema, raw)
			if err != nil || wrong != "" {
				return failResult(wrong), err
			}
			res, err := m.ListDir(ctx, args.Node, args.Path, args.Recursive, args.MaxEntries, "tool:list_dir:"+args.Node+":"+rand.Text())
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: formatDirEntries(res)}, nil
		},
	}
}

func (m *Manager) execTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "node_exec",
		Description: "Execute a non-GUI CLI shell command on a connected node (sh -c on Unix, PowerShell on Windows) with bounded timeout and output. Never use node_exec to launch, check, or close desktop GUI apps or browser tabs — call ui_task directly instead.",
		InputSchema: schema,
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			args, wrong, err := decodeArgs[execArgs](schema, raw)
			if err != nil || wrong != "" {
				return failResult(wrong), err
			}
			res, err := m.ExecCommand(ctx, args.Node, args.Command, args.Workdir, args.TimeoutSeconds, "tool:exec:"+args.Node+":"+rand.Text())
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: formatExecResult(res), IsError: res.ExitCode != 0}, nil
		},
	}
}

func formatDirEntries(res nodes.ListDirResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "root=%s", res.RootPath)
	if len(res.Entries) == 0 {
		b.WriteString("\n(empty)")
		return b.String()
	}
	for _, e := range res.Entries {
		kind := "file"
		if e.IsDir {
			kind = "dir"
		}
		fmt.Fprintf(&b, "\n[%s] %d %s", kind, e.Size, e.Path)
	}
	if res.Truncated {
		b.WriteString("\n... (truncated)")
	}
	return b.String()
}

func formatExecResult(res nodes.ExecResult) string {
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

func nodeNameCard(format string, schema json.RawMessage) func(context.Context, json.RawMessage) (string, json.RawMessage, string, error) {
	return func(_ context.Context, raw json.RawMessage) (string, json.RawMessage, string, error) {
		args, wrong, err := decodeArgs[nodeNameArgs](schema, raw)
		if err != nil || wrong != "" {
			return "", nil, wrong, err
		}
		if _, parseErr := nodes.ParseName(strings.TrimSpace(args.Name)); parseErr != nil {
			return "", nil, parseErr.Error(), nil //nolint:nilerr // invalid node name is returned as refusal reason.
		}
		return fmt.Sprintf(format, args.Name), raw, "", nil
	}
}

func decodeArgs[T any](schema, raw json.RawMessage) (T, string, error) {
	var args T
	reason, err := toolschema.Check(schema, raw)
	if err != nil {
		return args, "", err
	}
	if reason != "" {
		return args, reason, nil
	}
	return args, "", json.Unmarshal(raw, &args)
}

func formatStatuses(list []nodes.Status) string {
	if len(list) == 0 {
		return "no nodes paired"
	}
	var b strings.Builder
	for _, n := range list {
		state := "offline"
		if n.Connected {
			state = "online"
		}
		fmt.Fprintf(&b, "- %s", n.Name)
		if n.ID != "" {
			fmt.Fprintf(&b, " (id=%s)", n.ID)
		}
		if n.Title != "" {
			fmt.Fprintf(&b, " (%s)", n.Title)
		}
		fmt.Fprintf(&b, ": %s", state)
		if n.Voice {
			b.WriteString(", voice")
		}
		if n.Upgradable {
			b.WriteString(", update available")
		}
		if n.Version != "" {
			fmt.Fprintf(&b, " [%s]", n.Version)
		}
		if n.Description != "" {
			fmt.Fprintf(&b, " — %s", n.Description)
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

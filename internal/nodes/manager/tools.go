package manager

import (
	"context"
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
	SourceNode string `json:"source_node" jsonschema:"Source node slug or UUID"`
	SourcePath string `json:"source_path" jsonschema:"Absolute file path on the source node"`
	DestNode   string `json:"dest_node" jsonschema:"Destination node slug or UUID"`
	DestPath   string `json:"dest_path" jsonschema:"Absolute file path on the destination node"`
	Overwrite  bool   `json:"overwrite,omitempty" jsonschema:"Allow replacing an existing file at dest_path"`
}

// Tools returns the built-in node management tools for the model, with Consequences: true on mutating actions.
func (m *Manager) Tools() ([]tools.Tool, error) {
	emptySchema, e1 := toolschema.For[emptyArgs]()
	inviteSchema, e2 := toolschema.For[inviteArgs]()
	renameSchema, e3 := toolschema.For[renameArgs]()
	nameSchema, e4 := toolschema.For[nodeNameArgs]()
	transferSchema, e5 := toolschema.For[transferArgs]()
	if err := errors.Join(e1, e2, e3, e4, e5); err != nil {
		return nil, err
	}
	return []tools.Tool{
		m.listTool(emptySchema),
		m.inviteTool(inviteSchema),
		m.renameTool(renameSchema),
		m.upgradeTool(nameSchema),
		m.removeTool(nameSchema),
		m.transferTool(transferSchema),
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
			return tools.Result{Content: fmt.Sprintf("node=%s id=%s title=%q expires=%s\nlinux: %s\nwindows (PowerShell): %s",
				offer.Name, offer.ID, offer.Title, offer.ExpiresAt.Format("15:04 UTC"), offer.InstallCommand, offer.WindowsInstallCommand)}, nil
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
		Name:         "nodes_upgrade",
		Description:  "Upgrade a connected remote node to the server's latest duq-node binary. Owner confirms first.",
		InputSchema:  schema,
		Consequences: true,
		Card:         nodeNameCard("Upgrade remote node %q to core revision", schema),
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args nodeNameArgs
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error()), nil
			}
			ver, err := m.Upgrade(ctx, args.Name, "tool:"+args.Name)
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
		Name:         "node_transfer",
		Description:  "Stream a file of any size (including multi-gigabyte files) directly from one paired node to another with end-to-end SHA-256 verification and atomic write. Owner confirms first.",
		InputSchema:  schema,
		Consequences: true,
		Card: func(_ context.Context, raw json.RawMessage) (string, json.RawMessage, string, error) {
			args, wrong, err := decodeArgs[transferArgs](schema, raw)
			if err != nil || wrong != "" {
				return "", nil, wrong, err
			}
			if strings.TrimSpace(args.SourcePath) == "" || strings.TrimSpace(args.DestPath) == "" {
				return "", nil, "source_path and dest_path are required", nil
			}
			desc := fmt.Sprintf("Transfer %q from node %q to %q on node %q", args.SourcePath, args.SourceNode, args.DestPath, args.DestNode)
			if args.Overwrite {
				desc += " (overwrite)"
			}
			return desc, raw, "", nil
		},
		Call: func(ctx context.Context, raw json.RawMessage) (tools.Result, error) {
			var args transferArgs
			if err := json.Unmarshal(raw, &args); err != nil {
				return failResult(err.Error()), nil
			}
			res, err := m.Transfer(ctx, args.SourceNode, args.SourcePath, args.DestNode, args.DestPath, args.Overwrite, "tool:transfer:"+args.SourceNode+"->"+args.DestNode)
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: fmt.Sprintf("transferred %d bytes from %s:%s to %s:%s (sha256=%s)",
				res.BytesWritten, args.SourceNode, args.SourcePath, args.DestNode, args.DestPath, res.SHA256)}, nil
		},
	}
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

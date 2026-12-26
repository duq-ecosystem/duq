package main

import (
	"context"
	"flag"
	"fmt"
	"runtime"
	"strings"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/nodes"
	nodesmanager "github.com/duq-ecosystem/duq/internal/nodes/manager"
	"github.com/duq-ecosystem/duq/internal/programs"
	"github.com/duq-ecosystem/duq/internal/provision"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
)

type nodeInviteEnv struct {
	ClientOrigin environment.Origin `env:"DUQ_CLIENT_ORIGIN,required,notEmpty"`
	NodesPort    string             `env:"DUQ_NODES_PORT"`
}

// nodeCommand declares the flags --name, --title, --tls-pin, --invite, and --remove of the command node.
func (p program) nodeCommand(flags *flag.FlagSet) func(context.Context) error {
	name := flags.String(programs.NameFlag, "", "the name of the node")
	title := flags.String(programs.TitleFlag, "", "optional user display name of the node")
	tlsPin := flags.Bool(programs.TLSPinFlag, false, "print the SHA-256 SPKI pin of DUQ_NODES_PORT")
	invite := flags.Bool(programs.InviteFlag, false, "create a 15-minute one-command install invite")
	windows := flags.Bool(programs.WindowsFlag, false, "print the Windows PowerShell install command for --invite")
	android := flags.Bool(programs.AndroidFlag, false, "print the Android pairing page URL for --invite")
	remove := flags.Bool(programs.RemoveFlag, false, "revoke and remove the paired node named by --name")
	return func(ctx context.Context) error {
		if *invite {
			return p.inviteNode(ctx, *name, *title, *windows, *android)
		}
		if *remove {
			return p.removeNode(ctx, *name)
		}
		return p.keepNodeKey(ctx, *name, *title, *tlsPin)
	}
}

func (p program) inviteNode(ctx context.Context, name, title string, windows, android bool) error {
	var envCfg nodeInviteEnv
	if err := environment.Parse(p.env, &envCfg); err != nil {
		return err
	}
	return p.withStore(ctx, func(db database) error {
		mgr := nodesmanager.New(nodesmanager.Dependencies{
			Store:   db.nodes,
			Invites: db.invites,
			Keys:    db.secrets,
			TLSPin: func(ctx context.Context) (string, error) {
				_, pin, err := tunneltls.EnsureCert(ctx, db.secrets)
				return pin, err
			},
			Revision:     p.revision,
			Arch:         runtime.GOARCH,
			ClientOrigin: string(envCfg.ClientOrigin),
			CoreAddr:     coreNodesAddr(string(envCfg.ClientOrigin), envCfg.NodesPort, ""),
		})
		offer, err := mgr.Invite(ctx, name, title, "")
		if err != nil {
			return err
		}
		cmd := offer.InstallCommand
		if windows {
			cmd = offer.WindowsInstallCommand
		} else if android {
			cmd = offer.AndroidInstallURL
		}
		_, err = fmt.Fprintln(p.out, cmd)
		return err
	})
}

func (p program) removeNode(ctx context.Context, rawName string) error {
	return p.withStore(ctx, func(db database) error {
		mgr := nodesmanager.New(nodesmanager.Dependencies{
			Store: db.nodes,
			Keys:  db.secrets,
		})
		return mgr.Remove(ctx, rawName)
	})
}

// keepNodeKey reads the key of the node named text from the standard input to its end, cuts one trailing line break,
// and keeps its hash in the store of secrets; the name is parsed first, then the key. When title is non-empty, it also
// saves the node's display title. When tlsPin is true, it also ensures the nodes TLS certificate exists and prints its
// SPKI pin to stdout.
func (p program) keepNodeKey(ctx context.Context, text, title string, tlsPin bool) error {
	name, err := nodes.ParseName(text)
	if err != nil {
		return err
	}
	line, err := p.line()
	if err != nil {
		return err
	}
	key, err := nodes.ParseKey(line)
	if err != nil {
		return err
	}
	return p.withStore(ctx, func(db database) error {
		if err := provision.NodeKey(ctx, db.secrets, name, key); err != nil {
			return err
		}
		if trimmed := strings.TrimSpace(title); trimmed != "" && db.nodes != nil {
			if err := db.nodes.SetMeta(ctx, name, "", trimmed, nil); err != nil {
				return err
			}
		}
		if !tlsPin {
			return nil
		}
		_, pin, err := tunneltls.EnsureCert(ctx, db.secrets)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(p.out, pin)
		return err
	})
}

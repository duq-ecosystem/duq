package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/duq-ecosystem/duq/internal/environment"
	"github.com/duq-ecosystem/duq/internal/node"
	"github.com/duq-ecosystem/duq/internal/node/host"
	nodevoice "github.com/duq-ecosystem/duq/internal/node/voice"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/release"
)

type config struct {
	Name          nodes.Name `env:"DUQ_NODE_NAME,required,notEmpty"`
	Title         string     `env:"DUQ_NODE_TITLE"`
	CoreAddr      string     `env:"DUQ_NODE_CORE_ADDR,required,notEmpty"`
	Key           nodes.Key  `env:"DUQ_NODE_KEY,required,notEmpty"`
	TLSPin        string     `env:"DUQ_NODE_TLS_PIN"`
	NotifySocket  string     `env:"NOTIFY_SOCKET"`
	WakeDir       string     `env:"DUQ_NODE_WAKE_DIR"`
	WakeThreshold float32    `env:"DUQ_NODE_WAKE_THRESHOLD"`
	OnnxLib       string     `env:"DUQ_NODE_ONNX_LIB"`
}

// node reads the configuration from the environment and runs the node over its tunnel to the core until ctx ends,
// logging to the standard output. The installation it switches is the directory of executable, its links resolved.
func (p program) node(ctx context.Context, executable string) (err error) {
	var cfg config
	if err := environment.Parse(p.env, &cfg); err != nil {
		return err
	}
	self, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return err
	}
	var voiceCfg *node.Voice
	if cfg.WakeDir != "" {
		var closeVoice func() error
		voiceCfg, closeVoice, err = nodevoice.Open(ctx, nodevoice.Config{
			WakeDir:       cfg.WakeDir,
			WakeThreshold: cfg.WakeThreshold,
			OnnxLib:       cfg.OnnxLib,
		})
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, closeVoice()) }()
	}
	conn, err := p.open.dial(cfg.CoreAddr, cfg.TLSPin)
	if err != nil {
		return fmt.Errorf("%s: %w", environment.Name(func(c *config) *string { return &c.CoreAddr }), err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	return node.Run(ctx, conn, node.Node{
		Name: cfg.Name, Title: strings.TrimSpace(cfg.Title), Revision: p.revision, Log: slog.New(slog.NewJSONHandler(p.out, nil)),
		SwitchEngine: host.Installation(filepath.Dir(self)).Switch, TellReady: host.Readiness(cfg.NotifySocket).Ready,
		ReplaceExecutable: host.ReplaceExecutable(self), ReleaseKey: release.Key(), Voice: voiceCfg,
	}, cfg.Key)
}

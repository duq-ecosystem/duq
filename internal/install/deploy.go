package install

import (
	"context"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strings"

	engineadapter "github.com/duq-ecosystem/duq/internal/engine/adapter"
	"github.com/duq-ecosystem/duq/internal/programs"
)

// DeployOptions is what a deployment runs with.
type DeployOptions struct {
	// Dir is the absolute path of the install directory.
	Dir string
	// Out and Err receive what the installation of the deployed program prints.
	Out, Err io.Writer
	Stack    Stack
	Machine  Machine
	// Engines are the engine adapters by name.
	Engines map[string]engineadapter.Adapter
}

// Deploy deploys the commit hash to the install directory: it pulls the commit's image, of the repository that
// DUQ_IMAGE of .env names, replaces the directory's duq with the image's, runs that program's installation without a
// terminal, and verifies that the core and the node report the commit as their version. A DUQ_IMAGE that does not end
// in :<tag> is refused, and so is an installation that needs its owner: both before anything of the directory is
// replaced. The first step that fails ends it. Only a commit of master has a published image, so a commit of no other
// branch gets past the pull.
func Deploy(ctx context.Context, o DeployOptions, hash string) error {
	env, err := installed(o.Dir)
	if err != nil {
		return err
	}
	repository, _, tagged := strings.Cut(path.Base(env[keyImage]), ":")
	if !tagged {
		return fmt.Errorf("%s: does not end in :<tag>: %q", keyImage, env[keyImage])
	}
	image := path.Join(path.Dir(env[keyImage]), repository) + ":" + hash
	if err := o.Machine.Pull(ctx, image); err != nil {
		return err
	}
	if err := Unattended(ctx, o, env[keyEngine]); err != nil {
		return err
	}
	program := filepath.Join(o.Dir, "duq")
	if err := o.Machine.CopyProgram(ctx, o.Err, image, "duq", program); err != nil {
		return err
	}
	if err := o.Machine.Run(ctx, []string{keyImage + "=" + image}, o.Out, o.Err, program, programs.Install); err != nil {
		return err
	}
	return deployed(ctx, o, hash)
}

// deployed verifies that the core and the node of the installation report the commit hash as their version.
func deployed(ctx context.Context, o DeployOptions, hash string) error {
	env, err := installed(o.Dir)
	if err != nil {
		return err
	}
	for _, path := range []string{programs.HealthPath, programs.NodePath(env[keyNodeName])} {
		version, err := o.Machine.Version(ctx, env[keyHTTPPort], path)
		if err != nil {
			return err
		}
		if version != hash {
			return fmt.Errorf("GET %s: version %s, want %s", path, version, hash)
		}
	}
	return nil
}

// Unattended asks the installation on the engine named engine its statuses and returns nil when a run without a
// terminal can install over it: the store of secrets keeps the channel's credential, an owner is paired and the engine
// is signed in. An installation that needs its owner is an error that names what for: an installation without a
// terminal would replace the files of the directory and then fail at the question.
func Unattended(ctx context.Context, o DeployOptions, engine string) error {
	adapter, err := engineAdapter(o.Engines, engine)
	if err != nil {
		return err
	}
	s, err := readStatuses(ctx, o.Stack, engineService(adapter), o.Out, o.Err)
	if err != nil {
		return err
	}
	if !s.kept || !s.owned || !s.signedIn {
		return fmt.Errorf("the installation needs its owner (credential kept: %t, owner paired: %t, engine signed in: %t): "+
			"run the install command on a terminal", s.kept, s.owned, s.signedIn)
	}
	return nil
}

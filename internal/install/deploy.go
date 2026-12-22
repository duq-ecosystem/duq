package install

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/distribution/reference"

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
	image, err := CommitImage(env[keyImage], hash)
	if err != nil {
		return err
	}
	if err := o.Machine.Pull(ctx, image); err != nil {
		return err
	}
	if err := unattended(ctx, o, env[keyEngine]); err != nil {
		return err
	}
	program := filepath.Join(o.Dir, "duq")
	if err := o.Machine.CopyProgram(ctx, o.Err, image, "duq", program); err != nil {
		return err
	}
	if err := o.Machine.Run(ctx, []string{keyImage + "=" + image}, o.Out, o.Err, program, programs.Install); err != nil {
		return err
	}
	if env, err = installed(o.Dir); err != nil {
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

// CommitImage returns the image of the commit hash in the repository that image, a value of DUQ_IMAGE, names: the one
// place that decides the form of DUQ_IMAGE. An image that is not a repository and a tag, and nothing more, is refused.
func CommitImage(image, hash string) (string, error) {
	parsed, err := reference.Parse(image)
	if err != nil {
		return "", fmt.Errorf("%s: %q: %w", keyImage, image, err)
	}
	tagged, ok := parsed.(reference.NamedTagged)
	if _, pinned := parsed.(reference.Digested); !ok || pinned {
		return "", fmt.Errorf("%s: does not end in :<tag>: %q", keyImage, image)
	}
	commit, err := reference.WithTag(reference.TrimNamed(tagged), hash)
	if err != nil {
		return "", fmt.Errorf("the commit %q: %w", hash, err)
	}
	return commit.String(), nil
}

// unattended asks the installation on the engine named engine what Duq keeps and returns nil when a run without a
// terminal can install over it: the store of secrets keeps the channel's credential, an owner is paired and the
// sign-in of the engine is kept, when its adapter keeps one. It asks no system outside Duq. An installation that needs
// its owner is an error that names what for: an installation without a terminal would replace the files of the
// directory and then fail at the question.
func unattended(ctx context.Context, o DeployOptions, engine string) error {
	adapter, err := engineadapter.Named(o.Engines, engine)
	if err != nil {
		return err
	}
	s, err := readStatuses(ctx, o.Stack, adapter, false, o.Out, o.Err)
	if err != nil {
		return err
	}
	facts := fmt.Sprintf("credential kept: %t, owner paired: %t", s.kept, s.owned)
	if adapter.Credentials {
		facts += fmt.Sprintf(", sign-in kept: %t", s.signedIn)
	}
	if !s.kept || !s.owned || !s.signedIn {
		return fmt.Errorf("the installation needs its owner (%s): run the install command on a terminal", facts)
	}
	return nil
}

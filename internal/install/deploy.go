package install

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// Deploy deploys the commit hash to the install directory: it pulls the commit's image, of the repository that
// DUQ_IMAGE of .env names, replaces the directory's duq with the image's, runs that program's installation without a
// terminal, and verifies that the core and the node report the commit as their version. The first step that fails
// ends it. Only a commit of master has a published image, so a commit of no other branch gets past the pull.
func Deploy(ctx context.Context, o Options, release Release, hash string) error {
	env, err := installed(o.Dir)
	if err != nil {
		return err
	}
	image := env[keyImage]
	if i := strings.LastIndex(image, ":"); i >= 0 {
		image = image[:i]
	}
	image += ":" + hash
	if err := release.Pull(ctx, image); err != nil {
		return err
	}
	program := filepath.Join(o.Dir, "duq")
	if err := release.CopyProgram(ctx, image, program); err != nil {
		return err
	}
	if err := release.Program(ctx, []string{keyImage + "=" + image}, o.Out, o.Err, program, "install", "--dir", o.Dir); err != nil {
		return err
	}
	if env, err = installed(o.Dir); err != nil {
		return err
	}
	for _, path := range []string{"/health", "/nodes/" + env[keyNodeName]} {
		version, err := release.Version(ctx, local+env[keyHTTPPort]+path)
		if err != nil {
			return err
		}
		if version != hash {
			return fmt.Errorf("GET %s: version %s, want %s", path, version, hash)
		}
	}
	return nil
}

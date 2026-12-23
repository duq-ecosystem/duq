package install

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// keyProjectName is the variable of the name of the installation's Compose project.
const keyProjectName = "COMPOSE_PROJECT_NAME"

// refuseTakenProject reads the names of the machine's Compose projects and ends a new installation whose project name
// is one of them: Docker Compose knows a project by its name alone, so the installation would join that project.
func refuseTakenProject(ctx context.Context, o Options, name string) error {
	return o.Screen.Step(ctx, "Compose project", func(ctx context.Context, _, stderr io.Writer) error {
		var projects bytes.Buffer
		if err := o.Stack.Compose(ctx, "", []string{"ls", "--all", "--quiet"}, &projects, stderr); err != nil {
			return err
		}
		if slices.Contains(strings.Fields(projects.String()), name) {
			return fmt.Errorf("%s: the Compose project %s already exists on this machine, and without its .env the keys of its installation are lost; "+
				"run the install command with %s set to another name",
				keyProjectName, name, keyProjectName)
		}
		return nil
	})
}

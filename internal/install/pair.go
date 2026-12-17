package install

import (
	"context"
	"io"
)

// pairOwner asks the core's container whether an owner is paired and, when none is, pairs one there: by the owner
// identifier of the existing .env in the old owner variable of the default channel, oldOwner, when it names one,
// otherwise by the dialogue of duq pair on the installer's
// terminal. The question is the step that brings the database and the bus up: Docker Compose starts them for the
// container.
func pairOwner(ctx context.Context, o Options, existing map[string]string, oldOwner string) error {
	var paired bool
	err := o.Screen.Step(ctx, "Database and bus", func(ctx context.Context, stdout, stderr io.Writer) error {
		var err error
		paired, err = done(ctx, o, compose(o, "run", "--rm", "-T", "duq", "pair", "--status"), stdout, stderr)
		return err
	})
	if err != nil || paired {
		return err
	}
	return dialogue(ctx, o, pairing(existing, oldOwner))
}

// pairing returns the command that pairs the owner for the variables of the existing .env, whose owner identifier of an
// installation made before the owner was kept in the database is in oldOwner; empty for a channel without one. The
// installer reads that variable from the existing .env only and does not write it.
func pairing(existing map[string]string, oldOwner string) []string {
	if id := existing[oldOwner]; oldOwner != "" && id != "" && id != "0" {
		return []string{"duq", "pair", "--external-id", id}
	}
	return []string{"duq", "pair"}
}

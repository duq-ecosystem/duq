package install

import (
	"context"
	"io"
)

// keyOldOwner is the variable in which an installation made before the owner was kept in the database names the
// Telegram identifier of its owner. The installer reads it from the existing .env only, to pair that owner, and does
// not write it.
const keyOldOwner = "DUQ_TELEGRAM_OWNER_ID"

// pairOwner asks the core's container whether an owner is paired and, when none is, pairs one there: by the owner
// identifier of the existing .env when it names one, otherwise by the dialogue of duq pair on the installer's
// terminal. The question is the step that brings the database and the bus up: Docker Compose starts them for the
// container.
func pairOwner(ctx context.Context, o Options, existing map[string]string) error {
	var paired bool
	err := o.Screen.Step(ctx, "Database and bus", func(ctx context.Context, stdout, stderr io.Writer) error {
		var err error
		paired, err = done(ctx, o, compose(o, "run", "--rm", "-T", "duq", "pair", "--status"), stdout, stderr)
		return err
	})
	if err != nil || paired {
		return err
	}
	return dialogue(ctx, o, pairing(existing))
}

// pairing returns the command that pairs the owner for the variables of the existing .env.
func pairing(existing map[string]string) []string {
	if id := existing[keyOldOwner]; id != "" && id != "0" {
		return []string{"duq", "pair", "--external-id", id}
	}
	return []string{"duq", "pair"}
}

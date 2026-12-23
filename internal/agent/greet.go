package agent

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
)

// versionNote is the text of the input of a version: the version twice, then the notes of the versions it tells
// about.
//
//go:embed version.md
var versionNote string

// greeter greets the owner on the version the core runs.
type greeter struct {
	version Version
	place   place
	ledger  *ledger
}

// greet appends to the journal the input of the owner of the version, addressed to the owner's account in the default
// channel, whose text gives the model the notes of every version after the last one greeted. A version the journal
// holds an input of was greeted: nothing is appended for it, so the owner is greeted once on a version.
func (g *greeter) greet(ctx context.Context) error {
	if g.ledger.greeted(g.version.Name) {
		return nil
	}
	notes, err := g.version.Notes(g.ledger.lastGreeted())
	if err != nil {
		return err
	}
	told := make([]string, 0, len(notes))
	for _, n := range notes {
		told = append(told, fmt.Sprintf("Version %s:\n%s\n", n.Version, n.Text))
	}
	text := fmt.Sprintf(versionNote, g.version.Name, g.version.Name, strings.Join(told, "\n"))
	return g.ledger.put(ctx, versionOrigin+g.version.Name, g.place.input(kindVersion, text))
}

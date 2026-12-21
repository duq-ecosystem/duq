package agent

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// versionNote is the text of the input of a version: the version twice, then the notes of the versions it tells
// about.
//
//go:embed version.md
var versionNote string

// greeter greets the owner on the version the core runs.
type greeter struct {
	version Version
	place   *place
	ledger  *ledger
}

// greet appends to the journal the input of the owner of the version, addressed to the owner's account in the default
// channel, whose text gives the model the notes of every version after the last one greeted. The journal keeps one
// input of an origin, so the owner is greeted once on a version.
func (g *greeter) greet(ctx context.Context) error {
	notes, err := g.version.Notes(g.ledger.state.lastVersion)
	if err != nil {
		return err
	}
	var told strings.Builder
	for i, n := range notes {
		if i > 0 {
			told.WriteString("\n")
		}
		fmt.Fprintf(&told, "Version %s:\n%s\n", n.Version, n.Text)
	}
	text := fmt.Sprintf(versionNote, g.version.Name, g.version.Name, told.String())
	return g.ledger.put(ctx, versionOrigin+g.version.Name, inputData{
		Kind:    kindVersion,
		Channel: g.place.channel,
		Address: g.place.address,
		User:    g.place.owner,
		Message: dialog.TextMessage(dialog.User, text),
	})
}

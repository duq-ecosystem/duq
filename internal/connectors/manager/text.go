package manager

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// unchecked is the mark of a server that is not shipped with Duq, which the project did not check: on its line in a
// search and on the card of its connection.
const unchecked = "not checked by Duq"

// nothingAsks is the answer to a key no connector waits for.
const nothingAsks = "Nothing asks for a key."

// serverLine returns the line of a server in a search, which ends with its marks, each in brackets.
func serverLine(name, title, description string, marks ...string) string {
	var line strings.Builder
	line.WriteString(name + " — " + title + ": " + description)
	for _, mark := range marks {
		line.WriteString(" (" + mark + ")")
	}
	return line.String()
}

// title returns the title of the registry entry e, or its name when it has none.
func title(e connectors.Entry) string {
	if e.Title == "" {
		return e.Name
	}
	return e.Title
}

// toolCount returns the number of tools with its noun: "1 tool", or "<n> tools" for every other number.
func toolCount(n int) string {
	if n == 1 {
		return "1 tool"
	}
	return strconv.Itoa(n) + " tools"
}

// states returns the states of a tool as "asks, free or off".
func states() string {
	names := make([]string, 0, len(connectors.States()))
	for _, s := range connectors.States() {
		names = append(names, string(s))
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " or " + names[last]
}

// formatSearch turns the result of Search into text for the chat and the model.
func formatSearch(offers []connectors.Offer, warning, query string) string {
	var lines []string
	for _, o := range offers {
		var marks []string
		if o.Package != "" {
			marks = append(marks, o.Package)
		}
		if o.NeedsKey {
			marks = append(marks, "needs a key")
		}
		if !o.Checked {
			marks = append(marks, unchecked)
		}
		lines = append(lines, serverLine(o.Name, o.Title, o.Description, marks...))
	}
	if warning != "" {
		lines = append(lines, warning)
	}
	if len(lines) == 0 {
		return `Nothing found for "` + query + `".`
	}
	return strings.Join(lines, "\n")
}

// formatOutcome turns the result of Connect, Key, or Refresh into text, and when outside the client sends the owner
// a client button if the connector waits for a key or a sign-in.
func (m *Manager) formatOutcome(ctx context.Context, o connectors.Outcome, err error) (string, error) {
	if err != nil {
		var refusal connectors.ActionRefusalError
		if errors.As(err, &refusal) {
			return refusal.Text, nil
		}
		return "", err
	}
	switch o.State {
	case "waits for a key":
		if m.sendClient != nil {
			needs, also := " needs a key", ""
			if unplaced(o.Connector) {
				needs, also = " needs its connection link", " The owner may send the link in the chat too."
			}
			m.sendClient(ctx, o.Connector.Title+needs+": "+o.Asks, "Open Duq", "/#/connectors/"+o.Connector.Name)
			return o.Connector.Title + needs + ". Duq showed the owner where to give it." + also, nil
		}
	case "waits for a sign-in":
		if m.sendClient != nil {
			m.sendClient(ctx, o.Connector.Title+" asks for a sign-in.", "Open Duq", "/#/connectors/"+o.Connector.Name)
		}
	}
	return o.Text, nil
}

// formatSetTools turns the result of SetTools into text.
func formatSetTools(c connectors.Connector, toolsCount int, state string, err error) (string, error) {
	if err != nil {
		var refusal connectors.ActionRefusalError
		if errors.As(err, &refusal) {
			return refusal.Text, nil
		}
		return "", err
	}
	return fmt.Sprintf("%s: %s set to %s.", c.Title, toolCount(toolsCount), state), nil
}

// formatRemove turns the result of Remove into text.
func formatRemove(c connectors.Connector, err error) (string, error) {
	if err != nil {
		var refusal connectors.ActionRefusalError
		if errors.As(err, &refusal) {
			return refusal.Text, nil
		}
		return "", err
	}
	return c.Title + " is removed.", nil
}

// formatRemoveAccount turns the result of RemoveAccount into text.
func formatRemoveAccount(c connectors.Connector, account string, err error) (string, error) {
	if err != nil {
		var refusal connectors.ActionRefusalError
		if errors.As(err, &refusal) {
			return refusal.Text, nil
		}
		return "", err
	}
	return fmt.Sprintf("Account %s is disconnected from %s.", account, c.Title), nil
}

func formatAccounts(accounts []string, defaultAccount string) string {
	marked := make([]string, 0, len(accounts))
	for _, a := range accounts {
		if a == defaultAccount {
			marked = append(marked, a+" (default)")
		} else {
			marked = append(marked, a)
		}
	}
	return strings.Join(marked, ", ")
}

func formatAccountLine(accounts []string, defaultAccount string) string {
	return "  accounts: " + formatAccounts(accounts, defaultAccount)
}

func accountGroupNote(accounts []string, defaultAccount string) string {
	if len(accounts) == 0 {
		return ""
	}
	return "accounts: " + formatAccounts(accounts, defaultAccount)
}

func joinAccountInstructions(upstream, accountSummary string) string {
	if accountSummary == "" {
		return upstream
	}
	acctInst := "Connected accounts: " + accountSummary +
		`. Pass optional "account" in tool arguments to choose which account a tool runs as.`
	if trimmed := strings.TrimSpace(upstream); trimmed != "" {
		return trimmed + "\n" + acctInst
	}
	return acctInst
}

// formatList turns the result of List into text.
func formatList(list []connectors.ConnectorStatus) string {
	if len(list) == 0 {
		return "No MCP server is connected."
	}
	var lines []string
	for _, s := range list {
		c := s.Connector
		line := c.Name + " — " + c.Title + ", " + place(c)
		if s.State != "" && s.State != "connected" {
			line += ", " + s.State
		}
		if s.Error != "" {
			line += ", did not answer: " + s.Error
		}
		lines = append(lines, line)
		if len(s.Accounts) > 0 {
			lines = append(lines, formatAccountLine(s.Accounts, s.DefaultAccount))
		}
		if s.Taken != "" {
			lines = append(lines, "  takes by /key: "+s.Taken)
		}
		for _, t := range s.Tools {
			lines = append(lines, "  "+t.Name+": "+string(t.State))
		}
		for _, l := range s.Left {
			lines = append(lines, "  "+l.Name+": not offered, "+l.Why)
		}
	}
	return strings.Join(lines, "\n")
}

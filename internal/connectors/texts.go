package connectors

import (
	"errors"
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/connectors/public"
)

// The texts Duq tells the owner of the connectors, each built here from the values of an action.

// told returns the error of a server, of the registry or of an authorization server as the text told of it to the
// owner: as Duq shows a server's text.
func told(err error) string {
	return shown(err.Error())
}

// names returns the names joined by commas, or none when there is none.
func names(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return strings.Join(list, ", ")
}

// notCheckedLine is the mark of the line of a server in a search that is not of the list shipped with Duq.
const notCheckedLine = " (not checked by Duq)"

// notCheckedCard is the mark of the card of a connection of a server that is not of the list shipped with Duq.
const notCheckedCard = "Not checked by Duq."

// searchText is the answer of a search for the query that found what found holds.
func searchText(query string, found catalogue) string {
	var lines []string
	for _, f := range found.shipped {
		lines = append(lines, serverLine(f.Name, f.Title, f.Description))
	}
	if found.failed != nil {
		lines = append(lines, "The registry did not answer: "+told(found.failed))
	}
	for _, o := range found.offers {
		lines = append(lines, offerLine(o))
	}
	if len(lines) == 0 {
		return `Nothing found for "` + query + `".`
	}
	return strings.Join(lines, "\n")
}

// serverLine returns the line of a server in a search.
func serverLine(name, title, description string) string {
	return name + " — " + title + ": " + description
}

// offerLine returns the line of the offer o of the registry in a search, marked when it needs a key, and as not
// checked.
func offerLine(o offer) string {
	line := serverLine(o.Name, o.Title, o.Description)
	if needsKey(o.Headers) {
		line += " (needs a key)"
	}
	return line + notCheckedLine
}

// didNotConnectText is the answer about the server that failed before it connected.
func didNotConnectText(server string, err error) string {
	return server + " did not connect: " + told(err)
}

// notOfferedText is the answer about the server of the registry Duq does not offer.
func notOfferedText(server string) string {
	return didNotConnectText(server, errors.New(server+" is not an active server with a remote address"))
}

// notAddressText is the answer about the server whose address Duq does not connect to, refused with err: a
// public.FlawError, told as the reason of its flaw, or the error of an address that does not parse.
func notAddressText(server string, err error) string {
	reason := err.Error()
	var flawed public.FlawError
	if errors.As(err, &flawed) {
		reason = flawReason(flawed.Flaw)
	}
	return server + " is not an address Duq connects to: " + reason
}

// flawReason is why an address with the flaw is not one Duq connects to. A flaw without a reason is a defect.
func flawReason(flaw public.Flaw) string {
	switch flaw {
	case public.NotASCII:
		return "it has a character that is not ASCII"
	case public.NotHTTPS:
		return "it is not https"
	case public.NoHost:
		return "it has no host"
	case public.Zone:
		return "it has a zone"
	case public.UserInformation:
		return "it has user information"
	case public.Query:
		return "it has a query"
	case public.Fragment:
		return "it has a fragment"
	default:
		panic(fmt.Sprintf("the address flaw %d has no reason", flaw))
	}
}

// noNameText is the answer about the server whose connector's name would be empty.
func noNameText(server string) string {
	return server + " cannot be kept: it has no name Duq can use."
}

// takenText is the answer about the server whose connector's name, name, is taken.
func takenText(server, name string) string {
	return server + " cannot be kept: the name " + name + " is taken."
}

// unfillableText is the answer about the server titled title whose required header name has more than one value to
// fill.
func unfillableText(title, header string) string {
	return title + " declares the header " + header + " with more than one value to fill; Duq does not connect it."
}

// alreadyConnectedText is the answer about the connector titled title that is connected.
func alreadyConnectedText(title string) string {
	return title + " is already connected."
}

// needsKeyText is the answer about the connector c whose header h waits for the owner's key.
func needsKeyText(c Connector, h Header) string {
	return fmt.Sprintf("%s needs a key: %s. The owner sends: /key %s <key>",
		c.Title, strings.TrimSuffix(h.Description, "."), c.Name)
}

// noPublicAddressText is the answer about the server titled title that asks for a sign-in Duq cannot give without a
// public address.
func noPublicAddressText(title string) string {
	return title + " asks for a sign-in. Duq needs a public address for it: run the install command again and give one."
}

// noSignInTransportText is the answer about the server titled title that asks for a sign-in over a transport Duq
// cannot sign in over.
func noSignInTransportText(title string) string {
	return title + " asks for a sign-in over a transport Duq cannot sign in over."
}

// connectedText is the answer about the connector c connected with the tools kept, leaving out the tools left.
func connectedText(c Connector, kept []Tool, left leftOut) string {
	text := []string{c.Title + " is connected as " + c.Name + "."}
	for _, t := range kept {
		text = append(text, t.Name+": "+shown(t.Description))
	}
	text = append(text, leftOutLines(left)...)
	text = append(text, "Every tool asks the owner before it runs.")
	return strings.Join(text, "\n")
}

// leftOutNames is the most names of tools left out that a text names; past it the text counts them.
const leftOutNames = 10

// leftOutLines returns the lines of what is left out of the tools of a server: the tools read and left out, each as
// Duq shows it, cut at toolNameLength characters, or their count when there are more than leftOutNames; and, when the
// reading stopped before the server's list ended, unreadLine.
func leftOutLines(left leftOut) []string {
	var lines []string
	switch {
	case len(left.names) > leftOutNames:
		lines = append(lines, fmt.Sprintf("Left out: %d tools", len(left.names)))
	case len(left.names) > 0:
		listed := make([]string, 0, len(left.names))
		for _, name := range left.names {
			name = shown(name)
			if short := cut(name, toolNameLength); short != name {
				name = short + "…"
			}
			listed = append(listed, name)
		}
		lines = append(lines, "Left out: "+strings.Join(listed, ", "))
	}
	if left.unread {
		lines = append(lines, unreadLine)
	}
	return lines
}

// unreadLine is the line of a server whose tools Duq stopped reading before its list ended.
const unreadLine = "The server lists more tools than Duq reads."

// notConnectedText is the answer about the connector name that is not kept.
func notConnectedText(name string) string {
	return "No MCP server is connected as " + name + "."
}

// noStateText is the answer about the state that is not one.
func noStateText(state string) string {
	return "There is no state " + state + ": a tool asks, is free or is off."
}

// noToolText is the answer about the connector titled title that has no tool name.
func noToolText(title, name string) string {
	return title + " has no tool " + name + "."
}

// toolsSetText is the answer about the n tools of the connector titled title set to the state.
func toolsSetText(title string, n int, state State) string {
	return fmt.Sprintf("%s: %d tools set to %s.", title, n, state)
}

// didNotAnswerText is the answer about the server of the connector titled title that failed with err.
func didNotAnswerText(title string, err error) string {
	return title + " did not answer: " + told(err)
}

// refreshedText is the answer about the connector titled title whose tools read made made, leaving out left.
func refreshedText(title string, made merged, left leftOut) string {
	text := fmt.Sprintf("%s: new %s; changed %s; gone %s.", title, names(made.added), names(made.changed), names(made.gone))
	return strings.Join(append([]string{text}, leftOutLines(left)...), "\n")
}

// removedText is the answer about the connector titled title that is removed.
func removedText(title string) string {
	return title + " is removed."
}

// listed is a connector as the list tells it: its tools, and whether it waits for a key.
type listed struct {
	connector Connector
	waits     bool
	tools     []Tool
}

// listText is the answer of the list of the connectors.
func listText(list []listed) string {
	if len(list) == 0 {
		return "No MCP server is connected."
	}
	var lines []string
	for _, l := range list {
		c := l.connector
		line := c.Name + " — " + c.Title + ", " + c.URL
		switch {
		case l.waits:
			line += ", waits for a key"
		case !c.Connected:
			line += ", waits for a sign-in"
		}
		lines = append(lines, line)
		for _, t := range l.tools {
			lines = append(lines, "  "+t.Name+": "+string(t.State))
		}
	}
	return strings.Join(lines, "\n")
}

// nothingAsks is the answer to a key no connector waits for.
const nothingAsks = "Nothing asks for a key."

// keyUsage is the usage of the command key.
const keyUsage = "/key <name> <key> — give a server the key it waits for"

// connectorsUsage is the usage of the command connectors, one line per form.
const connectorsUsage = "/connectors — list the connected servers with their tools\n" +
	"/connectors refresh <name> — read the tools of a server again\n" +
	"/connectors remove <name> — remove a server\n" +
	"/connectors <name> <state> — set every tool of a server to asks, free or off\n" +
	"/connectors <name> <tool> <state> — set one tool of a server to asks, free or off"

// signInLinkText is the answer about the server titled title that asks for a sign-in at its connection, with the
// link the owner opens.
func signInLinkText(title, link string) string {
	return title + " asks for a sign-in. The owner opens: " + link
}

// signInAgainLinkText is the answer about the connected server titled title that asks for a sign-in again, with the
// link the owner opens.
func signInAgainLinkText(title, link string) string {
	return title + " asks for a sign-in again. The owner opens: " + link
}

// signedInText is the answer about the server titled title signed in to again.
func signedInText(title string) string {
	return title + " is signed in."
}

// notSignedInText is the answer about the server titled title that did not sign in, for the reason.
func notSignedInText(title, reason string) string {
	return title + " did not sign in: " + reason
}

// notOurLinkReason is why a sign-in whose authorization link is not one Duq gives did not sign in; nothing of the
// link is told.
const notOurLinkReason = "its sign-in link is not one Duq gives."

// endedText is the end of the sign-in to the server titled title whose session ended as e: the refusal of the
// authorization server, a link whose time passed, the error, or the text of its purpose.
func endedText(title string, e ending) string {
	var refused deniedError
	switch {
	case errors.As(e.cause, &refused):
		return notSignedInText(title, refused.Error())
	case errors.Is(e.cause, errNotOurLink):
		return notSignedInText(title, notOurLinkReason)
	case e.err != nil && e.linked && errors.Is(e.cause, errExpired):
		return linkExpiredText(title)
	case e.err != nil:
		return notSignedInText(title, told(e.err))
	}
	return e.text
}

// linkExpiredText is the answer about the server titled title whose sign-in link passed its time.
func linkExpiredText(title string) string {
	return title + " was not signed in to: the link is no longer good. Ask Duq to connect it again."
}

// removedReason is why a sign-in whose connector is removed ended.
const removedReason = "the connector is removed"

// notStartedReason is why a sign-in that gave no link in time ended.
const notStartedReason = "its sign-in did not start in time"

// deniedReason is why a sign-in the authorization server refused with the code ended.
func deniedReason(code string) string {
	return "the service refused: " + code
}

// linkGonePage is the page of a sign-in link that is no longer good.
const linkGonePage = "This sign-in link is no longer good. Ask Duq to connect the server again."

// signedInPage is the page of a sign-in that is done.
const signedInPage = "Signed in. Return to the chat with Duq."

// notSignedInPage is the page of a sign-in the authorization server refused with err.
func notSignedInPage(err error) string {
	return "Not signed in: " + err.Error() + ". Return to the chat with Duq."
}

// connectCardText is the card of the connection of the resolved server r: its connector, the headers it asks the
// owner for, and the mark of a server that is not checked.
func connectCardText(r resolved) string {
	c := r.connector
	card := "Connect " + c.Title + " — " + c.URL + " (" + c.Transport + ")"
	if asked := askedNames(c); len(asked) > 0 {
		card += "\nAsks for: " + strings.Join(asked, ", ")
	}
	if !r.checked {
		card += "\n" + notCheckedCard
	}
	return card
}

// setToolsCardText is the card of the setting of the tools names of the connector titled title to the state.
func setToolsCardText(title string, names []string, state State) string {
	return title + ": set " + strings.Join(names, ", ") + " to " + string(state)
}

// serverCardText is the card of a call of the tool t of the connector titled title at host: the connector, its host
// and the tool, then the first line of the server's description, as Duq shows it.
func serverCardText(title, host string, t Tool) string {
	return title + " (" + host + "): " + t.Name + "\n" + shown(t.Description)
}

// noToolsToSetText is the refusal of a setting of the tools of the connector titled title, which has none.
func noToolsToSetText(title string) string {
	return title + " has no tools to set."
}

// notPreparedText is the result of an approved call that its preparation did not write: one the gate of an earlier
// version of Duq recorded.
const notPreparedText = "Ask again: this call was prepared by an earlier version of Duq."

// goneToolText is the result of a call of the tool name that is no tool of Duq any more.
func goneToolText(name string) string {
	return name + " is not a tool of Duq any more."
}

// tooLargeText is the result of a call of the server of the connector titled title that answered with more than
// limit bytes.
func tooLargeText(title string, limit int64) string {
	return fmt.Sprintf("%s answered with more than %d bytes", title, limit)
}

// notObjectReason is what is wrong with arguments that are not a JSON object.
const notObjectReason = "the arguments are not a JSON object"

// notTakenReason is what is wrong with arguments that hold the key a tool does not take.
func notTakenReason(key string) string {
	return "it does not take " + key
}

// notOfTypeReason is what is wrong with arguments whose key holds a value of another type than its schema declares.
func notOfTypeReason(key string) string {
	return key + " is not of the type its schema declares"
}

// missingReason is what is wrong with arguments that lack the key a tool requires, or give it empty.
func missingReason(key string) string {
	return key + " is missing or empty"
}

// wrongArgumentsText is the refusal of a call of the tool that takes the arguments takes, for what is wrong.
func wrongArgumentsText(tool string, takes []string, what string) string {
	listed := "no arguments"
	if len(takes) > 0 {
		listed = strings.Join(takes, ", ")
	}
	return tool + " takes " + listed + "; " + what + "."
}

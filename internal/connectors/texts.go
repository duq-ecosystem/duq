package connectors

import (
	"errors"
	"strings"
	"unicode"
)

// refusal is the error of an action Duq refuses: its text is the action's answer to the owner.
type refusal struct {
	text string
}

func (r refusal) Error() string {
	return r.text
}

// answer returns the answer of an action that ended with text and err: the text of a refusal and no error, or text and
// err as they are.
func answer(text string, err error) (string, error) {
	var r refusal
	if errors.As(err, &r) {
		return r.text, nil
	}
	return text, err
}

// told returns the error of a server, of the registry or of an authorization server as the text told of it to the
// owner: as Duq shows a server's text.
func told(err error) string {
	return shown(err.Error())
}

// didNotConnectText is the answer about the server that failed before it connected.
func didNotConnectText(server string, err error) string {
	return server + " did not connect: " + told(err)
}

// notOfferedText is the answer about the server of the registry Duq does not offer.
func notOfferedText(server string) string {
	return didNotConnectText(server, errors.New(server+" is not an active server with a remote address"))
}

// notAddressText is the answer about the server whose address Duq does not connect to, for the reason.
func notAddressText(server string, reason error) string {
	return server + " is not an address Duq connects to: " + reason.Error()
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

// shownLength is the most characters of a text of a server or of the registry Duq shows in a line.
const shownLength = 200

// shown returns a text of a server or of the registry as Duq shows it to the owner: its first line, without the runes
// of the Unicode categories Cc, Cf, Zl and Zp, cut at shownLength characters.
func shown(text string) string {
	first, _, _ := strings.Cut(text, "\n")
	return cut(strings.Map(func(r rune) rune {
		if !plainRune(r) {
			return -1
		}
		return r
	}, first), shownLength)
}

// cut returns s cut at n characters.
func cut(s string, n int) string {
	if runes := []rune(s); len(runes) > n {
		return string(runes[:n])
	}
	return s
}

// plain reports whether the text holds no rune of the Unicode categories Cc, Cf, Zl and Zp, so that it is shown as it
// is.
func plain(text string) bool {
	return !strings.ContainsFunc(text, func(r rune) bool { return !plainRune(r) })
}

// plainRune reports whether the rune r is of none of the Unicode categories Cc, Cf, Zl and Zp: a control, a format
// character, a line separator or a paragraph separator.
func plainRune(r rune) bool {
	return !unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

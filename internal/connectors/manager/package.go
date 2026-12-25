package manager

import (
	"regexp"
	"slices"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// runnable returns the package of the registry entry e that Duq runs: the first, one of PyPI before one of npm, whose
// program speaks MCP over its standard streams and whose every required argument has a value or is a switch; and
// whether it has one.
func runnable(e connectors.Entry) (connectors.Published, bool) {
	for _, kind := range []string{connectors.PyPI, connectors.NPM} {
		i := slices.IndexFunc(e.Packages, func(p connectors.Published) bool {
			return p.Type == kind && p.Transport == connectors.Stdio && !slices.ContainsFunc(p.Arguments, func(a connectors.Argument) bool {
				return a.Required && !constant(a.Value) && !starts(a)
			})
		})
		if i >= 0 {
			return e.Packages[i], true
		}
	}
	return connectors.Published{}, false
}

// constant reports whether a declared value is given as it is: it is not empty and has no placeholder.
func constant(value string) bool {
	return value != "" && !placeholder.MatchString(value)
}

// transportSwitch matches the name of a switch that has a program speak MCP over its standard streams.
var transportSwitch = regexp.MustCompile(`^--?(mcp|stdio)(-(mcp|stdio))*$`)

// starts reports whether a, an argument without a value, is a switch its program is started with: a required one that
// is true or false, or one named by the transport.
func starts(a connectors.Argument) bool {
	return a.Value == "" && a.Name != "" && (a.Required && a.Boolean || transportSwitch.MatchString(a.Name))
}

// arguments returns what the program of the package is given: every argument with a value, a named one as its name
// and then its value, and the name of every switch it is started with.
func arguments(p connectors.Published) []string {
	var out []string
	for _, a := range p.Arguments {
		switch {
		case starts(a):
			out = append(out, a.Name)
		case !constant(a.Value):
		case a.Name != "":
			out = append(out, a.Name, a.Value)
		default:
			out = append(out, a.Value)
		}
	}
	return out
}

// same reports whether the connectors are of one server: one address, or one package, whatever its version.
func same(a, b connectors.Connector) bool {
	if a.Package == nil || b.Package == nil {
		return a.Package == b.Package && a.URL == b.URL
	}
	return a.Package.Type == b.Package.Type && a.Package.Identifier == b.Package.Identifier
}

// place returns where the server of the connector is, as the owner reads it: its address, or the package Duq runs.
func place(c connectors.Connector) string {
	switch {
	case unplaced(c):
		return "by your connection link"
	case c.Package == nil:
		return c.URL
	}
	return "runs beside Duq: " + c.Package.Type + " " + c.Package.Identifier + " " + c.Package.Version
}

// unplaced reports whether c has neither an address nor a package: it waits for the connection link of the owner's own
// server.
func unplaced(c connectors.Connector) bool {
	return c.URL == "" && c.Package == nil
}

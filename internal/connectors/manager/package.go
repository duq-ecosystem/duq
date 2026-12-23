package manager

import (
	"slices"

	"github.com/duq-ecosystem/duq/internal/connectors"
)

// runnable returns the package of the registry entry e that Duq runs: the first, one of PyPI before one of npm, whose
// program speaks MCP over its standard streams and whose every required argument has a value; and whether it has one.
func runnable(e connectors.Entry) (connectors.Published, bool) {
	for _, kind := range []string{connectors.PyPI, connectors.NPM} {
		i := slices.IndexFunc(e.Packages, func(p connectors.Published) bool {
			return p.Type == kind && p.Transport == connectors.Stdio && !slices.ContainsFunc(p.Arguments, func(a connectors.Argument) bool {
				return a.Required && !constant(a.Value)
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

// arguments returns what the program of the package is given: every argument with a value, a named one as its name
// and then its value.
func arguments(p connectors.Published) []string {
	var out []string
	for _, a := range p.Arguments {
		if !constant(a.Value) {
			continue
		}
		if a.Name != "" {
			out = append(out, a.Name)
		}
		out = append(out, a.Value)
	}
	return out
}

// variables returns the variables of the package as the headers of its connector: one with a value is required, so
// that it is given.
func variables(p connectors.Published) []connectors.Header {
	out := slices.Clone(p.Variables)
	for i, v := range out {
		out[i].Required = v.Required || constant(v.Value)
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
	if c.Package == nil {
		return c.URL
	}
	return "runs beside Duq: " + c.Package.Type + " " + c.Package.Identifier + " " + c.Package.Version
}

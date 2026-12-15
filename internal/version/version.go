// Package version holds the build revision of the programs.
package version

// Revision is the commit the programs were built from. The build sets it with
// -ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=<revision>"; it has no default.
var Revision string //nolint:gochecknoglobals // The linker sets it; a constant cannot be set by -X.

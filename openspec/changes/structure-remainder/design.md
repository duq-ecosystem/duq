## Context

`nodes.NamePattern` is a string constant; each of four packages compiles it with `regexp.MustCompile` into a
variable of its own. The tests of the secrets and of `cmd/duq` use the literal `channel/telegram`.
`internal/connectors/manager.go` has 500 lines of code and `internal/engine/native/native.go` 494.

## Goals / Non-Goals

**Goals:** one source of the check of a node's name; no test outside the Telegram adapter names it; one role per
file in the two packages.

**Non-Goals:** any change of behaviour, of a text, or of the number of lines of working code upwards.

## Decisions

### D-1. One check of a node's name

`internal/nodes` gains

```go
// ValidName reports whether name is the name of a node.
func ValidName(name string) bool
```

over one unexported compiled expression of `NamePattern`. `NamePattern` stays exported: `cmd/duq-node` prints it in
its error. `internal/nodes/link`, `internal/api`, `cmd/duq` and `cmd/duq-node` call `nodes.ValidName` and lose
their variables and the import of `regexp`.

### D-2. The tests name no adapter

- `internal/secrets/postgres/seal_test.go`, `test/integration/secrets_test.go` and
  `internal/credentials/store/store_test.go`: the name of the secret becomes `channel/example`, or for the engine's
  credentials a name of the form the code under test builds from the engine it is given.
- `cmd/duq/credential_test.go` and `cmd/duq/main_test.go`: the name is built from the channel the test configures,
  taken from `internal/channel/registry`, by one helper of the test package.

### D-3. One role per file

Pure moves inside the package, no line of code changed:

- `internal/connectors`: `manager.go` keeps the `Manager` and the owner's actions; `access.go` takes how a server
  is reached (`keys`, `headers`, `server`, `grant`, `oauth`, `keep`, `grantName`, `secretName`, `waiting`, `fill`,
  `drop`); `text.go` takes the functions that only build a text (`serverLine`, `title`, `notConnected`, `names`,
  `compare`). A function that the list above misplaces by its callers goes where its only caller is.
- `internal/engine/native`: `native.go` keeps the adapter, `Engine` and `step`; `wire.go` takes the types of the
  provider's requests and responses and the conversion of a conversation into them; `stream.go` takes `readStream`,
  `mergeToolCalls`, `nextData`; `signin.go` takes `checkKey`, `SignedIn`, `Login`; the HTTP call `do` with its
  types goes to `wire.go`.

The rows of `AGENTS.md` for the two packages name the new files.

## Risks / Trade-offs

A move can lose a line unseen → the count of the lines of working code of each of the two packages is equal before
and after, and every test stays.

## Migration Plan

One pull request; no data changes. Rollback is the previous image.

## Open Questions

None.

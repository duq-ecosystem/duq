## Context

`Manager` has the fields `store`, `client`, `registry`, `secrets`, `featured`, `signIns`, `tools`, `text`, `mu`,
`renewals`. `access.go` holds its methods `keys`, `headers`, `server`, `grant`, `oauth`, `keep`, `drop`;
`manager.go` holds `Search` and `resolve`, which read `featured` and `registry`; `Key` writes the keys with
`m.secrets.Put`; `command.go` reads `m.featured`; `provider.go` calls `p.manager.server`; `signin.go` keeps a grant.

## Goals / Non-Goals

**Goals:** each of the three reasons to change is one type; the manager calls neither the registry client nor the
store of secrets.

**Non-Goals:** a change of behaviour or of a text; an exported name; an interface; more than 40 lines of working
code above the count before.

## Decisions

### D-1. `catalogue`

```go
// catalogue is where a server is found: the list shipped with Duq and the registry.
type catalogue struct {
    registry *registry.Client
    featured []Featured
}
```

in `catalogue.go`, built in `NewManager` from the registry client and `loadFeatured`. Its methods are today's code
moved:

- `shipped(name string) bool`: whether the shipped list has the name (today's three `slices.ContainsFunc` over
  `m.featured` by name).
- `search(ctx, query string) ([]registry.Entry, error)`: the registry's answer to the query.
- `resolve(ctx, server string, taken func(name, url string) bool) (Connector, error)`: today's `Manager.resolve`;
  `taken` tells whether a kept connector has the name at another address, so the catalogue does not read the store
  of connectors; that the shipped list has the name it checks itself.

`Manager.Search` keeps the lines it builds and the look into the store of connectors, ranges over
`m.catalogue.featured` and calls `m.catalogue.search`.

### D-2. `vault`

```go
// vault is what Duq keeps of a connected server in the store of secrets, and how the server is reached with it.
type vault struct {
    secrets   secrets.Store
    publicURL string
    // renewals holds the mutex each connector's token is renewed under; mu guards it.
    mu       sync.Mutex
    renewals map[string]*sync.Mutex
}
```

in `vault.go`, which replaces `access.go`; built in `NewManager` from the store of secrets and the public address
of the sign-ins. Its methods are today's `Manager` methods `keys`, `headers`, `server`, `grant`, `oauth`, `keep`
with the receiver changed, and two more that gather today's direct calls:

- `setKeys(ctx, name string, keys map[string]string) error`: the `json.Marshal` and `secrets.Put` of `Manager.Key`.
- `forget(ctx, name string) error`: the two `secrets.Delete` of `Manager.drop`.

`Manager.drop` removes the connector from the store of connectors and calls `m.vault.forget`. `provider.go` and
`signin.go` call `m.vault.server`, `m.vault.keep` and the like where they called the manager's.

### D-3. `Manager`

```go
type Manager struct {
    store     Store
    client    *mcp.Client
    catalogue *catalogue
    vault     *vault
    signIns   *SignIns
    tools, text int
}
```

`NewManager` keeps its parameters and its result.

### D-4. The tests

The tests of the package stay and pass unchanged where they go through the exported actions. One new test for each
`Pipeline:` scenario of the spec delta calls the type directly, with `secretstest` for the store of secrets and a
`http.RoundTripper` of the test for the registry.

## Risks / Trade-offs

- The split adds the declarations of two types and two constructors → the count of working code may rise by up to
  40 lines; no line of logic is added.
- A moved method can change behaviour unseen → every existing test stays; the scenarios of `external-connectors`
  and `connector-sign-in` are verified again on the production installation.

## Migration Plan

One pull request; no data changes. Rollback is the previous image.

## Open Questions

None.

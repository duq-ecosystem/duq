## Context

`cmd/duq` is the composition root of the core and of its commands; `internal/install` is its helper for `duq
install`, `duq switch` and `duq deploy`. `program` already holds the environment lookup, the environment list, the
streams and what the core opens outside its process (`outside.go`).

## Goals / Non-Goals

Goals: a decision made in one place; no use case in a composition root; no read of the machine past the options;
the architecture document equal to the linter. Non-goals: any change the owner observes; a new mechanism.

## Decisions

**D-1. One place of an engine's sign-in.** `func (c RuntimeConfig) credentials(adapter engine.Adapter, store
func() (secrets.Store, error)) (engine.Credentials, error)` returns nil for an adapter whose `Credentials` is false,
`file.New(c.EngineDir)` for one with a runtime, and `credentialsstore.New(store, c.Engine)` otherwise; `store` is
called only in the last case. `login.go`, `serveEngine` and `coreEngine` call it and name `file.New` and
`credentialsstore.New` nowhere else.

**D-2. One opening of the store.** `core` calls `p.openStore(ctx)` after its configuration, its engine and its
channel are checked, and has no `NewSealer`, `ParseConfig` or `prepared` of its own; `config` loses the fields
`openStore` reads.

**D-3. `internal/pairing`.** It imports the standard library, `internal/identity` and `internal/channel`, and is
imported only by `cmd/duq`. `pairing.Code() (string, error)` is the code of today, with its alphabet and length.
`pairing.Owner(ctx, ids identity.Identity, ch channel.Pairing, name, code string) (channel.Peer, error)` waits for
the person who sends the code in the channel `name`, makes that person the owner and returns the person.
`pairing.OwnerByIdentifier(ctx, ids, name, id string) error` makes the person of the identifier the owner. The unit
tests use `identitytest` and a pairing of the test.

**D-4. The installer's outside.** `install.Options` and `install.DeployOptions` gain `Environ []string` and
`Transport http.RoundTripper`, filled by `cmd/duq` from `program`. `screen.For`, `screen.ForSignIn` and
`screen.ForPairing` take the environment list. `compose` and `starting` take the directory. `configure` takes the
environment lookup and the dialogue it uses; `switched` builds no `Options`.

**D-5. Written once.** `runtimePath(home string, adapter engine.Adapter) (string, bool)` in `internal/install`;
`serveEngine` and `coreEngine` resolve the adapter once through `RuntimeConfig.adapter`; `commands` calls
`runCommand`; `inCore(ctx, o, stdin string, args ...string)` builds the command of `handOver` and `giveNodeKey`;
`interrupted` of `cmd/duq` maps `screen.ErrInterrupted` to `errInterrupted`; `starting` branches on
`adapter.Runtime`.

**D-6. The document and the linter.** `A-2` and `A-3` are rewritten from `.golangci.yaml` as it stands after the
changes `engine-contract`, `turn-kinds` and `connector-layers`: every package, what it imports and who imports it.
The depguard rule `ports` gains `**/internal/secrets/*.go`, `**/internal/nodes/*.go` and
`**/internal/command/*.go` where their imports already fit it.

## Risks / Trade-offs

`duq switch` and the installer are verified by `test/compose` and by a switch on the production installation.

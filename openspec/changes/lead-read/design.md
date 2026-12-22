## Context

`caarlos0/env` reads only exported fields. A configuration struct that holds an unexported field tagged `env`, or an
unexported struct field (named or embedded) whose fields are tagged, is read without an error and the variables stay
at their zero values. A test of `Parse` confirmed it before this change.

## Goals / Non-Goals

Goals: a variable is never skipped; a function returns one value of its duty and does one duty. Non-goals: any change
of a text, a timing, a question or an exit status; a new mechanism.

## Decisions

**D-1. The reader refuses what it cannot reach.** Before it reads, `Parse` walks the type of the struct: a field that
is not exported and is tagged `env`, or is a struct (or embeds one) that holds a field tagged `env` at any depth, ends
`Parse` with the error `<field>: not exported, so its variables are not read`, where `<field>` is the path of field
names from the configuration struct, joined by dots. Exported struct fields are walked into; other types are not.
A value that does not parse is named by its variable at any depth: the error of `caarlos0/env` gives the field's
name and type only, and `Parse` takes the first field, in the order of the fields, of the struct or of a struct field
of it at any depth, embedded or named, with that name and type (`fieldOf`), in place of `FieldByName`, which finds
only the fields of the struct and of the structs it embeds.

**D-2. One resolution of a server.** `type resolution struct { connector connectors.Connector; kept bool; refused
string }`; `func (m *Manager) connector(ctx, server) (resolution, error)`. `Connect` and `Provider.connectCard` read
its fields; the texts and their order are those of today.

**D-3. The dependencies of the manager.** `type Dependencies struct { Store connectors.Store; ToolStore
connectors.ToolStore; Servers connectors.Servers; Registry connectors.Registry; Featured []Featured; Keys
secrets.Store; SignIns *SignIns; Tell func(ctx context.Context, text string) }`; `func New(d Dependencies, config
Config) (*Manager, error)`. `cmd/duq/core.go`, `cmd/duq/featured_test.go`, the manager's tests and
`test/integration/connectors_test.go` build it so.

**D-4. The sign-in bounded and told apart.** `signIn` releases its context, calls `bounded` and then `told`.
`bounded(ctx, c, f, p) (string, error)` makes the start bound (`SignInStart`, ending with `errLate` when no link was
given) and the whole bound (`SignInTimeout`), signs in, and returns the text of the end (`signInEnd`, read while the
bounds are live) and the error the sign-in ended with. `signIn` forgets the sign-in, and when the core's run or
`forget` ended it gives the request nothing and returns. `told(ctx, c, f, p, text, err)` tells the owner the text
when the sign-in gave a link, and otherwise undoes what `f` undoes on a failure and gives the text to the request
that started it.

**D-5. The installer's configuration and statuses.** `type configured struct { values map[string]string; engine
engineadapter.Adapter; channel *channeladapter.Install }`; `func configure(ctx, o) (configured, error)`. `type
statuses struct { kept, owned, signedIn bool }`; `func readStatuses(ctx, o, p placement) (statuses, error)` is the
step `Database` of today. The acts that follow are `handCredential` (asks the credential unless it is kept and hands
it to the core), `giveNodeKey` (hands the node's key to the core), `pairOwner` (pairs the owner unless one is paired)
and `signInEngine` (signs the engine in, in the service that runs it, unless it is signed in), each called by `Run` in
the order of today; `signInEngine` keeps `Run` within the linter's bound of complexity.

**D-6. The tunnel's metadata beside the tunnel.** The new package `internal/tunnel` holds `NameHeader`
(`duq-node-name`), `KeyHeader` (`authorization`) and `KeyScheme` (`Bearer `), moved from `internal/nodes`, with
their texts unchanged. It imports the standard library only (the depguard rule `standard-library`), and is imported by
`internal/nodes/link`, the core's side, and `internal/node`, the node's side: their rules `nodes-link` and `node`
allow `internal/tunnel$`, and the rule `unnamed` excludes it. No existing place serves both: `internal/gen` is
generated from `proto/`, which declares no constant; the port is what the application asks; the node may not import
an adapter, nor the adapter an application.

**D-7. The key size of the store with its cipher.** `internal/secrets/postgres` declares `KeySize =
chacha20poly1305.KeySize`, which its sealer checks the key against; `secrets.KeySize` is removed. `install.Options`
gains `StoreKeySize`, the number of bytes of the key of the store of secrets, which the installer generates for
`DUQ_STORE_KEY`; `cmd/duq` gives it `secretspg.KeySize`. The rules of imports do not change.

**D-8. One table of the kinds.** `inputKind` gains `before func(r *approvals, ctx context.Context, t *turn) error`,
what precedes the step of a turn of the kind: `(*approvals).closeUnanswered` for a message, `(*approvals).nothingBefore`
for a version, `(*approvals).prepare` for an approval. `turns.step` calls `t.kind.before(tr.approvals, ctx, t)`; the
field `turns.before` and the map `Start` built are removed. The table is returned by `inputKinds`, which `New` calls
once into the state's field `kinds`, which `received` reads: a variable of the package cannot hold it, since
`closeUnanswered` leads through the ledger back to the fold that reads it, an initialization cycle. Its entries are
written without field names, so the compiler refuses an entry that leaves out a part.

**D-9. The node's variables named from their tags.** `cmd/duq-node` names `DUQ_NODE_NAME`, `DUQ_NODE_KEY` and
`DUQ_NODE_CORE_ADDR` in its errors by `environment.Name` on its `config`, as `cmd/duq` does; the texts are unchanged.

**D-10. The directory of the image's programs.** `internal/install` declares `ProgramDir = "/usr/local/bin"`, where
the `Dockerfile` puts `duq` and `duq-node`; the installer copies `duq-node` and `internal/install/compose` copies `duq`
from `ProgramDir + "/" + <program>`.

**D-11. Each rule of the linter once.** The depguard rule `install-screentest` is removed: `screen-double` holds the
same files, the package has no test file, and the allowance of both together was already `screen-double`'s
`github.com/vito/midterm$`. The second `!**/internal/install/screen/screentest/*.go` of the rule `unnamed` is removed.

**D-12. The input of an Antigravity call is its whole input.** On the production installation the real `agy acp`
runtime ended prompts with `inputTokens` 2146 and `cachedReadTokens` 12924 (then 2866/15078, 2439/16955): its
`inputTokens` does not hold what it read from its cache, though the ACP token-usage RFD defines it as including cached
input, and the field comments of `github.com/coder/acp-go-sdk` v0.20.0 (`Usage`: "Total input tokens", "Total cache
read tokens", "Total cache write tokens", "Sum of all token types") do not say. `dialog.Usage.InputTokens` is the size
of the input a call sent, which the compaction's threshold reads, so `antigravity`'s `usage` stores `InputTokens` as
`inputTokens + cachedReadTokens + cachedWriteTokens`, a missing count being zero, as `claude` adds its CLI's cache
creation and cache read to its input; `CacheReadInputTokens` stays `cachedReadTokens`. `totalTokens` is not used: it
holds the output. `native` is unchanged: its `prompt_tokens` already holds `prompt_tokens_details.cached_tokens`.

**Not changed.** The installer's paths of the core (`/health` and `/nodes/` in `deploy.go`, `/oauth/` in
`public.go`): their sources are `api.HealthPath`, the route `GET /nodes/{name}` of `internal/api` and the paths of
the port `connectors`; the installer may import neither, and no package it and they may both import holds them. A
new shared package for three paths is not named by the reading.

## Risks / Trade-offs

Items 2–5 change no behaviour; the existing unit tests are their net and pass with only the construction of the
manager changed.
D-6 to D-11 change no behaviour; the existing unit tests are their net, the installer's test of its keys takes the
store's key size from its options, and the compiler holds D-8.

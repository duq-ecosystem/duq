## Why

The audit of 22.12.2026 read the ports, the composition roots and the import rules against `A-2`, `A-3`, `A-4` and
`AGENTS.md` and found places where the code says one thing and the documents another.

- **A port nobody takes.** `nodes.Nodes` has no consumer in the working code: `internal/api` declares its own copy
  of one method (`informer`), `internal/nodes/link` its own copy of one method of `secrets.Store` (`Keys`), and
  `internal/pairing` its own copy of one method of `identity.Identity` (`Owners`).
- **An interface beside its one implementation.** `agent.Gate` is implemented by `approval.Gate` alone and has no
  double; `install.Core` is implemented by `compose.Core` alone, and the deployment it serves has no test by rule.
- **A branch nobody reaches.** `approval.Recorder.Record` returns an error and takes a context; its one
  implementation returns nil and reads no context.
- **A rule written twice, as a check.** A node's name is checked by `nodes.ValidName` in five places and wrapped in a
  type of `cmd/duq`; a node's key by `nodes.ValidKey` in two, with two texts of the refusal. The name of a secret is
  a `string`, so the rule "built only by five functions" is held by nobody.
- **A node has two names.** The core asks the node of a name and then reports the name the node's answer holds.
- **The link calls every failure a disconnect.** `link.answered` turns every gRPC status but `Unknown` into
  `node disconnected`, the `Unimplemented` of a node older than the core included.
- **The link keeps its own registry** of tunnels beside the one of `grpctunnel`.
- **`cmd/duq-node` holds adapters.** `A-2` says a composition root builds adapters; the node's root is the adapters
  of `node.Installation` and `node.Readiness` and the installer of the unit.
- **"Imported only by" holds for the working code only.** Tests of five packages import what `AGENTS.md` says only
  another package imports. `internal/pairing`, `internal/command/enginecommand` and `internal/toolschema` reach
  nothing of the machine, and no rule says so. No rule refuses a listener or a database driver in a unit test.
- **The contract of the nodes port is two cases**, both of a name without a node.
- **`A-3` and `A-11` say what the code does not do**: the tests of a composition root run on the ports in memory,
  not "the real adapters"; the engine port carries a runtime's session identifier, which `A-11` does not mention.

## What Changes

- **A node's name and key are values of `internal/nodes`**: `nodes.Name` and `nodes.Key`, each built only by its
  parser, which is the one check. `ValidName`, `ValidKey`, `KeyHash`, `NamePattern` and the type `nodeName` of
  `cmd/duq` go; a variable of a configuration struct is read into the value.
- **The port `nodes.Nodes` is what its consumers take**: `Version` and `SwitchEngine`, each of a `nodes.Name`.
  `nodes.Info` goes: the name of a node is the one it was asked by. `internal/api` takes `nodes.Nodes`; `informer`
  goes.
- **The link tells the statuses apart**: the tunnel's end is `node disconnected`, no tunnel is
  `nodes.ErrNotConnected`, every other status is the node's own answer with its text. It reads the metadata by
  `metadata.ValueFromIncomingContext`, finds an older tunnel of a name in the library's registry (`kept` and its
  mutex go) and takes `secrets.Store` (`Keys` goes).
- **The name of a secret is `secrets.Name`**, a value only `Channel`, `Engine`, `Node`, `Connector` and `OAuth`
  build; `secrets.Store` takes it.
- **Interfaces that go**: `agent.Gate` (`agent.Parts.Gate` is `*approval.Gate`), `pairing.Owners` (`pairing.Owner`
  takes `identity.Identity`), `install.Core` (its one method becomes `Machine.Version`).
  `approval.Recorder.Record` takes the pending call alone and returns nothing.
- **The node's side of the machine is the package `internal/node/host`**: the switch of the engine, the readiness
  datagram and the installer of the unit, moved out of `cmd/duq-node`, which keeps `main.go` and `node.go`.
- **`internal/provision`**: `NodeKey` takes the two values and checks nothing; the channel's credential is read in
  one function, `provision.Credential`, which `cmd/duq` also builds the channel from.
- **The linter**: one rule a package that only some packages import, for every file, tests included
  (`only-<package>`); the rule `application-tests` goes, for these rules hold what it held; `deny: machine` for
  `pairing`, `command-engine` and `toolschema`; a unit test imports neither `github.com/jackc/pgx` nor
  `database/sql` and calls no listener, dialer or `httptest` server.
- **The contract of the nodes port** runs every promise of the port on the link and on the nodes in memory. The test
  of the double's own recorder goes.
- **The documents**: `docs/architecture.md` (`A-2`, `A-3`, `A-11`) and the rows of `AGENTS.md` say what the code
  does.

Nothing the owner observes in the chat changes. Two texts of a refusal change, both on a terminal:
`duq-node: DUQ_NODE_NAME: invalid node name` (was `must match <pattern>`) and
`duq-node: DUQ_NODE_KEY: the node's key is not 64 hexadecimal digits` (was `must be 64 hexadecimal digits`). A switch
of the engine asked of a node that does not serve it is told as the node's answer, not as `node disconnected`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `node-link`: the values of a node's name and key; the port `Nodes`; the statuses of the link; the package
  `internal/node/host`; the contract of the port.
- `architecture`: a consumer takes the port's interface; the rule of a package only some import, for tests too; the
  packages that reach nothing of the machine; the session of a runtime in the port.
- `secrets`: the port takes `secrets.Name`.
- `owner-approval`: the application holds the gate itself; `Recorder` without an error.
- `owner-identity`: the pairing takes the identity port.
- `install`: the port `Machine` with `Version`, no port `Core`; `internal/provision`.
- `test-pyramid`: no listener, dialer or database driver in a unit test.

## What is stored

Nothing new and nothing changed. No table, no column, no row, no secret, no file of an installation and no variable
is added, renamed or removed. The secret `node/<name>` keeps its name and its value, the lowercase hexadecimal
SHA-256 of the node's key; `secrets.Name` is the same text `<kind>/<name>` in the same column.

## What is deliberately absent

- **No decision on a channel without buttons.** Whether `channel.Approvals`, `channel.Choices` and `channel.Drafts`
  stay optional interfaces, and what `command.Reply.Plain` means, depends on whether the owner wants a channel
  without buttons. That decision is not taken, so this change touches none of them.
- **No change of `duq.node.v1`.** `InfoResponse.name` stays in the message and the node still fills it: removing a
  field breaks the published message. The core does not read it.
- **No split of `adapter.Config`** (finding 28, see below), and no new shape of a session in the engine port.
- **No one lookup of an adapter by name** (see below).
- **No new package but `internal/node/host`**, no new dependency, table, variable, flag, timer, retry or cache. The
  listener rule is the linter `forbidigo` the repository already runs.
- **No test of `duq deploy`**, so `Machine.Version` has no test of its own, as `Core.Version` had none.

## Findings of the audit and what became of them

| Finding | State on `master` (4a044c5) | In this change |
|---|---|---|
| 13 `link.answered` calls every status a disconnect | holds (`link.go:117-125`) | three outcomes by status |
| 13 a node has two names; `link.kept`; `metadata.ValueFromIncomingContext` | holds (`link.go:44,91,151`) | taken |
| 24 `nodes.Nodes` has no consumer; `api.informer` | holds (`api/lookup.go:12`) | `api` takes the port |
| 25 `agent.Gate`, `install.Core`, the error of `approval.Recorder` | holds (`agent.go:39`, `ports.go:86`, `approval.go:26`) | go |
| 25 `pairing.Owners` | holds (`pairing.go:29`) | goes |
| 27 `cmd/duq-node` holds adapters | holds (`switch.go`, `ready.go`, `install.go`) | `internal/node/host` |
| 27 the rule of a node's name and key in two forms | holds (`core.go:99`, `node.go:31`) | `nodes.Name`, `nodes.Key` |
| 27 `internal/provision` is three themes | holds | see the decisions below |
| 28 the name of a secret is a `string` | holds | `secrets.Name` |
| 28 the session of a runtime against `A-11` | holds: `engine.Request.Session`, `engine.Reply.Session`, `model.replied` | `A-11` states it; no code |
| 28 `adapter.Config` is a union | holds | not taken, see below |
| 29 "imported only by" for tests; `deny: machine`; `A-3` on the tests of a root; listeners and `pgx` | holds | taken |
| 30 the suite of `nodes` is two cases; `nodestest/memory_test.go` | holds | taken |
| one place of the channel's key | holds: `provision.go:27` and `cmd/duq/channel.go:37` | `provision.Credential` |
| the names of the engines have one source | no longer holds as a defect: the names stand in `internal/engine/registry` alone, and no test outside an adapter names one but `internal/secrets/secrets_test.go`, which `connector-faults` deletes | dropped |
| one lookup of an adapter by name | holds: `registry.Get` twice, `install.engineAdapter`, `install.channelInstall` | not taken, see below |
| optional interfaces of a channel, `Reply.Plain` | the owner's decision, not taken | left out |

Dropped or not taken, with the reason:

- **`adapter.Config` as a union.** One function fills it, `cmd/duq.engineConfig`, and it fills exactly one of `Place`
  and `Provider` by `Adapter.Runtime`. Go has no sum type: telling the two apart in the type means either a type
  switch in each adapter, with a branch no caller reaches, or two constructors in `adapter.Adapter` and two paths in
  three adapters and their tests. Both add code and remove no defect.
- **One lookup of an adapter by name.** The two phrasings (`no engine adapter named "x"` of the registries,
  `unknown engine "x": one of …` of the installer) are pinned by eight scenarios of seven requirements, five of which
  the four changes in flight rewrite. One function would save nine lines. It is left for a change after those are
  archived.
- **The names of the engines.** Already one source.

## Decisions taken by recommendation

Each is the answer this change is written with; the owner may overturn any before code.

1. **`cmd/duq-node` and `A-2`.** The adapters move to a package below the node's application
   (`internal/node/host`), so `A-2` holds for both roots as written. The other way, a sentence in `A-2` that lets the
   node's root hold its adapters, costs no line and leaves two rules for two roots.
2. **`internal/provision` stays one package.** The open `install-app` (approved) requires that a channel's
   credential, a node's key and the sign-in loop be this package, and `structure-install` and `structure-engines`
   state it in six requirements. The themes shrink instead: the node's key becomes one statement on the two values,
   the credential one read. Moving the sign-in loop to `internal/engine/adapter` is possible and is not done here.
3. **The session of a runtime stays in the engine port.** It is the one thing of a runtime that must outlive a
   restart of the core, and `A-6` leaves the journal as the only place for it. `A-11` gains the sentence that says
   so: an opaque value the application keeps and returns unread.
4. **`install.Core` becomes `Machine.Version`.** The seam stays, because `internal/install` imports no `net/http`;
   the port of one method and its type go.
5. **The values are structs with an unexported field**, not named strings, so that no conversion builds one: only
   the parser of `internal/nodes` and the five functions of `internal/secrets` do.
6. **Tests that reach across by a scenario's demand stay, and the row says so**: the tests of `internal/node` join
   the node to the real link; the tests of `internal/discovery` run it over the real gate; the tests of
   `internal/engine/native` run its sign-in through `provision.SignIn`; the tests of
   `internal/install/screen` name `adapter.RefusalError`.
7. **The linter's rules for tests are one rule a package**, thirty-five rules of three lines, 106 lines of
   `.golangci.yaml` against the 33 of `application-tests` removed. A rule a group of packages would be shorter and would let the tests of one member import
   another.

## Requirements of the changes in flight this change builds on

This change is implemented after `core-survives`, `connector-faults`, `runtime-contract` and `pipeline-trust`, on top
of them, and is archived after them and after the open `structure-*`, `install-app` and `reading-1`. A MODIFIED
requirement here is written from its latest text.

| Capability | Requirement | Latest text in |
|---|---|---|
| `architecture` | `The name of a node is checked in one place`, `The node has an application package`, `A port holds only what the application asks`, `The inner packages reach nothing of the machine` | `openspec/specs` |
| `node-link` | `The core asks a node through the port nodes`, `node-link is built of these packages`, `The packages internal/nodes and internal/nodes/link`, `The packages internal/node and cmd/duq-node`, `The port Nodes`, `The ports Installation and Readiness of the node` | `structure-install` |
| `node-link` | `The core looks up a connected node` | `openspec/specs` |
| `secrets` | `The port secrets`, `The name of a secret is made in one place` | `structure-core` |
| `owner-approval` | `The package internal/approval`, `The port agent.Gate` (removed), `The port approval.Recorder` | `structure-agent` |
| `owner-identity` | `The pairing of the owner is two functions` | `pipeline-trust` |
| `install` | `The ports Machine and Core of the installer` (removed, replaced) | `pipeline-trust` |
| `install` | `The packages internal/provision and internal/publicaddress` | `structure-install` |
| `test-pyramid` | `Tests are unit tests outside two packages` | `openspec/specs` |

What this change takes from the four and does not repeat:

- `pipeline-trust`: `Every package has one strict import rule` with a rule `<port>-double` for each double and
  `<port>-postgres` for each adapter of Postgres (D-11a of `pipeline-trust`), beside which the rules of this change stand; the package `internal/programs`; the
  node's switch without an environment of its own; `pairing.OwnerByIdentifier`, `pairer` and `--external-id` gone;
  `program.withStore`; `Machine.CopyProgram` by the program's name; `A node switches the engine when the core asks`.
- `connector-faults`: `The name of a secret is built by internal/secrets alone`; the vault that marks an error of
  the store; it leaves the type of a secret's name to this change.
- `runtime-contract`: the contract suite of the engine port (`enginetest.Contract`); the package
  `internal/engine/step`; `Every engine adapter keeps one contract`, which keeps the session a reply returns.
- `core-survives`: `tool.started` and the approved call in `internal/agent/approval.go`, which reads
  `Gate.ExecuteApproved` as before.

## Impact

Code: `internal/nodes` and the packages below it, `internal/node`, the new `internal/node/host`, `cmd/duq-node`,
`internal/api` (`lookup.go`), `internal/secrets` and the packages below it, `internal/credentials/store`,
`internal/connectors/manager` (`vault.go`, the type of a name only), `internal/approval`, `internal/agent`
(`agent.go`, `approval.go`, `turns.go`: the types of the gate and of the recorder only), `internal/pairing`,
`internal/provision`, `internal/install` (`ports.go`, `deploy.go`), `internal/install/compose`, `cmd/duq`
(`core.go`, `channel.go`, `node.go`, `deploy.go`, `credential.go`), `.golangci.yaml`, `AGENTS.md`,
`docs/architecture.md`. Tests of `internal/engine/native`, `internal/engine/claude`, `internal/discovery` and
`internal/install` change only where a signature they call changes.

Dependencies: none added, none removed.

The estimate of the working lines, by task, is in `design.md`: about 68 lines of Go added and 96 removed, so the Go
gets smaller by about 28; about 142 lines of `.golangci.yaml` added and 34 removed, 106 of the added being the rules
that hold "imported only by" for tests.

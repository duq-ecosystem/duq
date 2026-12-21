## Context

Specs only. Every present requirement of the six capabilities was read against the code of `master` at `797e74b`
and against the changes in flight that own these packages (`reading-1`, `reading-rest`, `agent-runner`,
`install-app`, `small-wheels`, `secret-names`, `edge-faults`, `port-purity`, `linter-cover`, `dead-weight`). The
structure stated is the target those changes leave; where none of them covers a defect, it is a gap below.

## Structure

| Package | One duty | May import | Imported only by |
|---|---|---|---|
| `cmd/duq` | Composition root of the core and of its commands | any package of the module but `<port>test`; `pgxpool`, gRPC, `code.dny.dev/ssrf` | nothing |
| `internal/api` | Inbound HTTP adapter: the routes of the core's port and of the public port | standard library, `internal/connectors`, `internal/nodes` | `cmd/duq` |
| `internal/environment` | Reader of a configuration struct | standard library, `github.com/caarlos0/env/v11` | the programs, `internal/channel/telegram` |
| `internal/atomicfile` | Replacement of a file whole | standard library | whoever replaces a file |
| `internal/migrations` | The schema as goose migrations | standard library, `pgx`, `github.com/pressly/goose/v3` | `cmd/duq`, `test/integration` |
| `internal/version` | Revision, version and its notes | standard library | the programs, `internal/connectors/mcp`, `internal/engine/mcpbridge` |
| `internal/dialog` | Values of a conversation | standard library | anyone |
| `internal/journal` | Port of the journal | standard library | anyone |
| `internal/journal/postgres` | The journal in the table `events` | standard library, `internal/journal`, `pgx` | `cmd/duq`, `test/integration` |
| `internal/tools` | Port of the tools | standard library | anyone |
| `internal/models` | Table of models | standard library | `cmd/duq` |
| `internal/secrets` | Port of the store of secrets and the names of the secrets | standard library | anyone |
| `internal/secrets/postgres` | The store in the table `secrets`, with its sealing | standard library, `internal/secrets`, `pgx`, `golang.org/x/crypto/chacha20poly1305` | `cmd/duq`, `test/integration` |
| `internal/identity` | Port of the people Duq knows | standard library | anyone |
| `internal/identity/postgres` | The people in `users` and `channel_accounts` | standard library, `internal/identity`, `pgx` | `cmd/duq`, `test/integration` |
| `internal/pairing` | Pairing of the owner | standard library, `internal/channel`, `internal/identity` | `cmd/duq` |

The doubles, test code that other groups' tests use:

| Package | Holds |
|---|---|
| `internal/journal/journaltest` | journal in memory, contract suite |
| `internal/identity/identitytest` | identity in memory, contract suite |
| `internal/secrets/secretstest` | store in memory, contract suite |
| `internal/tools/toolstest` | recording provider, contract suite |
| `test/integration` | one Postgres, the migrations, the adapters' suites, the built programs, the vendors' CLIs |

The files of `cmd/duq` at the target:

| File | Holds |
|---|---|
| `main.go` | `main`, the one function it calls, the table of commands, the exit status |
| `core.go` | the core's configuration structs, the wiring of the application, the three servers |
| `database.go` | the opening of the database and of the store of secrets, for the core and every command |
| `outside.go` | what is opened outside the process |
| `channel.go` | the default channel built from its credential |
| `engine.go` | `duq engine`, its health check, the engine in the core's process or behind the engine port |
| `login.go` | `duq login`, where an engine's sign-in is kept |
| `pair.go` | `duq pair`: flags, screen, the call of `internal/pairing` |
| `credential.go`, `node.go` | flags and the call of `internal/provision` |
| `healthcheck.go`, `install.go`, `switch.go`, `deploy.go` | one thin command each |
| `featured.go`, `featured.json` | the servers shipped with Duq, read for the manager of the connectors |

`internal/environment` holds the five checked types (`Positive`, `Seconds`, `NonNegative`, `AbsolutePath`,
`WebAddress`), `Lookup` and `Name`; `internal/atomicfile` syncs the file and keeps its mode; `internal/models` checks
the table against the adapters. Each row of the tables of tests of `internal/api`, `internal/environment`,
`internal/atomicfile`, `internal/models` and `internal/pairing` is a scenario of these specs or a refusal a checked
type makes. The doubles are their contract suites as tables of scenarios.

## Decisions

- **D-1** A replaced requirement is `REMOVED` with its reason and its successor is `ADDED` under a new name, or it
  is `MODIFIED` whole when it loses no scenario. A scenario kept keeps its title.
- **D-2** The requirements of `architecture` about the engine adapters, the channel adapter, the connectors and the
  node's link are kept unread against their adapters' code: those packages belong to other groups, whose specs
  state their structure.
- **D-4** The DDL is quoted from `internal/migrations/0001_schema.sql` and lies in a scenario, so that a requirement
  stays under 500 characters.
- **D-5** `X-Request-Id` stays 32 lowercase hexadecimal characters, as the kept requirement `Every HTTP request has
  an identifier` states and production answers. `agent-runner` D-13 proposes `rand.Text()`, which would change what
  a client observes while its proposal says that nothing observed changes; the rest of D-13 is the target stated
  here.
- **D-6** `internal/atomicfile` stays written by hand (rather than a new direct dependency), and so does the
  order of four-part versions (no library has it), as the reading of 21.12 left them.

## Covered by a change in flight

| What the specs state | Change |
|---|---|
| `models.Table` as a map with `Check(adapters)`, called at the start | `reading-rest` D-1 |
| `tools.Tool.Card` returns `refused` of its own; an unknown tool is `tools.UnknownTool` and no error | `reading-rest` D-9, D-2 |
| The contract suites as tables of scenarios with neutral names | `reading-rest` D-2 |
| One table of commands; the opening of the store in its own file, returning a `secrets.Store`; `duq pair --status` without migrations | `reading-rest` D-4 |
| An engine without a runtime reads only its variables; the place of a sign-in as a value | `reading-1` D-1, D-4 |
| `api.Core` owns the routes; `SignIns.Refuse` returns `(reason, known)` | `agent-runner` D-13, D-14 |
| `environment.Positive`; `atomicfile.Write` syncs | `small-wheels` D-3, D-6 |
| `secrets.Channel`, `Engine`, `Node`, `Connector`, `OAuth` | `secret-names` D-1 |
| The dialer of the connectors through `code.dny.dev/ssrf` | `edge-faults` D-1 |
| `duq credential`, `duq node` and the sign-in loop in `internal/provision`; `publicaddress.Valid` | `install-app` D-4, D-7 |
| A port imports nothing that reaches the machine | `port-purity` D-4 |
| One strict rule per package and the last rule `unnamed` | `linter-cover` D-1 |

## Gaps the code must close

No change in flight covers these.

- **G-1** After the changes above, `cmd/duq` is brought to the table of files.
- **G-2** A program carries its environment in two forms, a lookup function and `KEY=value` lines
  (`program.env`, `program.environ`), and `environment.variables` exists only to turn the first into the map the
  library takes. One form, the lines: the program keeps `environ` alone and reads a variable through
  `environment.Lookup(environ)`, the library's `env.ToMap`; `environment.variables` goes, and `Parse` asks the
  lookup for the keys the library names (`env.GetFieldParams`). `Parse` keeps a lookup, not the lines: the channel
  port (`adapter.New`) and the installer's check of a credential hand their adapters the variables by a lookup, and
  those ports belong to other groups.
- **G-3** The core takes `DUQ_NODE_NAME` with no check though `The name of a node is checked in one place` asks
  every program that takes a node's name to use `nodes.ValidName`: a wrong name is found only when the owner
  switches the engine. The core refuses it at its start.
- **G-6** The purposes of the specs `foundation` and `test-pyramid` still name the bus, NATS and JetStream. A delta
  cannot change a purpose; they are corrected when this change is archived.

## Risks

- A change in flight that edits a requirement this change removes (`dead-weight`, `test-style`, `agent-runner`,
  `reading-1` have deltas of `architecture` or `test-pyramid`): the one archived second drops its edit of the
  removed requirement and keeps the rest. `stack-file-tests` replaces `The stack has no message broker`, which this
  change leaves alone.

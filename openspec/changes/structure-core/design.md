## Context

Specs only. Every present requirement of the six capabilities was read against the code of `master` at `797e74b`
and against the changes in flight that own these packages (`reading-1`, `reading-rest`, `agent-runner`,
`install-app`, `small-wheels`, `secret-names`, `edge-faults`, `port-purity`, `linter-cover`, `dead-weight`). The
structure stated is the target those changes leave; where none of them covers a defect, it is a gap below.

Lines are counted without blank lines and comment lines. `now` is `master` at `797e74b`.

## Structure

| Package | One duty | May import | Imported only by | Working code now → target | Tests now → target |
|---|---|---|---|---|---|
| `cmd/duq` | Composition root of the core and of its commands | any package of the module but `<port>test`; `pgxpool`, gRPC, `code.dny.dev/ssrf` | nothing | 1 184 → 1 183 | 916 → 840 |
| `internal/api` | Inbound HTTP adapter: the routes of the core's port and of the public port | standard library, `internal/connectors`, `internal/nodes` | `cmd/duq` | 174 → 171 | 241 → 268 |
| `internal/environment` | Reader of a configuration struct | standard library, `github.com/caarlos0/env/v11` | the programs, `internal/channel/telegram` | 60 → 114 | 81 → 139 |
| `internal/atomicfile` | Replacement of a file whole | standard library | whoever replaces a file | 25 → 28 | 48 → 47 |
| `internal/migrations` | The schema as goose migrations | standard library, `pgx`, `github.com/pressly/goose/v3` | `cmd/duq`, `test/integration` | 22 → 22 | 0 → 0 |
| `internal/version` | Revision, version and its notes | standard library | the programs, `internal/connectors/mcp`, `internal/engine/mcpbridge` | 84 → 94 | 114 → 80 |
| `internal/dialog` | Values of a conversation | standard library | anyone | 50 → 56 | 38 → 54 |
| `internal/journal` | Port of the journal | standard library | anyone | 20 → 20 | 0 → 0 |
| `internal/journal/postgres` | The journal in the table `events` | standard library, `internal/journal`, `pgx` | `cmd/duq`, `test/integration` | 48 → 48 | 0 → 0 |
| `internal/tools` | Port of the tools | standard library | anyone | 41 → 42 | 17 → 17 |
| `internal/models` | Table of models | standard library | `cmd/duq` | 30 → 38 | 40 → 50 |
| `internal/secrets` | Port of the store of secrets and the names of the secrets | standard library | anyone | 11 → 26 | 0 → 0 |
| `internal/secrets/postgres` | The store in the table `secrets`, with its sealing | standard library, `internal/secrets`, `pgx`, `golang.org/x/crypto/chacha20poly1305` | `cmd/duq`, `test/integration` | 83 → 80 | 99 → 80 |
| `internal/identity` | Port of the people Duq knows | standard library | anyone | 16 → 16 | 0 → 0 |
| `internal/identity/postgres` | The people in `users` and `channel_accounts` | standard library, `internal/identity`, `pgx` | `cmd/duq`, `test/integration` | 75 → 71 | 0 → 0 |
| `internal/pairing` | Pairing of the owner | standard library, `internal/channel`, `internal/identity` | `cmd/duq` | 34 → 34 | 67 → 62 |
| **The group** | | | | **1 957 → 2 043** | **1 661 → 1 637** |

The doubles, test code that other groups' tests use, are counted apart:

| Package | Holds | Lines now → target |
|---|---|---|
| `internal/journal/journaltest` | journal in memory, contract suite | 156 → 152 |
| `internal/identity/identitytest` | identity in memory, contract suite | 171 → 169 |
| `internal/secrets/secretstest` | store in memory, contract suite | 114 → 104 |
| `internal/tools/toolstest` | recording provider, contract suite | 175 → 150 |
| `test/integration` | one Postgres, the migrations, the adapters' suites, the built programs, the vendors' CLIs | 714 → 600 |

The files of `cmd/duq` at the target:

| File | Holds | Lines |
|---|---|---|
| `main.go` | `main`, the one function it calls, the table of commands, the exit status | 128 |
| `core.go` | the core's configuration structs, the wiring of the application, the three servers | 346 |
| `database.go` | the opening of the database and of the store of secrets, for the core and every command | 36 |
| `outside.go` | what is opened outside the process | 89 |
| `channel.go` | the default channel built from its credential | 36 |
| `engine.go` | `duq engine`, its health check, the engine in the core's process or behind the engine port | 136 |
| `login.go` | `duq login`, where an engine's sign-in is kept | 81 |
| `pair.go` | `duq pair`: flags, screen, the call of `internal/pairing` | 102 |
| `credential.go`, `node.go` | flags and the call of `internal/provision` | 50, 22 |
| `healthcheck.go`, `install.go`, `switch.go`, `deploy.go` | one thin command each | 40, 55, 23, 24 |
| `featured.go`, `featured.json` | the servers shipped with Duq, read for the manager of the connectors | 15 |

The targets above were corrected in review rounds 4 and 5 to the lines the code holds after them, at the most of
the old target and the count. `cmd/duq` keeps 1 183 lines because the public listener, the sign-ins of the connectors,
the service of a runtime's engine port and the checked variables (`publicURL`, `nodeName`, `ProviderPlace`,
the sign-in kept in the engine's directory naming `DUQ_ENGINE_DIR`) came after the table, each a few lines of
wiring or reading; `internal/environment` holds the five checked types (`Positive`, `Seconds`, `NonNegative`,
`AbsolutePath`, `WebAddress`), `Lookup` and `Name`, added after the table; `internal/atomicfile` syncs the file and
keeps its mode; `internal/models` checks the table against the adapters. The tests of `internal/api`,
`internal/environment`, `internal/atomicfile`, `internal/models` and `internal/pairing` stay above their working
code: each row of their tables is a scenario of these specs or of a refusal a checked type makes, and none is
dropped to meet a number. The doubles are their contract suites as tables of scenarios.

## The share of 800 lines

Without the composition root the group is 860 lines: every port, every adapter of Postgres, the HTTP adapter and
the helpers. `cmd/duq` alone needs 1 183, because it is the one place that reads some thirty variables (a line
each, by the rule that a constant has one source), builds every adapter of every other group and hands them to the
application, runs three servers, and gives ten commands their flags. The use cases it held leave it in the changes
in flight (`internal/pairing`, `internal/provision`); what remains is wiring, and wiring is one line per thing
wired. The group therefore needs 2 043 lines, 1 243 above its share. Nothing of the other packages can pay for it:
the largest of them is 171 lines. If the share must hold, the lines of `cmd/duq` are charged to the groups whose
adapters it wires, which changes the bookkeeping and no code.

Tests: the tests of a package are at most its working code but for the five named above. The four packages of
doubles are counted apart because they are the doubles of other groups' tests; with them the group's test code is
2 212 lines against 2 043 of working code. `test/integration` is shared by every group and is given its own number.

## Decisions

- **D-1** A replaced requirement is `REMOVED` with its reason and its successor is `ADDED` under a new name, or it
  is `MODIFIED` whole when it loses no scenario. A scenario kept keeps its title.
- **D-2** The requirements of `architecture` about the engine adapters, the channel adapter, the connectors and the
  node's link are kept unread against their adapters' code: those packages belong to other groups, whose specs
  state their structure.
- **D-3** A budget's scenario is read off the commit production runs. No step of the pipeline and no program counts
  lines: the pull request states the count before and after, and the lead reads it.
- **D-4** The DDL is quoted from `internal/migrations/0001_schema.sql` and lies in a scenario, so that a requirement
  stays under 500 characters.
- **D-5** `X-Request-Id` stays 32 lowercase hexadecimal characters, as the kept requirement `Every HTTP request has
  an identifier` states and production answers. `agent-runner` D-13 proposes `rand.Text()`, which would change what
  a client observes while its proposal says that nothing observed changes; the rest of D-13 is the target stated
  here.
- **D-6** `internal/atomicfile` stays written by hand (26 lines against a new direct dependency), and so does the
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

- **G-1** `cmd/duq` is 1 184 lines and no change states a number for it. After the changes above it is brought to
  the table of files: 1 183 lines, as corrected in round 5.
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
- **G-4** The tests of seven packages are more lines than their working code: `internal/api` (241 against 174),
  `internal/environment` (81/60), `internal/atomicfile` (48/25), `internal/secrets/postgres` (99/83),
  `internal/pairing` (67/34), `internal/version` (114/84), `internal/models` (40/30); and `cmd/duq` has 916. Each
  is cut to its number by tables and by the doubles of `<port>test`, losing no scenario.
- **G-5** The four packages of doubles of this group are cut to their numbers (616 → 575), and `test/integration`
  to 600.
- **G-6** The purposes of the specs `foundation` and `test-pyramid` still name the bus, NATS and JetStream. A delta
  cannot change a purpose; they are corrected when this change is archived.

## Risks

- A change in flight that edits a requirement this change removes (`dead-weight`, `test-style`, `agent-runner`,
  `reading-1` have deltas of `architecture` or `test-pyramid`): the one archived second drops its edit of the
  removed requirement and keeps the rest. `stack-file-tests` replaces `The stack has no message broker`, which this
  change leaves alone.
- The numbers are read from the code and the designs, not from finished work branches: a change in flight that
  ends above its package's number reports it, and the number is corrected here, not passed in silence.

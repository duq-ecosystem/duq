## Context

The specs `install` and `node-link` are rewritten by the owner's order of 21.12.2026 in the form of
`SPEC-FORM.md`. Two changes in flight rewrite the code of this group: `install-app` (the installer as an
application with ports) and `node-tunnel` (the node's service over a reverse tunnel, on `origin/node-tunnel-work`).
The structure below is what they leave, corrected where they leave a defect. This change writes specs only.

Order of archiving: after `stack-file-tests` and `dead-weight` (they replace `One install command sets Duq up` and
`Duq serves its public address, or the owner's web server does`, which this change therefore leaves untouched),
after `node-tunnel` (its scenario `Pipeline: A second tunnel of a name closes the first` is what the removed
`A second stream of a name ends the first` migrates to) and after `install-app`.

## Structure

| Package | One duty | Imports (besides the standard library) | Imported only by |
|---|---|---|---|
| `internal/install` | The use cases install, switch and deploy; declares `Screen` (`Dialogue`, `Steps`), `Stack`, `Machine`, `Core` | `deploy`, `internal/atomicfile`, `internal/publicaddress`, `internal/engine/adapter`, `internal/channel/adapter`, `internal/nodes`, `internal/secrets`; no `os/exec`, `net`, `net/http` | `cmd/duq`, `internal/install/screen`, `internal/install/compose` |
| `internal/install/screen` | The terminal of the installer, of the pairing and of a sign-in, styled and plain | `internal/install`, `charm.land/...`, `github.com/charmbracelet/colorprofile`, `github.com/boombuler/barcode`, `golang.org/x/term` | `cmd/duq` |
| `internal/install/compose` | `Stack`, `Machine` and `Core`: Docker, Docker Compose, the host's programs, the installed core over HTTP | `internal/install`, `internal/atomicfile` | `cmd/duq` |
| `internal/provision` | What `duq credential`, `duq node` and `duq login` do; declares `Screen` of a sign-in | `internal/secrets`, `internal/nodes`, `internal/engine/adapter` | `cmd/duq` |
| `internal/publicaddress` | `Valid(address string) bool` | — | `cmd/duq`, `internal/install` |
| `deploy` | `compose.yaml` and `.env.example`, embedded | — | `internal/install`, `test/compose` |
| `internal/nodes` | The port `Nodes`, its errors, the form of a node's name and key, `KeyHash`, the metadata of a node's tunnel | — | the core's side, `cmd/duq-node`, `internal/node` (the metadata of its tunnel), `internal/provision`, `internal/install` (`KeyDigits` of the generated key) |
| `internal/nodes/link` | `Nodes` over the tunnels the nodes open; the check of a node's key | `internal/nodes`, `internal/secrets`, `internal/gen`, gRPC, `github.com/jhump/grpctunnel` | `cmd/duq` |
| `internal/nodes/nodestest` | The contract of `Nodes` and the nodes in memory | `internal/nodes` | test files |
| `internal/node` | The node's application: `NodeService`, the loop of the tunnel; declares `Installation`, `Readiness` | `internal/gen`, `internal/nodes`, gRPC, `github.com/jhump/grpctunnel`, `github.com/cenkalti/backoff/v5`; no `os`, `os/exec`, `net`, `syscall` | `cmd/duq-node` |
| `cmd/duq-node` | The node's composition root: configuration, connection, `duq switch`, the readiness datagram, the unit's installer | `internal/node`, `internal/nodes`, `internal/environment`, `internal/atomicfile`, `internal/version`, gRPC | nothing |

Dependencies point inward: `cmd/duq` → `compose`, `screen` → `install` → the adapter declarations; `cmd/duq` →
`link` → `nodes`; `cmd/duq-node` → `node`. Nothing here imports an adapter registry, and no application package
starts a program or opens a connection.

Ports, stored data, variables and libraries are stated in the two spec deltas, one requirement each. Stored: no
table; the files of the install directory; the secrets `channel/<adapter>` and `node/<name>` in the table `secrets`,
whose DDL the capability `secrets` states.

## Budget

Working code is lines of `*.go` outside `_test.go` that are neither blank nor a comment; counted on `master` at
`797e74b` (for the node and the link, also on `origin/node-tunnel-work`, in brackets).

| Package | Working now | Tests now | Working budget | Tests budget |
|---|---|---|---|---|
| `internal/install` | 828 | 761 | 601 | 630 |
| `internal/install/screen` | 501 | 1 017 | 489 | 993 (85 of them `screentest`) |
| `internal/install/compose` | — (inside `internal/install`) | — | 134 | 0 (`test/compose`) |
| `internal/provision` | — (115 in `cmd/duq`) | — | 55 | 55 |
| `internal/publicaddress` | — (5 in `internal/install`) | — | 6 | 6 |
| `deploy` | 4 | 0 | 4 | 0 |
| `internal/nodes` | 23 | 19 | 32 | 32 |
| `internal/nodes/nodestest` | 0 | 103 | 0 | 93 |
| `internal/nodes/link` | 210 (117) | 322 (218) | 120 | 219 |
| `internal/node` | — (102) | — (257) | 94 | 272 |
| `cmd/duq-node` | 308 (202) | 518 (177) | 203 | 177 |
| **Group** | **1 874** | **2 740** | **1 738** | **2 477** |

The budgets are the lines the code holds after review round 4, where the first targets (520, 400, 110, 60, 30, 50,
100, 80, 160; 1 470 working and 1 356 of tests) did not hold. Why, package by package:

- `internal/install`, 601: the use cases hold every scenario of the delta; round 4 removed the repeated lookups of
  the engine and the channel and the dead branches, and what is left is the resolution of `.env`, the steps and the
  four ports. Its tests, 630, show each scenario through `install.Run`, `Switch` and `Deploy` on a stack in memory.
- `internal/install/screen`, 489: `Measure` and `Display`, which keep the kernel out of the screen so that its tests
  run in the test's process, and the method sets `ForPairing` and `ForSignIn` return in place of interfaces of
  `internal/install`, cost what the removed `*os.File` code saved. Its tests, 993, are the scenarios of the screen
  read off a terminal emulator; `screentest`, 85, is the one reader of it, shared with `test/compose`.
- `internal/install/compose`, 134: seven calls of Docker and one HTTP request, each with its streams, its exit
  status and the command line its failure names.
- `internal/provision` 55, `internal/nodes` 32 and `internal/nodes/nodestest` 93: what the code holds; the contract
  suite of `Nodes` and its nodes in memory are not smaller than the port's three calls with their errors.
- `internal/nodes/link` 120, `internal/node` 94 and `cmd/duq-node` 203: what `grpctunnel` and the node's composition
  root leave; the node's metadata and stop moved from `cmd/duq-node` into `node.Run` (four lines). The tests of
  `node` (272) join the real link; those of `link` (172) keep a node of their own only for what the real node cannot
  give.

The group's share of the repository's 5 000 lines is 600; the group holds 1 738.

What would bring the group nearer its share is the owner's to decide, not this change's: the removal of the choice
"who serves the public address" (`client-interface`, about 90 lines of the installer and the screen).

## Decisions

- **D-1** A requirement whose every scenario still holds is kept and not repeated. `install`: 19 kept, 3 made
  exact (`MODIFIED`), 5 replaced (`REMOVED` and `ADDED`), 15 added for the structure. `node-link`: 4 kept, 3
  replaced, 10 added.
- **D-2** Not rewritten here, because their packages belong to other groups: `A signed-out engine says so`, `The
  core does not start without an owner`, `Login status tells an error from a signed-out runtime` (`cmd/duq`, the
  engine port), `The core looks up a connected node` (`internal/api`), `The core is given a node's key by a
  command` (its use case moves to `internal/provision`; its text is exact).
- **D-3** The DDL of `secrets` is not copied: the capability `secrets` states it, and one fact has one place.
- **D-4** The budget has no check in the pipeline: the owner forbade a second conveyor on 21.12.2026. The count is
  in the pull request and is read with the change.
- **D-5** A screen is declared by the code that calls it. The installer declares `Screen`; `internal/provision`
  declares the screen of a sign-in; the pairing's dialogue declares its own. `install-app` D-1 put all three into
  `internal/install`, where two of them have no caller.

## Gaps the code must close

No change in flight covers these; each has a task.

- **G-1** `Stack` of `install-app` D-1 is `Compose`, `InCore`, `Shell`, `Pull`, `CopyProgram`. It cannot say what
  the installer needs: a status that is yes, no or an error (today `*exec.ExitError` read in the use case), a
  dialogue on the terminal that ends as an interruption on 130, a program of the host with its environment (the
  runtime's installer, `duq-node install`, `duq install` of a deployment). The ports are `Stack` (`Compose`,
  `InCore`, `Status`, `Dialogue`) and `Machine` (`Run`, `Pull`, `CopyProgram`), as the delta states them.
- **G-2** The deployment reads `GET /health` and `GET /nodes/<name>` with `net/http` inside `internal/install`,
  which D-8 of `install-app` forbids without saying where the request goes. It is the port `Core`
  (`Version(ctx, port, path)`), implemented in `internal/install/compose` with the transport `cmd/duq` gives.
- **G-3** `channel.Credential.Check` takes an `http.RoundTripper`, so the installer imports `net/http` to pass one
  through. The check takes the answer and the lookup of a variable; the transport is bound where `cmd/duq` builds
  the map of channel adapters.
- **G-4** The forwarding line `Forward https://<host>/oauth/ to http://127.0.0.1:<port>` is written to the
  installer's own stream past the screen. It is `Dialogue.Tell`; both screens print the line.
- **G-5** `internal/install/screen` is built on `*os.File` and asks the kernel for the size and the colour profile
  in three places, so its unit tests open a kernel pseudo-terminal, which the test pyramid allows only in
  `test/integration`. The styled screen is built of a reader, a writer, the size and the profile, found out once
  by the function that chooses the screen; its tests feed the terminal emulator in the test's process.
- **G-6** `internal/node` keeps `pause`, a copy by hand of gRPC's backoff with a timer under `nolint`, though
  `github.com/cenkalti/backoff/v5` is a dependency and `node-tunnel` R-3 asks for no loop written by hand. The loop
  is `backoff.Retry` with the numbers of gRPC's `backoff.DefaultConfig`, a refused key and a failed readiness
  permanent, reset after an accepted tunnel.
- **G-7** `duq deploy` cuts `DUQ_IMAGE` at its last colon without knowing there is a tag: a reference with a
  registry port and no tag loses its repository. `duq deploy` refuses a `DUQ_IMAGE` that does not end in `:<tag>`,
  naming the variable.
- **G-8** The tests are 2 740 lines over 1 874 of working code; after the changes in flight they stay above it in
  `internal/install/screen` (1 017 over 501), `internal/node` (257 over 102) and `internal/nodes/link` (218 over
  117). They are cut to the budget: one reader of the emulated screen in place of three copies, one joined pair of
  link and node for both packages' tests, tables in place of a test per case.
- **G-9** `.golangci.yaml` has no strict rule for `internal/install/compose`, `internal/provision`,
  `internal/publicaddress`, `internal/node` and `internal/nodes/link`, and the rule of `cmd/duq-node` is lax. Each
  gets the allow list of its requirement, and each is added to the rule `unnamed` of `linter-cover`.

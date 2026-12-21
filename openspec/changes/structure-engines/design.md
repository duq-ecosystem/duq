## Context

The specs of the group are written to the form of 21.12.2026: behaviour, packages, ports, stored, configuration,
libraries, budget. The structure is the target: what `master` holds once the changes in flight that own these
packages are merged, and, where none of them covers a defect, the right structure with the gap listed below.

Read for it, whole: every file of `internal/engine/**` and `internal/credentials/**` on `master`; the same packages
on the work branches of `engine-runtimes`, `native-sdk` and `node-tunnel`; the designs of `port-purity`,
`native-sdk`, `engine-runtimes`, `node-tunnel`, `edge-faults`, `install-app`, `agent-runner`, `secret-names`,
`linter-cover`; `.golangci.yaml`, `go.mod`, `deploy/compose.yaml`, `deploy/.env.example`,
`internal/migrations/0001_schema.sql`, `proto/duq/engine/v1/engine.proto`.

## Structure

Lines are working code without blank and comment lines, counted on `master` (now) and as the budget (target).

| Package | One duty | May import (besides the standard library) | Imported only by | Working code now → target | Tests now → target | Stated in |
|---|---|---|---|---|---|---|
| `internal/engine` | The port of a model call | `dialog`, `tools`; no `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall` | anyone | 100 → 50 | 53 → 37 | `engine-native` |
| `internal/engine/adapter` | What an engine adapter declares, with its sign-in's ports | `engine` | the adapters, `registry`, `process`, `enginetest`, `credentials/*`, `install`, `provision`, `cmd/duq` | 0 → 59 | 0 → 0 | `engine-native` |
| `internal/engine/registry` | The adapters by name | `adapter`, the three adapters | `cmd/duq`, `install`, `provision` | 27 → 27 | 0 → 0 | `engine-native` |
| `internal/engine/native` | The adapter of a model provider | `engine`, `adapter`, `process`, `dialog`, `tools` | `registry` | 495 → 488 | 693 → 522 | `engine-native` |
| `internal/credentials/store` | The key as a row of the store of secrets | `adapter`, `secrets` | `cmd/duq` | 30 → 31 | 60 → 28 | `engine-native` |
| `internal/engine/enginetest` | The doubles of the engine's ports | `engine`, `adapter` | tests | 0 → 0 | 0 → 126 (116 of them the doubles) | `engine-native` |
| `internal/engine/claude` | The adapter of the Claude Code CLI | `engine`, `adapter`, `process`, `mcpbridge`, `transcript`, `dialog`, `atomicfile`, `uuid`, `pty`, `midterm`, `x/ansi`, `cancelreader`, `x/term` | `registry` | 663 → 569 | 464 → 402 | `engine-claude` |
| `internal/engine/process` | What the adapters of a runtime share: the bound of a step, a started runtime, the kept runtime | `engine`, `adapter`, `mcpbridge`, `dialog`, `tools` | `native` (`Timed` alone), `claude`, `antigravity` | 117 → 246 | 97 → 286 (78 of them `processtest`) | `engine-claude` |
| `internal/engine/mcpbridge` | A step's tools offered to a runtime over MCP | `dialog`, `tools`, `version`, `github.com/modelcontextprotocol/go-sdk` | `process`, `claude`, `antigravity` | 229 → 200 | 349 → 223 | `engine-claude` |
| `internal/engine/transcript` | The text of a conversation's history | `engine`, `dialog` | `claude`, `antigravity` | 66 → 68 | 72 → 71 | `engine-claude` |
| `internal/engine/remote` | The engine port over gRPC | `engine`, `dialog`, `tools`, `internal/gen/duq/engine/v1`, `google.golang.org/grpc` | `cmd/duq` | 425 → 453 | 527 → 531 | `engine-isolation` |
| `internal/engine/antigravity` | The adapter of the Antigravity CLI | `engine`, `adapter`, `process`, `mcpbridge`, `transcript`, `dialog`, `tools`, `atomicfile`, `github.com/coder/acp-go-sdk` | `registry` | 530 → 470 | 323 → 335 | `engine-isolation` |
| `internal/credentials/file` | A runtime's sign-in in a file | `adapter`, `atomicfile` | `cmd/duq` | 37 → 37 | 76 → 30 | `engine-isolation` |
| **The group** | | | | **2 719 → 2 698** | **2 714 → 2 591** | |

Outside the group's packages, stated in `engine-command` because that spec is in the group: `internal/command`
(20 → 20, no tests) and `internal/command/enginecommand` (53 → 50, tests 157 → 50, and 20 of `commandtest`). The
sign-in specs add no package: their lines are files of the packages above and of `internal/install/screen`,
`internal/provision` and `cmd/duq`, whose budgets belong to the group of the installer.

Dependencies run one way: `cmd/duq` → `registry` → adapters → `process` → `mcpbridge`; adapters → `adapter` →
`engine` → `dialog`, `tools`. `remote` knows the port and the generated messages and no adapter. `internal/agent`
knows `engine` alone.

### The share

The group's share of the repository's 5 000 lines is 1 300. The smallest numbers that hold every capability sum to
2 698: 1 398 above the share. Nothing in the group is hand-written where a library exists once the changes in flight
land, but the native adapter's client of the provider, kept by the owner's decision of 21.12.2026 for the reason
`engine-native` states under its libraries; what remains is what three engines and one container boundary cost. By
package (the parts are read off the files and rounded; the package's number is the budget):

- `claude` 569: the reading of the CLI's stream-json lines (their types 60, the step loop and its outcomes 150, the
  progress for the watcher 45), the command, its flags and its MCP configuration 75, the adapter's frame with the
  field `spawn` that starts its command 60, and `signin.go` 180, the accepted workaround that reads the token off
  the CLI's screen because the CLI has no machine-readable sign-in. Without the workaround the package is 390.
- `antigravity` 470: the ACP client the library requires as one interface of eleven methods (nine of them refusals,
  27 lines), the sessions and the model option 70, the permission answers 55, the agent and settings files 75, the
  failures 45, the command and frame with the field `spawn` 110, the collected chunks 70, the sign-in 25.
- `remote` 453, in three files of one subject each, `client.go`, `server.go` and `wire.go`, whose package clauses
  and imports are 22 of the lines: the conversion of the port's values to the proto messages and back 110, the
  client 110, the server with the watcher's sender 90, the matching of tool calls to their results on the stream
  120. `node-tunnel` kept the matching: the tunnel serves a node's link, not a step's stream.
- `native` 488: its own client of the chat completion protocol (the request, response, chunk and usage types 80,
  the reading of the stream with the merge of tool-call deltas 85, `do` with its statuses 30), the conversion of a
  conversation with its tool rounds and of the reply 80, the step loop with its tools, tool calls and usage 137, the
  sign-in 53, the adapter 23. No library of the protocol tells a stream cut off on the way from a finished one.
- `mcpbridge` 200 and `process` 212: shared once by the two runtime adapters; without them each adapter holds its
  own copy. `process` holds the read end of a runtime's standard error, which `Stop` closes so that a child of the
  runtime holding it does not keep `Stop` waiting.
- `engine` 50, `adapter` 59 (exactly what `engine-native` lists for it), `registry` 27, `transcript` 68,
  `credentials` 68: at their floor.

The share holds only if an engine leaves the product, which is the owner's decision and no part of this change. The
budgets of the specs are the honest numbers above.

The numbers were corrected to the code after the fourth review of 21.12.2026. `adapter` holds what its requirement
lists and nothing more; `native` keeps its own client by the owner's decision. The tests grew where they now drive
the public entry for real: `Step` of `claude` and `antigravity` runs over the processes of `processtest`, which the
adapters' field `spawn` starts in place of the program; the tests of `native` show every error of an answer, the
sign-in and the stream through `New`, `Step`, `Login` and `SignedIn` alone; `remote` gained the scenario of two tool
calls answered out of order; `enginetest` holds the doubles every test shares in place of each test's own. No test
was removed that is the only test of a scenario to reach a lower number.

The fifth review moved them again. `process` grew by 34 lines: a runtime's standard error has its own pipe, read to
its end by a read deadline and a drain when `Stop` closes it, so `Stop` returns though a child holds it and the last
line is logged. The tests of `native` grew by 34 with the bound of a step and of a key's check. The bridge takes its
listener from outside, so `processtest` holds `Bridge`, a listener in the test's process, and the tools path of
`claude` and `antigravity` is tested through `Step`, which replaced the tests of their private functions: `claude`
grew by 59, `antigravity` and `mcpbridge` shrank.

### How the budget is held

By the two numbers a pull request states (the lines of working code and of tests before and after) and the lead's
reading of the diff. No step of the pipeline and no program counts them: a budget scenario is therefore titled
without `Pipeline:` and is not verified on the production installation either; it is the one kind of scenario
verified at the merge.

## Decisions

- **D-1** The Antigravity adapter has no spec of its own. Its packages and its behaviour are stated in
  `engine-isolation`, where its environment already was, and its sign-in stays in `signin-native-screens`. No new
  capability is created by a change that writes structure.
- **D-2** A package's budget is stated in exactly one spec. A spec that uses a file of another's package names the
  file's lines and says where they are counted.
- **D-3** `adapter.Config` is stated as the target of the reading's finding (`result7` F2): what every adapter gets
  (`Model`, `Timeout`, `Log`, `Credentials`), the place of a runtime (`Place`: `Command`, `Dir`, `Path`) and the
  provider (`Provider`: `URL`, `Transport`). `port-purity` moves the type unchanged; the split is gap G-1.
- **D-4** The DDL of the table `secrets` is quoted in `engine-native` because the engine's one stored row lies
  there; the table's owner is the capability `secrets`.

## Gaps the code must close

No change in flight covers these.

- **G-1** `adapter.Config` is one struct of fields "for an adapter that…": every adapter is given the fields of the
  others. Target: `Config` with `Place` and `Provider` as stated in `engine-native`; `cmd/duq` fills `Place` for an
  adapter with a runtime and `Provider` for one without, and reads `DUQ_ENGINE_COMMAND`, `DUQ_ENGINE_DIR` and
  `PATH` for the first kind only.
- **G-2** `deploy/compose.yaml` gives the core `DUQ_ENGINE_COMMAND` and `DUQ_ENGINE_DIR`, which a core that starts no
  program does not read once G-1 is done. They leave the core's service; the service `engine` alone holds them.
- **G-3** Tests are above the working code in `enginecommand` (157 against 53). They are cut to their number by tables
  in place of repeated bodies and by removing a test another already shows, never by removing the only test of a
  scenario.
- **G-4** The test files of `native`, `remote` and `cmd/duq` declare their own doubles of `engine.Engine`,
  `adapter.Credentials` and `adapter.Dialogue`. They use `internal/engine/enginetest` once `agent-runner` brings it.
- **G-5** `allowsTool` of `antigravity` keeps the one form of a tool's name the runtime is observed to send on the
  production installation.
- **G-6** The pipeline scenarios added by this change that no unit test shows yet get their tests: the list is made
  by reading each added `Pipeline:` scenario against the tests on `master` after the changes in flight.

## Risks

The target shape is read off branches that are not merged; a change in flight that lands otherwise makes a
requirement here wrong. The archive of this change is therefore its last task, after the gaps, and the requirement
is corrected in this change before it.

The change `stack-file-tests`, not archived yet, removes the same two requirements of `engine-isolation` and adds
them as `…, verified on the stack`, the second still naming a bus and NATS. If it is archived first, the two
`REMOVED` entries of this change's delta name those two requirements instead, with the same reasons; the scenarios
this change keeps are the ones it keeps.

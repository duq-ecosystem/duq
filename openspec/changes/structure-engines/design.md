## Context

The specs of the group are written to the form of 21.12.2026: behaviour, packages, ports, stored, configuration,
libraries. The structure is the target: what `master` holds once the changes in flight that own these
packages are merged, and, where none of them covers a defect, the right structure with the gap listed below.

Read for it, whole: every file of `internal/engine/**` and `internal/credentials/**` on `master`; the same packages
on the work branches of `engine-runtimes`, `native-sdk` and `node-tunnel`; the designs of `port-purity`,
`native-sdk`, `engine-runtimes`, `node-tunnel`, `edge-faults`, `install-app`, `agent-runner`, `secret-names`,
`linter-cover`; `.golangci.yaml`, `go.mod`, `deploy/compose.yaml`, `deploy/.env.example`,
`internal/migrations/0001_schema.sql`, `proto/duq/engine/v1/engine.proto`.

## Structure

| Package | One duty | May import (besides the standard library) | Imported only by | Stated in |
|---|---|---|---|---|
| `internal/engine` | The port of a model call | `dialog`, `tools`; no `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall` | anyone | `engine-native` |
| `internal/engine/adapter` | What an engine adapter declares, with its sign-in's ports | `engine` | the adapters, `registry`, `process`, `enginetest`, `credentials/*`, `install`, `provision`, `cmd/duq` | `engine-native` |
| `internal/engine/registry` | The adapters by name | `adapter`, the three adapters | `cmd/duq`, `install`, `provision` | `engine-native` |
| `internal/engine/native` | The adapter of a model provider | `engine`, `adapter`, `process`, `dialog`, `tools` | `registry` | `engine-native` |
| `internal/credentials/store` | The key as a row of the store of secrets | `adapter`, `secrets` | `cmd/duq` | `engine-native` |
| `internal/engine/enginetest` | The doubles of the engine's ports | `engine`, `adapter` | tests | `engine-native` |
| `internal/engine/claude` | The adapter of the Claude Code CLI | `engine`, `adapter`, `process`, `mcpbridge`, `transcript`, `dialog`, `atomicfile`, `uuid`, `pty`, `midterm`, `x/ansi`, `cancelreader`, `x/term` | `registry` | `engine-claude` |
| `internal/engine/process` | What the adapters of a runtime share: the bound of a step, a started runtime, the kept runtime | `engine`, `adapter`, `mcpbridge`, `dialog`, `tools` | `native` (`Timed` alone), `claude`, `antigravity` | `engine-claude` |
| `internal/engine/mcpbridge` | A step's tools offered to a runtime over MCP, served by a listener given from outside | `dialog`, `tools`, `version`, `github.com/modelcontextprotocol/go-sdk` | `process`, `claude`, `antigravity` | `engine-claude` |
| `internal/engine/transcript` | The text of a conversation's history | `engine`, `dialog` | `claude`, `antigravity` | `engine-claude` |
| `internal/engine/remote` | The engine port over gRPC | `engine`, `dialog`, `tools`, `internal/gen/duq/engine/v1`, `google.golang.org/grpc` | `cmd/duq` | `engine-isolation` |
| `internal/engine/antigravity` | The adapter of the Antigravity CLI | `engine`, `adapter`, `process`, `mcpbridge`, `transcript`, `dialog`, `tools`, `atomicfile`, `github.com/coder/acp-go-sdk` | `registry` | `engine-isolation` |
| `internal/credentials/file` | A runtime's sign-in in a file | `adapter`, `atomicfile` | `cmd/duq` | `engine-isolation` |

Outside the group's packages, stated in `engine-command` because that spec is in the group: `internal/command` and
`internal/command/enginecommand`. The sign-in specs add no package: they are files of the packages above and of
`internal/install/screen`, `internal/provision` and `cmd/duq`.

Dependencies run one way: `cmd/duq` → `registry` → adapters → `process` → `mcpbridge`; adapters → `adapter` →
`engine` → `dialog`, `tools`. `remote` knows the port and the generated messages and no adapter. `internal/agent`
knows `engine` alone.

Nothing in the group is hand-written where a library exists once the changes in flight land, but the native
adapter's client of the provider, kept by the owner's decision of 21.12.2026 for the reason `engine-native` states
under its libraries. `signin.go` of `claude` is the accepted workaround that reads the token off the CLI's screen,
because the CLI has no machine-readable sign-in. `remote` keeps the matching of tool calls to their results on the
stream: the tunnel of `node-tunnel` serves a node's link, not a step's stream. `process` holds the read end of a
runtime's standard error, read to its end by a read deadline and a drain when `Stop` closes it, so that `Stop`
returns though a child of the runtime holds it, and the last line is logged.

The adapters' tests drive the public entry: `Step` of `claude` and `antigravity` runs over the processes of
`processtest`, which the adapters' field `spawn` starts in place of the program. The bridge is given its listener
from outside: the adapters give it `mcpbridge.Loopback`, and their tests give it `processtest.Bridge`, a listener in
the test's process, so the tools path of `claude` and `antigravity` is tested through `Step`. The tests of `native`
show every error of an answer, the sign-in and the stream through `New`, `Step`, `Login` and `SignedIn` alone;
`enginetest` holds the doubles every test shares in place of each test's own.

## Decisions

- **D-1** The Antigravity adapter has no spec of its own. Its packages and its behaviour are stated in
  `engine-isolation`, where its environment already was, and its sign-in stays in `signin-native-screens`. No new
  capability is created by a change that writes structure.
- **D-2** A package is stated in exactly one spec. A spec that uses a file of another's package names the file and
  the spec that states its package.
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
- **G-3** The tests of `enginecommand` repeat their bodies. They become tables in place of repeated bodies, and a
  test another already shows is removed, never the only test of a scenario.
- **G-4** The test files of `native`, `remote` and `cmd/duq` declare their own doubles of `engine.Engine`,
  `adapter.Credentials` and `adapter.Dialogue`. They use `internal/engine/enginetest` once `agent-runner` brings it.
- **G-5** `allowsTool` of `antigravity` allows a call of an offered tool in the forms the runtime may send it:
  `call_mcp_tool` whose input names the server `duq` and the tool, and the tool's name behind `mcp__duq__`,
  `mcp_duq_` or `duq/`; every rejected call is logged at warn as `tool rejected` with its name. Corrected from "the one
  form read from the production log" because the real `agy acp` calls Duq's tools in a prefixed form on production,
  and which single prefixed form it uses has not been read from a log (an accepted call is not logged), so the three
  are kept and no narrowing is decided.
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

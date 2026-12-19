# Tasks

Every task goes by the cycle of `AGENTS.md`: one scenario, one test seen to fail for the reason expected, then only the
code that makes it pass. One commit per task.

## 1. The node's request

- [x] 1.1 `proto/duq/node/v1/link.proto`, `internal/gen` (generated), `internal/nodes`, `internal/nodes/nodestest`
      (D-1): `SwitchEngine` in the port, `Memory` and the contract suite, covering
      `Pipeline: A switch asked of a name without a node is not connected`. Verified by `buf lint proto` and
      `go test -short -race -count=1 ./internal/nodes/...`
- [x] 1.2 `internal/nodes/link`, `cmd/duq-node` (D-1, D-2): `Link.SwitchEngine`, the node's answer with
      `program.switchEngine`, `runSwitch`, covering `Pipeline: A switch request is answered by the connected node`,
      `Pipeline: A switch that fails on the node returns its text` and
      `Pipeline: A switch that waits when the stream ends fails as disconnected`, in the tests that join the link and
      the node today. Verified by `go test -short -race -count=1 ./internal/nodes/... ./cmd/duq-node/ ./cmd/duq/`

- [x] 1.3 `cmd/duq-node/switch.go` (D-2): `switchEnvironment`, covering
      `Pipeline: The switch is given only the home directory and the path`; `runSwitch` gives the program that
      environment. Verified by `go test -short -race -count=1 ./cmd/duq-node/`

## 2. Choices in the channel

- [x] 2.1 `internal/channel`, `internal/channel/telegram/choice.go` (D-3), covering
      `Pipeline: Telegram sends the choices as one row of inline buttons` and
      `Pipeline: Telegram hands a press on a choice to the core`. Verified by
      `go test -short -race -count=1 ./internal/channel/...`

## 3. The command

- [x] 3.1 `internal/agent/engine.go`, `internal/agent/agent.go` (D-4): `Engines`, the menu and the switch, covering
      every `Pipeline:` scenario of the requirements `The engine command shows the engine`,
      `A press or a name switches the engine`, `A switch that fails is told with its cause` and
      `The engine command is the owner's and leaves no input`. Verified by
      `go test -short -race -count=1 ./internal/agent/`
- [x] 3.2 `cmd/duq`, `deploy/compose.yaml` (D-5), covering `Pipeline: The core does not start without the node's name`.
      Verified by `go test -short -race -count=1 ./cmd/duq/`
- [x] 3.3 `AGENTS.md`: the rows of `cmd/duq-node`, `internal/channel`, `internal/channel/telegram`, `internal/nodes`,
      `internal/nodes/link`, `internal/agent` and `deploy/compose.yaml` name what this change added

## 4. Checks and production

- [ ] 4.1 `go build ./...`, `go tool -modfile=tools/deps/go.mod golangci-lint run`,
      `go tool -modfile=tools/deps/go.mod buf lint proto`, `go test -short -race -count=1 ./...`,
      `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict`
- [ ] 4.2 Pull request, CI green, merged by rebase, deployed; on production the scenarios
      `The engine command shows the engine and the buttons`, `A press switches the engine`,
      `A name switches the engine` and `An unknown engine is refused in the chat` are verified in the real Telegram,
      and production stays on `antigravity`

## Workflow follow-up

- Archive with `openspec-archive-change`; `docs/capabilities.md` marks `engine-command` done.

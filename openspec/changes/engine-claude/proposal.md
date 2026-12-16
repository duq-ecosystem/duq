## Why

Duq has two engines: a vendor's runtime by subscription (Antigravity) and its own engine by API key. The third engine
of `A-11` is Claude by subscription. The owner of a Claude subscription gets Duq on Claude without an API bill.

## What Changes

- A third engine adapter, `claude`: it runs the unmodified Claude Code CLI as a child process, one process per step,
  and speaks its documented stream-json protocol. There is no Go Agent SDK; the official SDKs drive the same CLI the
  same way.
- The CLI runs with no tools, no settings, no MCP servers and Duq's own system text in place of its own.
- The CLI's sessions are a cache of the context, as with Antigravity: a step continues the session of the last
  answer, and a session the CLI does not have is built again from the context.
- The sign-in is the CLI's own: the installer runs `claude auth login` on its terminal and the owner signs in with
  their own subscription. Duq never reads, stores or passes on the credentials.
- The adapter never lets an API key of the environment reach the CLI: a step is paid by the subscription only.
- The installer offers three engines and installs the CLI with the vendor's installer.
- The conformance suite runs every scenario against three adapters.

## What is stored

Nothing new by Duq. The CLI keeps its credentials and its session transcripts in the engine's directory (the volume
`engine-data`), under `claude`. No table, no event and no variable is added.

## Deliberately absent

- Tools, MCP servers, skills, subagents, hooks, images: their capabilities add them to every engine.
- Streaming of the answer and a choice of the reasoning effort.
- `claude setup-token` and `CLAUDE_CODE_OAUTH_TOKEN`: they would make Duq keep a subscription token.
- Retries and waiting on a usage limit: a failed call fails the turn.
- Cost accounting, the CLI's rate limit events, and its automatic compaction (turned off: the context is Duq's).
- Switching production to this engine: it is done by the owner's word after this change.

## Capabilities

### New Capabilities

- `engine-claude`: Duq runs on Claude by the owner's subscription.

### Modified Capabilities

- `install`: three engines are offered.

## Impact

- `internal/engine/claude` (new), `internal/engine/registry`.
- `test/doubles/claude` (new, with the recorded exchanges in `testdata`), `test/conformance`, `test/e2e`.
- `docs/architecture.md` (`A-11`), `docs/capabilities.md`, `AGENTS.md`, `README.md`, `.golangci.yml`.
- No new dependency: `os/exec` and `encoding/json`; `github.com/google/uuid` is already a dependency if a session
  identifier needs one, otherwise `crypto/rand`.

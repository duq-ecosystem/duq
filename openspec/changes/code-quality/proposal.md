## Why

The repository is to be exemplary for Go and for the development of AI agents. A line-by-line audit of every package
but `internal/connectors` (restructured by `connector-hardening`) against Effective Go, Go Code Review Comments, the
Google Go Style Guide and the Boundaries of `AGENTS.md` found 20 defects a reviewer would block and 68 a reviewer
would request, though the linter reported none: the linter is configured too narrowly to hold the rules the project
states. Among them: a file descriptor leaked at every restart of a runtime, a model's malformed tool call that stops
the core for good, errors and unknown frames dropped silently, tests that import an adapter or pass whatever the code
does, a text that tells the owner tools "are not available yet".

## What Changes

- The linter enforces the guidelines: the linters of D-1 are enabled, and every issue they report is fixed.
- Every finding of the audit is fixed where it originates; `tasks.md` lists each with its file and its fix.
- Four findings change what somebody observes (D-2): the text of a rejected built-in tool; a tool call whose
  arguments are not JSON; a failure of the core inside a tool call of a vendor's runtime; an unknown frame on a
  node's link. One adds a variable, `DUQ_TELEGRAM_POLL_GRACE`.
- The channel port gains its in-memory implementation `internal/channel/channeltest`, as every other port has.

Stored: nothing new; no table, no dependency.

Deliberately absent (D-3): resource limits and `read_only` of the stack's services; enums in `proto/`; a UUID
library; a rename of `internal/credentials/file`; the derived variables of `deploy/.env.example` and the service
`edge`, which `client-interface` replaces.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `test-pyramid`: the pipeline holds the Go guidelines by its linters; a test names no adapter and runs in parallel.
- `architecture`: the text of a rejected tool; a call with arguments that are not JSON; a core failure inside a
  tool call; an unknown frame of a node's link.
- `telegram-text-turn`, `engine-native`: the text of a rejected tool.

## Impact

Every package of `internal/` but `internal/connectors`, `cmd/duq`, `cmd/duq-node`, `proto/` (the unused `Step` RPC
is removed), `deploy/compose.yaml`, `deploy/.env.example`, `Dockerfile`, `scripts/install.sh`, `.github/workflows/`,
`.golangci.yaml`, `test/`. Implemented after `connector-hardening` and `core-structure`.

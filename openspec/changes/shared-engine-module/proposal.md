# Change: Delegate engine wire protocols to github.com/duq-ecosystem/engine

## Why

`duq` and `duq-swarm` duplicated wire protocol code for Antigravity (ACP), Claude Code (`stream-json`), and OpenAI-compatible Chat Completions SSE (`native`). Extracting the protocol layer into the public `github.com/duq-ecosystem/engine` Go module ensures one shared protocol implementation across both repositories while keeping Duq's locked-down policy adapters unchanged.

## What Changes

- Import `github.com/duq-ecosystem/engine` (`engine`, `antigravity`, `claude`, `native`) in `duq`'s engine adapters.
- Replace `internal/engine/native/stream.go` and duplicate wire types/HTTP request handling with `github.com/duq-ecosystem/engine/native`.
- Delegate Antigravity ACP constants, steer version check, error-code check, MCP/meta builders, session configuration, and usage parsing to `github.com/duq-ecosystem/engine/antigravity`.
- Delegate Claude `stream-json` user message block encoding and usage types to `github.com/duq-ecosystem/engine/claude`.
- Allow `github.com/duq-ecosystem/engine` packages in `.golangci.yaml` depguard rules for `engine-antigravity`, `engine-claude`, and `engine-native`.

## Impact

- Affected specs: `engine-native`, `engine-claude`
- Affected code: `go.mod`, `.golangci.yaml`, `internal/engine/native/*`, `internal/engine/antigravity/*`, `internal/engine/claude/*`

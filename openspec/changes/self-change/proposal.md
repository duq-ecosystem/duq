## Why

Duq connects to external task boards (`duq-hub` over MCP) and external coding-agent swarms (`duq-swarm` over A2A) so the owner talks only to Duq while Duq coordinates high-level tasks across project orchestrators. Today two gaps break that loop out of the box:
1. `internal/connectors/mcp` discards `InitializeResult.Instructions`, and `internal/discovery` never surfaces server protocol instructions to the model, leaving Duq blind to the connected board and swarm workflow protocols while `A-21` forbids hardcoding board rules in core.
2. `internal/connectors/mcp` ignores `ToolAnnotations.ReadOnlyHint` and `internal/connectors/a2a` gates read-only `get_task` as `asks` by default, creating unnecessary confirmation cards on read-only status checks.

## What Changes

- Add optional 1-method `connectors.Instructed` (`Instructions() string`, keeping every port interface `<= 5` methods per `A-4`) and `Definition.ReadOnly bool` to `internal/connectors`.
- Implement `Instructions()` (UTF-8-bounded to `2048` bytes) and `ReadOnly` (`ToolAnnotations.ReadOnlyHint`) in `internal/connectors/mcp`, and implement `Instructions()` (Agent Card summary and skills) plus `ReadOnly: true` on `get_task` in `internal/connectors/a2a`.
- Default `ReadOnly` tools of A2A connectors and verified (`checked`) curated MCP connectors to `free` (`Consequences: false`) when no explicit owner decision exists in `connector_tools`, while keeping untrusted arbitrary MCP servers at `asks` and preserving explicit owner `asks`/`free`/`off` overrides.
- Forward non-empty group instructions through `tools.Group.Instructions` into `tool_search` (`"instructions": {"<server>": "..."}`) and `tool_describe` (`"instructions": "..."`) with `omitempty`, leaving `engine.Request.System` byte-for-byte unchanged (`prompt-cache`).
- Mark `self-change` as `done` in `docs/capabilities.md`.

## Capabilities

### New Capabilities

- `self-change`: Duq coordinates high-level development tasks across an external MCP task board and an external A2A agent system using server-supplied protocol instructions and read-only status inspection without core board hardcoding (`A-1`, `A-17`, `A-21`).

### Modified Capabilities

- `delegated-tasks`: `get_task` defaults to `ReadOnly: true` (`free` unless overridden by the owner) and A2A sessions expose Agent Card protocol instructions via `connectors.Instructed`.
- `tool-discovery`: `tool_search` and `tool_describe` surface non-empty server `instructions` (`omitempty`) from `tools.Group` without asking servers at `List` time or mutating `engine.Request.System`.

## Impact

- `internal/connectors`, `internal/connectors/connectorstest`, `internal/connectors/mcp`, `internal/connectors/a2a`, `internal/connectors/manager`, `internal/tools`, `internal/discovery`, `docs/capabilities.md`.
- Zero SQL migrations, zero `.env.example` changes, zero new dependencies.

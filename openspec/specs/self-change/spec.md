# self-change Specification

## Purpose

Duq coordinates tasks across connected task boards and external Agent2Agent (A2A) coding swarms without embedding board-specific or coding-agent logic in the core (`A-1`, `A-12`, `A-17`, `A-21`): connected servers share bounded usage and workflow instructions through tool discovery without mutating `engine.Request.System`, and read-only tools of A2A and verified catalogue servers run freely by default unless the owner overrides them.

## Requirements

### Requirement: Server protocol instructions and read-only defaults for coordinator workflows

`connectors.Session` MAY implement `connectors.Instructed` (`Instructions() string`, UTF-8-cut at `2048` bytes) and mark `Definition.ReadOnly` (MCP `ReadOnlyHint` or A2A `get_task` and `list_tasks`). `connectors/manager` SHALL default `ReadOnly` tools of A2A and `checked` MCP connectors to `free` unless overridden by the owner (keeping unchecked servers at `asks`), and SHALL attach session instructions to `tools.Group` (`A-4`, `A-12`, `A-21`).

#### Scenario: The owner gives Duq a task and Duq coordinates it through the board and delegated swarm
- **GIVEN** the production installation connected to the MCP task board (`duq-hub`) and the A2A coding swarm (`duq-swarm`)
- **WHEN** the owner asks Duq in Telegram to coordinate a task with the external project orchestrator
- **THEN** Duq discovers the server instructions via `tool_search`, inspects board and A2A task status without extra confirmation cards on read-only tools, delegates the task, and reports the outcome to the owner

#### Scenario: Pipeline: MCP session exposes UTF-8 bounded InitializeResult instructions and ReadOnlyHint definitions
- **GIVEN** an MCP server advertising `InitializeResult.Instructions` longer than `2048` multi-byte UTF-8 bytes, a tool `card_get` with `ReadOnlyHint: true`, and a tool `card_create` without `ReadOnlyHint`
- **WHEN** `mcp.Client.Open` opens a session and calls `Instructions()` and `Tools()`
- **THEN** `Instructions()` returns a valid UTF-8 prefix of at most `2048` bytes, `card_get` has `ReadOnly == true`, and `card_create` has `ReadOnly == false`

#### Scenario: Pipeline: Checked MCP and A2A read-only tools default to free while unchecked servers and owner overrides hold
- **GIVEN** `manager.Manager` with a curated checked MCP connector listing `read_card` (`ReadOnly: true`) and `write_card` (`ReadOnly: false`), an unchecked MCP connector listing `peek` (`ReadOnly: true`), and an A2A connector listing `send_task`, `get_task` (`ReadOnly: true`), `list_tasks` (`ReadOnly: true`), and `cancel_task`
- **WHEN** tools are built before any owner decision, and the owner then sets `read_card`, `get_task`, and `list_tasks` to `asks` via `SetTools`
- **THEN** initially `read_card`, `get_task`, and `list_tasks` run as `free` (`Consequences == false`) while `write_card`, `peek`, `send_task`, and `cancel_task` run as `asks` (`Consequences == true`), and after `SetTools` `read_card`, `get_task`, and `list_tasks` run as `asks`

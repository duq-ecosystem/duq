# Proposal

## Why

Duq is meant to do everything, and one conversation cannot hold everything: the fuller a model's context, the worse it
recalls. This change lays down how Duq's context is divided (`docs/capabilities.md`, order 2): the owner talks to one
lead agent whose context stays small, and work of one area is done by a specialist agent in a context of its own,
which hands back only a short result.

## What Changes

- Agents are defined in the repository: the lead `duq` and the specialists, each a file with a one-line description
  and its instructions. The specialists are the roles the project is built around: `steward` (the owner's notes, mail,
  calendar, and home), `shopper` (finding and ordering goods), and the self-development team `architect`, `builder`,
  `qa`, and `sre`.
- The lead gets its instructions and the list of specialists as system text, and one tool, `delegate(agent, task)`.
- `delegate` runs one turn of the named specialist in a new engine session with the specialist's instructions and
  returns its answer to the lead. Nothing else of the specialist's work enters the lead's context. A specialist does
  not see the conversation, has no tools, and cannot delegate.
- The engine interface gains the system text of a session and a tool server; the node serves the tools over the
  Model Context Protocol on a loopback port. Every tool that is not ours is still refused.
- `docs/architecture.md` gains the rules of context division (A-17 to A-20).

## What is stored

Nothing new. A specialist's turn lives inside the lead's turn on the node: no table, no bus message. Agent
definitions are files compiled into the node.

## Deliberately absent

- No tools for specialists yet: each area's tools arrive with its capability. Until then a specialist answers from
  its instructions and the task alone, and its instructions say so.
- No conversation between specialists, no specialist that continues an earlier delegation, no parallel delegations
  designed for; each delegation is independent.
- No agents edited by the owner at run time.
- No compaction of the lead's conversation by us and no command to start a new conversation.
- No display of a specialist's progress in the chat.

## Impact

`internal/engine` (interface), `internal/engine/agy`, new `internal/agents`, new `internal/node/tools.go`,
`internal/node/turns.go`, the engine double, the conformance suite, `test/e2e`, `docs/architecture.md`,
`docs/capabilities.md`, `AGENTS.md`. New dependency: `github.com/modelcontextprotocol/go-sdk` v1.9.1.

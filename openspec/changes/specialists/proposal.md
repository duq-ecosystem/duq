# Proposal

## Why

Duq is meant to do everything, and one conversation cannot hold everything: the fuller a model's context, the worse it
recalls. This change lays down how Duq's context is divided and how Duq is extended (`docs/capabilities.md`, order
2): the owner talks to one lead agent whose context stays small; the work of a subject area is done by that area's
specialist in a context of its own, which hands back only a short result; and a subject area is added as one
package, without code.

## What Changes

- A **domain** is a directory: a description of one line (what the lead sees), the instructions of the domain's
  specialist, and the addresses of the domain's tool servers (Model Context Protocol). Adding the directory adds the
  specialist with its tools.
- Duq ships five domains in that same form: `secretary` (mail, calendar, files, notes, documents), `steward` (the
  home and its music), `scout` (information from outside: the web, news, weather, places), `shopper` (goods and
  orders), `operator` (actions on the owner's devices). They have no tool servers yet; each area's tools arrive with
  its capability.
- The node reads more domains from the directory named by `DUQ_NODE_DOMAINS_DIR`. A private domain lives outside this
  repository and is installed by putting its directory there.
- The lead gets its instructions and one line per domain as system text, and one tool, `delegate(agent, task)`.
- `delegate` runs one turn of the named domain's specialist in a new engine session with the specialist's
  instructions and the domain's tool servers, and returns its answer to the lead. Nothing else of the specialist's
  work enters the lead's context. A specialist does not see the conversation, cannot delegate, and can use only the
  tools of its own domain.
- A domain may instead bring its own runtime: it names a tool server with the tool `run`, and its delegations go
  there. Behind it can be one agent or many.
- The engine interface gains the system text and the tool servers of a session. A tool that is not of the session's
  tool servers is still refused.
- `docs/architecture.md` gains the rules of context division and of domains (A-17 to A-21).

## What is stored

Nothing new in Postgres. A specialist's turn lives inside the lead's turn on the node: no table, no bus message. A
domain is files: compiled into the node, or in `DUQ_NODE_DOMAINS_DIR`.

## Deliberately absent

- No protocol of our own for tools: the port is the Model Context Protocol over HTTP. Duq does not start, stop, or
  watch a domain's tool server.
- No catalogue, download, version, or dependency of domains, and no loading while the node runs: the owner puts a
  directory in place and restarts the node.
- No skills inside a domain yet (A-20 names them; they arrive with the first domain that needs them).
- No conversation between specialists, no continued delegation; each delegation is independent.
- No compaction of the lead's conversation by us and no command to start a new conversation.
- No display of a specialist's progress in the chat.
- No approval step before a domain's tool acts: tools with consequences wait for `owner-approval` (A-12).

## Impact

`internal/engine` (interface), `internal/engine/agy`, new `internal/agents`, new `internal/node/tools.go`,
`internal/node` (configuration, turns), the engine double, a tool server double, the conformance suite, `test/e2e`,
`test/compose`, `.env.example`, `README.md`, `docs/architecture.md`, `docs/capabilities.md`, `AGENTS.md`. New
dependency: `github.com/modelcontextprotocol/go-sdk` v1.9.1.

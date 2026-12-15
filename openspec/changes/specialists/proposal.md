# Proposal

## Why

`specialists` shipped two ways for the node to reach a domain: a domain made of files is run by the node directly,
and only a domain with its own runtime is reached through its tool server. The owner's requirement is one interface:
Duq knows a domain's function and when to call it, never what is behind it.

## What Changes

- Every domain is reached in one way: the tool `run(task) → text` of the domain's runner, a tool server (Model
  Context Protocol).
- A domain made of files (description, instructions, tools) gets its runner from Duq: the node's standard runner
  serves `run` for it and runs the specialist. A domain that names its own `runner` is reached there. The node's
  `delegate` no longer distinguishes them.
- `docs/architecture.md`, A-21 states the single interface.

## What is stored

Nothing changes.

## Deliberately absent

- No change of the domain directory's form and no change for the lead: `delegate(agent, task)` stays.
- No second process: the standard runner is served by the node's existing tool server.

## Impact

`internal/agents`, `internal/node/tools.go`, tests in `test/e2e`, `docs/architecture.md`, `README.md`.

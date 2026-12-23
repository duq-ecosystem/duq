## Why

The requirement in force, `The model gets the context from the journal` (`architecture`): "The runtime SHALL get
Duq's system text in place of its own". On the engine `antigravity` it did not hold: the agent file `duq` lacked
`excludeDefaultComponents: true`, and without it the runtime appends its standard sections of the system prompt after
the body of an agent file (https://antigravity.google/docs/subagents). Every request to the model carried the
vendor's instructions after Duq's.

Measured through the adapter on the CLI 1.6.3 with a short system text: a first message without tools took about
2,060 input tokens, and takes 459 with the property; the last model call of a step with one tool took about 2,590,
and takes about 870.

## What Changes

- The agent file the adapter writes says `excludeDefaultComponents: true`. The rest of the file, the runtime's
  command, the session requests and the permission rule stay as they are.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-isolation`: the agent file holds none of the runtime's default components.
- `architecture`: the scenario of the agent file states the property.

## Requirements of open changes this change builds on

| Capability | Requirement | Latest text in |
|---|---|---|
| `engine-isolation` | `The Antigravity engine runs the Antigravity CLI` | `runtime-contract` (MODIFIED) |

## What is stored

Nothing new. The agent file is written before a start of the runtime, as before.

## What is deliberately absent

- A variable or a flag that turns the default components on, and a fallback for a runtime that does not know the
  property.
- A change of Duq's system text to replace what the vendor's sections said.

## Impact

Code: `internal/engine/antigravity/antigravity.go` (`agentFile`). Tests: `antigravity_test.go` beside it.
Configuration, dependencies, migrations: none.

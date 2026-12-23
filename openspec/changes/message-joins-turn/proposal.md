## Why

The owner writes `one`. Duq works on it for minutes, with tools. The owner adds `not that file, the other one`. The model
does not see it: it finishes the wrong work, answers, and only then reads the correction as a turn of its own. The engine
port has no way in for a message once a step has begun.

## What Changes

- A message the owner sends while Duq works is given to the model at the next point where the model can read it. Duq goes
  on with it in mind and gives one answer.
- Several messages sent in a row are read in one turn.
- A message the model did not read is the next turn, as before; none is lost and none is answered twice.
- A command, a press on a button and a message that closes an approval card keep their order: nothing overtakes them.

## Capabilities

### New Capabilities

- `message-joins-turn`: which message joins the running turn, what the journal holds of it, and what a failure leaves

### Modified Capabilities

- `engine-native`: the port takes messages during a step and says how many the model read; the text of a reply that went on
  after an answer; the suite of every engine
- `engine-claude`: the CLI is asked to replay the messages it takes, and a step ends at the result after the last one
- `engine-isolation`: a later prompt in the running session of the Antigravity CLI, its usage, and the service's messages
- `live-answer`: the draft of a step that went on after an answer
- `telegram-text-turn`: a second message, and the events of a turn that took one
- `input-types`: the order of the inputs
- `start-signal`: a message sent during a turn, and the command as a barrier

## Impact

`internal/engine` and its adapters, `internal/engine/remote`, `proto/duq/engine/v2` (additions only), `internal/agent`,
`docs/capabilities.md`. One new type of event, `turn.joined`, in the table `events`: that a message was read in another
turn is a fact of the conversation, and without it a start would answer the message again. No table, variable, process or
dependency is added.

A core older than this change does not start on a journal that holds `turn.joined`, as with every new type of event.

Deliberately absent: a command that stops a turn, which the owner declined; the message inside a tool's result, where any
server could speak as the owner; a step cut and begun again, which would run its tools twice; a confirmation that a message
was taken.

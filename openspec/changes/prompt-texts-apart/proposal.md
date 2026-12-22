## Why

`transcript.Prompt` gave an adapter of a vendor's CLI one text per part of a prompt: the summary, the history block,
and each message after the last assistant message. `claude` and `antigravity` each sent them as the text blocks of
one user message. A runtime reads the text blocks of one prompt as one text and puts nothing between them, so the
model read the end of one part and the beginning of the next as one line: two messages of the owner in a row, or a
message and the core's note after it, arrived as one word after another with no break.

The requirement in force is `context-compaction`, "The model gets the summary and the latest turns": the model is
given "the messages of the turns the summary does not reach, word for word". Messages run together are not the
messages word for word.

The origin is the form of what `Prompt` returns. It returned the parts and left to each adapter, and through it to
each runtime, what stands between them; nothing in Duq wrote the boundary.

## What Changes

- `transcript.Prompt` returns one text: the parts in their order, each apart from the next by one empty line. The
  boundary is written in the one place that builds the prompt's text.
- `claude` and `antigravity` send that text as the one text block of the user message. The loop over the texts in
  `claude` (`send`) and the function `blocks` of `antigravity` go.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: `Prompt` gives one text, its parts apart by an empty line.

## Requirements of open changes this change builds on

- `runtime-contract`, `The package internal/engine/transcript is the text of a history`: that change's delta of the
  requirement adds the escaping of the history and its scenario. This change's delta holds that text with "one text
  per message" turned into "the messages", and the same words are changed in that change's delta, so
  either order of the two archives leaves the same requirement.

## Impact

Code: `internal/engine/transcript` (`Prompt`), `internal/engine/claude` (`send`, `call`),
`internal/engine/antigravity` (`Step`; `blocks` deleted).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No separator written by an adapter: a second adapter would write a second one.
- No element around a message after the last assistant message: the runtime is given the message as the owner
  wrote it.
- No change of the engine `native`, which sends each message as a message of the provider's protocol.
- No new recording of the Antigravity runtime: the recordings hold the prompts Duq sent when they were taken, and
  the replay reads of a prompt only its method and identifier.

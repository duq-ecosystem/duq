## Why

Found on the production installation on 22.12.2026, engine `antigravity`: the owner sent a message and the model
answered that the latest message had not reached it.

The Antigravity CLI passes the model at most 192,000 bytes of one request, the request being the texts of a
`session/prompt` joined and wrapped by the runtime, and drops the rest without an error. The Antigravity adapter
gives a fresh session, one that holds none of the earlier messages, the whole context as one request: the summary,
the block `<conversation_history>` and the messages after the last answer (`transcript.Prompt`, sent whole by `Step`
of `internal/engine/antigravity/antigravity.go`). The end of that request is the owner's latest message, so a
conversation longer than the bound loses exactly it, in every fresh session: after a failed turn, after a session
the runtime lost, after a compaction, after a switch of the engine.

Measured on production for this change (`design.md`): the bound is of one request and not of a block, and each
request of a session is bounded apart. A text given to one session in two requests reached the model whole. So the
origin is not the size of the context, which the model takes, but that the adapter puts into one request more than
the runtime carries in one.

## What Changes

- The Antigravity adapter gives the runtime no request above 191,589 bytes, the most it was measured to pass with
  nothing cut. A prompt above that is given to the same session as several requests in order: its texts joined, as
  the runtime joins them, and cut into pieces; every request but the last ends with a note that the message goes on
  and asks for the one word `OK`.
- A request that is not the last only carries the context: its answer reaches neither the reply nor the draft, its
  usage is not counted, and every tool call of it is rejected. Its failure fails the step as any prompt's does.
- The reply of the step is the answer of the last request, whose usage is the whole context: the runtime reads the
  earlier requests from its cache.
- Nothing changes for a prompt within the bound: one request of the same blocks as today.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-isolation`: the Antigravity engine gives the runtime no request the runtime would cut.

## Impact

Code: `internal/engine/antigravity` alone (`antigravity.go`: the bound, the note, the cut of a prompt into
requests, the loop of `Step`; `runtime.go`: a call that only carries the context).

Stored: nothing.

Dependencies: none added, none removed.

Deliberately absent:

- No limit in the agent and no change of `context-compaction`: the context is compacted at `DUQ_CONTEXT_LIMIT`
  tokens as before, and the size of a conversation in bytes compacts nothing.
- No change of `transcript.Prompt`, of `adapter.Adapter`, of the port `engine.Engine` or of `proto/`.
- No bound for the Claude Code CLI: whether it cuts a request, and where, is not measured. Its adapter is not
  touched, and a number is added only with its measurement.
- No cut of the context by Duq and no mark of a cut: every byte of the prompt is given.
- No variable of the configuration: the bound is a fact of a vendor's program, as its error codes are.
- No cut at the boundary of a message or of a line: one rule, the longest piece that fits, ending at a character's
  boundary. The pieces are one text to the model, which reads the second where the first stops.
- No count of the usage of the requests that only carry the context: `Reply.Usage` is the size of the context
  (`engine.Reply`), and the journal keeps one usage a step.
- No timer of its own: the requests of one step share the step's time limit.
- No embedded resource block for the history: the runtime puts its text into the same request, and the model then
  asks to read the file it names.

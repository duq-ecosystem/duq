## Context

Every fact about a CLI below was recorded on the production installation on 2026-12-23: the Claude Code CLI 2.1.357 with
`--replay-user-messages`, and the Antigravity CLI 1.5.32. The recordings are in the adapters' `testdata`.

**Claude.** A `user` line written while the CLI works is taken at the next model call and written back with
`"isReplay":true`, as the line that began the step is.

1. During a tool: the replay follows the tool's result, the next model call reads both, and there is one `result`.
2. While the model writes its last answer: `result`, the replay, another model call, a second `result`.
3. Two lines during a tool are replayed as two lines. Two lines during a text are replayed as **one** line with two blocks of
   text. So a count of lines would wait for a replay that never comes; the blocks are counted.

**Antigravity.** A second `session/prompt` in the running session is taken while the first is open.

1. The runtime answers the first at once with `end_turn`, the work goes on, and the answer of the last prompt ends it.
2. During a tool the answer of the replaced prompt **has** a usage, the counts up to then, and the counts **begin anew**.
   During a thought or a text it has none, and the counts go on.
3. While a permission request is open, a later prompt fails with -32603, and the first ends as if nothing had been sent.
4. A model call that follows an answer starts its text with two line breaks.
5. The release that brought it is 1.5.31, by the vendor's users; `agentInfo.version` of `initialize` names the version.

## Decisions

**D-1. The port.** `Request.Joining <-chan dialog.Message` gives an engine the messages; `Reply.Joined int` says how many of
them, from the first on, the model read. The count is the only receipt and comes with the reply, so there is no moment at which a
message belongs to nobody: until the reply is in the journal it is an open turn. An engine never waits for `Joining`.

**D-2. The text.** `step.Written.Answered()` ends an answer that a joined message continues: the answer is kept, also over a
later tool call, and the next text follows it after one empty line, whatever line breaks the runtime put between them. The draft
shows the same. The usage stays that of the last model call.

**D-3. native.** Before each completion after the first, and at `stop`, the step receives what is there without waiting. At
`stop` with a message: the assistant's message, `Answered()`, the messages, another completion.

**D-4. claude.** `--replay-user-messages` joins the arguments. The messages are taken from `Joining` once the CLI has
replayed the step's own line: a call in a session the CLI does not have ends before that, so the call that replaces it loses no
message. One goroutine writes the lines. The reader counts the replayed blocks; at a `result` with a line outstanding it calls
`Answered()` and reads on. "Nothing is outstanding, end" and "write one more line" are decided under one lock.

**D-5. antigravity.** One loop owns the prompts of a step and selects between the next message and the answers of the open
prompts, so the end and one more prompt are decided in one place without a lock. The first later prompt is sent once the model works on the step's
own, and another only when no later one waits. When the runtime has answered both, the earlier is replaced. A later prompt that fails while the earlier is open was not
read: it is not counted, and no more are sent in the step.

- An answer ends at the model call after a usage update that no permission request followed.
- The usage of the last model call is the last answer less the usage update before it, or less nothing when that update is the
  usage a replaced prompt was answered with. This holds in whatever order the updates and the answers are read.
- A CLI whose `agentInfo.version` is older than 1.5.31, or cannot be read, is sent no later prompt: such a message is the next turn.

**D-6. The service.** `RunRequest.event` gets `Message joining = 3`, `Reply` gets `int32 joined = 4`. The client sends tool
results and messages through one lock, and its forwarder has ended before the stream is closed. The server keeps what came, in order,
beside its reader, which also brings the tool results and is never blocked.

**D-7. The journal.** `turn.joined` with `{"into":<seq>}` is an event of the message's own turn, appended in the one append of
the outcome, before `model.replied`. Its fold closes the joined turn, with no answer owed, and puts its message into the context
as an entry of the turn that took it, so that a compaction never parts the two. It stands before the assistant's message, so the
next call in the session does not send it again.

**D-8. The feeder.** For the length of the call one goroutine offers messages to `Joining`, one at a time: first the inputs
open behind the running turn, then what the journal gets, read after the last seq it knows at each `ledger.wake`. It does not touch the
state of the ledger, which the runner folds after the step; the runner reads the journal after every step before it waits, also after a
step that was cut and appended nothing, so a wake-up the feeder took is not lost. It is stopped and waited for before anything is appended.

**D-9. What fits.** A message with which the context would not fit one request is a barrier: its own turn compacts.

## Risks

- A message that arrives after the model read its last chance is the next turn, as today.
- An answer the Antigravity runtime ended at its length limit while a later prompt was on its way is kept as an answer: the runtime
  does not tell it from a replaced one.

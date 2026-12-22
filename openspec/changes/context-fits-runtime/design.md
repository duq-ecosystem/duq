## Context

`engine.Request` carries the whole context of a call (`A-11`). The Antigravity adapter keeps a session of the
runtime as a cache of it: in a kept session it sends the messages after the last answer, in a fresh one
`transcript.Prompt(req, true)`, the summary's block, `<conversation_history>` and the messages after the last
answer, each one text block of a single `session/prompt` (`Step`, `blocks`).

On 22.12.2026 the runtime's own record of such a request on production showed the model given 191,985 bytes of it,
followed by `<truncated 12529 bytes>`. The model answered that the latest message had not reached it.

## How the measurement was taken

On the production installation, in the container of the service `engine`, Antigravity CLI 1.5.32 (`--version`), on
22.12.2026, model `gemini-4-neon-high`. Probe sessions of the CLI itself: a script on another machine spoke ACP to
`<runtime> acp` started in the container with the adapter's directory and environment (`initialize`, `session/new`
without an MCP server, `session/set_config_option` for the model, `session/prompt`). Probes A to E ran `acp` alone;
F1 and F2 ran it with the adapter's flags `--cli_dir_name=duq --agent duq --include-default-customizations=false`.
Nothing went through Duq and nothing was written to Duq's journal. Every probe session, with its conversation,
annotation and log files, was removed afterwards and the list of the engine's files compared with the list taken
before.

A request was built of an instruction, numbered lines of 100 bytes each (`A000001 xxx…`), and a last text naming a
marker word. The model was asked for the last numbered line it sees, any `<truncated … bytes>` it sees, and the
marker. What the model was given was also read in the runtime's own transcript of the session
(`brain/<session>/.system_generated/logs/chunks/transcript_full`).

| Probe | Requests of the session, bytes of their text blocks | The model's answer | Usage reported (input, cache read) |
|---|---|---|---|
| A | one: 447, 250,000, 26 (250,473) | `LAST=A001916; TRUNCATED=<truncated 58884 bytes>; MARKER=none` | 40,167, 0 |
| B | one: 447, 70,000, 70,000, 70,000, 26 (210,473) | `LAST=C000516; TRUNCATED=<truncated 18884 bytes>; MARKER=none` | 40,169, 0 |
| C | first: 187, 150,000, 31 (150,218), a marker `heron` last; second: 150,000, 408 (150,408), a marker `plover` and the question last | first `OK.`; second `FIRST=heron; SECOND=plover; LASTC=C001500; LASTD=D001500; TRUNCATED=none` | 33,558, 0; then 24,199, 33,559 |
| D0 | one: 148, an embedded resource block of 1,000, 26 | no text: the model called `read_file` of the resource's path, which the probe refused | 9,794, 0 |
| E1 | one: 191,985 in three blocks | `LAST=E001916; TRUNCATED=<truncated 396 bytes>; MARKER=plover` | 40,162, 0 |
| E2 | one: 191,986 | `LAST=E001916; TRUNCATED=<truncated 397 bytes>; MARKER=plover` | 40,165, 0 |
| E3 | one: 191,589 | `LAST=E001912; TRUNCATED=none; MARKER=plover` | 40,205, 0 |
| E4 | one: 191,590 | `LAST=E001912; TRUNCATED=<truncated 1 bytes>; MARKER=plover` | 40,214, 0 |
| F1 | one: 191,985, the adapter's flags | `LAST=E001916; TRUNCATED=<truncated 396 bytes>; MARKER=plover` | 32,932, 0 |
| F2 | one text of 300,632 bytes, `<conversation_history>`, 3,000 lines and a question, as two requests, the adapter's flags: 191,589 (a piece cut inside line `C001915`, then the note of D-2), then 109,043 | first `OK`; second `FIRSTC=C000001; LASTC=C003000; WHOLE=yes; MARKER=plover; TRUNCATED=none` | 32,949, 0; then 17,599, 32,950 |

A probe with a resource block of 250,000 bytes ended when a deployment replaced the container; it was not repeated.

From the runtime's transcript of A: the model's input is `<USER_REQUEST>`, a line break, the texts of the blocks
with nothing between them, and after the cut a line break, `<truncated 58884 bytes>` and a note of the runtime that
the output was truncated. The kept part of the probe's own text is 447 + 191,538 = 191,985 bytes. From the
transcript of C: an uncut request ends with a line break, `</USER_REQUEST>`, and a block `<ADDITIONAL_METADATA>` with
the time; the first request of a session ends with a longer trailer that also holds a block
`<USER_SETTINGS_CHANGE>`.

## What the measurement shows

- The bound is 192,000 bytes of one request as the runtime wraps it: 15 bytes of `<USER_REQUEST>` and a line break
  before the adapter's text, the runtime's trailer after it. The adapter's own text is cut from byte 191,986 on (A,
  E1, E2, and the case of production: 191,985).
- In the first request of a session, with the adapter's flags and with none, the trailer is 396 bytes (E1, F1), so
  a text of 191,589 bytes is the largest passed with nothing cut (E3, E4). Between 191,590 and 191,985 bytes the
  adapter's text is whole and the runtime's trailer is cut, with the runtime's note of a truncation.
- The bound is of the whole request, not of a block: blocks of 70,000 bytes are cut where their sum crosses it (B).
- The runtime joins the text blocks of a request with nothing between them (A, B, C).
- Each request of a session is bounded apart, and the model has the earlier request when it answers the later: two
  requests of 150,000 bytes reached it whole (C), and so did one text of 300,632 bytes cut in two at an arbitrary
  byte (F2). The later request's usage reports the earlier one as a cache read.
- A request cut by the runtime is answered without an error.
- An embedded resource block is put into the same request, and the model asks to read the path it names (D0).

Not measured: any other model; any other version of the CLI; a later request's trailer in bytes (in C it is shorter
than the first's); whether a resource's text counts toward the bound; a text cut inside a character of several
bytes; the Claude Code CLI.

## The origin

The model takes the whole context: a session holds 300,632 bytes given in two requests. What cannot carry it is one
request. So the defect is where the adapter turns a prompt into requests, `Step` giving `blocks(transcript.Prompt(…))`
to one `rt.prompt`, and not where the agent decides the size of the context. The earlier form of this change,
which had the agent compact the context when a fresh session's prompt crossed the bound, treated a bound of one
request as a bound of the context: it would have compacted every Antigravity conversation at a fraction of
`DUQ_CONTEXT_LIMIT`, and needed two more rules for a summarising call and for a turn that fits nowhere. It is
withdrawn.

## Structure

No package, port, table, variable of the configuration, message of `proto/` or library is added. Only
`internal/engine/antigravity` changes.

| Name | What changes | Decision |
|---|---|---|
| `antigravity.requestLimit` | New constant, 191,589: the most bytes of text of one request the runtime was measured to pass with nothing cut; its comment names this design | D-1 |
| `antigravity.goesOn` | New constant: the note a request that is not the last ends with | D-2 |
| `antigravity.requests` | New, in `antigravity.go`: the requests of a prompt, each its text blocks; `Step` calls it in place of `blocks`, which it uses for a prompt within the bound | D-2 |
| `Engine.Step` | Prompts the session with each request in order; the answer of the last is the step's | D-3 |
| `runtime.prompt` | Takes the call it runs, which `Step` builds | D-3 |
| `call.carries` | New field of `runtime.go`: the call of a request that only carries the context | D-3 |
| `runtime.SessionUpdate`, `runtime.RequestPermission` | Write nothing of a call that only carries the context, and reject its every permission request | D-3 |

`antigravity.go` imports `strings` and `unicode/utf8` of the standard library besides what it imports now.
`transcript`, `process`, `step`, `adapter`, the agent and `cmd/duq` are not touched.

## Decisions

- **D-1 One constant, the measured one.** `requestLimit` is 191,589 bytes, the largest text of E3. It is not
  192,000 less a guessed margin: it is the figure at which the runtime cut nothing of the first request of a
  session, the request with the longest trailer seen. Should the runtime's trailer grow, the first bytes cut are
  the runtime's own, and the adapter's text has 396 bytes before it is touched. The bound is a fact of a vendor's
  program, kept beside `sessionNotFound` and `authenticationRequired`, not a variable.

- **D-2 A prompt above the bound is its text in pieces.** `requests(texts)` returns one request of one block per
  text, as `blocks` did, when the bytes of the texts together are within `requestLimit`. Otherwise it joins the
  texts with nothing between them, which is how the runtime gives them to the model, and returns requests of one
  block each: every request but the last is the longest piece of the rest that ends at a character's boundary
  (`utf8.RuneStart`) and is, with `goesOn` after it, within `requestLimit`; the last is the rest, once the rest is
  within `requestLimit`. Nothing is left out, and the pieces without the notes, joined, are the texts joined.

  `goesOn` is two line breaks and
  `[This message is one part of a longer one and stops where the next part goes on. Do not act on it and call no
  tool. Reply with the single word OK.]`, the words of F2.

  *Rejected:* a cut at the end of a message of the history, with a second rule for a message larger than a
  request: two rules where the model needs none, since it read line `C001915` across the cut as one line.
  *Rejected:* the summary, the history and the messages as requests of their own: the history alone is what
  crosses the bound.

- **D-3 A request that is not the last only carries the context.** `Step` gives each request to `rt.prompt` in
  order, in the one session. The call of every request but the last is marked `carries`: `SessionUpdate` gives
  none of its chunks to the step's `Written`, so no draft shows `OK`; `RequestPermission` answers its every
  request `reject once`, logged as any rejection is, so the history cannot run a tool; its response goes through
  `call.answer`, so a refusal, a cut answer or an answer without usage fails the step with the error it has today,
  and its answer and usage are otherwise dropped. The step's reply is the answer of
  the last request, with its usage: the input the runtime reports there, cache reads included, is the whole
  context, which is what `engine.Reply.Usage` promises and what `context-compaction` reads.

  The usage of the carrying requests is not counted, though each is a model call the account pays for:
  `runtime-contract` states that `Reply.Usage` is the counts of the step's last model call and that a step with
  several model calls does not add them, because the agent reads the size of the context off that usage. Their sum
  would make a conversation look larger than it is and compact it early. Counting what a step costs apart from the
  size of its context needs a field the port does not have, and is not part of this change.

  A step that fails between requests returns no session; the agent names none in the next call, and the adapter
  builds a new one from the context.

- **D-4 The measure is the adapter's own.** `requests` is applied to every prompt of the adapter, of a fresh
  session and of a kept one: a kept session's new messages above the bound would be cut the same way.

## Risks

- **A fresh session of a long conversation costs one model call more for each 191 kilobytes**, each answered with
  one word; how long such a call takes was not timed. All of them run within the step's one
  time limit, `DUQ_ENGINE_TIMEOUT`. Their usage is not in the journal.
- **The model may answer a carrying request with more than `OK`, or try a tool.** The answer is dropped and the
  tool is rejected; the context is still given. With Duq's agent file and no tools offered the model answered `OK`
  (F2); with tools offered it is not measured.
- **The bound is one version's fact.** A later CLI may carry less; nothing tells Duq, as nothing told it now. The
  version measured is written above.
- **A cut inside the history's markup.** A piece may end inside an element or an escape such as `&amp;`; the next
  begins with its remainder. The model reads the two as one text (F2 cut a line); a cut inside an escape is not
  measured.

## Libraries

None. `unicode/utf8` of the standard library finds a character's boundary.

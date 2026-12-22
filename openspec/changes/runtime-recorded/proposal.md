## Why

The tests of the Antigravity adapter answer the adapter with streams written by hand: what the code expects of the
runtime, not what the runtime writes. A fact about the runtime that was only supposed therefore passes every test
and lives until production. One did: the adapter took the last message chunk of a prompt that ends without usage
for the runtime's words about a failure, and the owner was told a piece of the model's own answer.

- On 22.12.2026 the Antigravity CLI 1.5.32 of the production installation was ended by `SIGTERM` while it wrote an
  essay. The owner received `Turn failed: the engine reported no usage. The Antigravity CLI said: tea into a truly
  global obsession. Portuguese and Dutch merchants first introduced Chinese tea to Europe around 1610, initially`.
  The runtime said nothing about a failure: it answered the prompt `{"stopReason":"end_turn"}` without usage, and
  the chunk before it was the model's text.
- The same day its network was cut during a prompt. After more than two minutes of its own retries the runtime
  wrote one message chunk, `\n⚠ There was a network issue connecting to the server, please try again.\n`, and
  answered the prompt without usage. That chunk is the runtime's report; it begins with `⚠`.

## What Changes

- The exchange between the adapter and the Antigravity CLI 1.5.32 on production is recorded for eight cases and kept
  under `internal/engine/antigravity/testdata/`, one file a case, the first line naming the runtime's version.
- The tests of the adapter whose stream a recording holds replay the recording through `processtest` in place of a
  stream written by hand.
- A prompt that ends without usage fails with `the engine reported no usage.`; the words ` The Antigravity CLI
  said: …` follow only when the prompt's last message chunk begins with `⚠`, the mark of the runtime's own report.
  The model's text is never told as the runtime's words.
- The adapter no longer adds `cachedWriteTokens` to the input tokens: every recorded answer reports it as zero, the
  first call of a new session included, so that the runtime's input leaves its cache writes out is not measured.
- The scenarios that stated a text or a number of the runtime no recording holds (`quota exceeded`, `Bad Gateway`,
  `Plan`, `Hel`, `lo`, the usage with a cache write) are replaced by scenarios of the recordings.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-isolation`: what a prompt without usage is told as; the recordings and their replay.
- `architecture`: the form of the Antigravity runtime's report of a failed model request.
- `prompt-cache`: the input tokens of the Antigravity adapter hold no cache writes.
- `live-answer`: the scenario of the Antigravity runtime's chunks is the recorded one.

## Requirements of open changes this change builds on

`runtime-contract`, unarchived on `master`, modifies three of the requirements this change modifies (`The Antigravity
engine names the failures of the runtime`, `A failure the runtime reports fails the call with its text`, `The Claude
and Antigravity engines report the runtime's cache reads`); the code on `master` implements its delta. Their text
here is taken from that delta and corrected, and the same correction is made in that delta, so that the two changes
state one text whichever is archived first. Its added requirement `The Antigravity engine reports the usage of the
prompt's last model call` is not in `openspec/specs` yet; its scenario is given the recorded numbers in that delta
alone.

## Impact

Code: `internal/engine/antigravity/runtime.go` (the mark of the runtime's report; `usage` without the cache writes),
`internal/engine/antigravity/replay_test.go` (the replay), `internal/engine/antigravity/antigravity_test.go` (the
tests a replay replaces go), `internal/engine/antigravity/testdata/*.jsonl` (the recordings).

Stored: nothing. The recordings are files of the repository, read by tests only.

Dependencies: none added, none removed.

Deliberately absent:

- No mechanism of recording in the working code, and no program that drives the runtime: the recordings were taken
  on the server by `strace` on the standard input and output of the running runtime, while the owner's chat was
  used as a user uses it.
- No recording of the Claude CLI: this change is the Antigravity adapter's.
- No replay for a stream no recording holds: a refused or cut-off answer, a signed-out runtime, a permission
  request for a built-in tool, a model call that writes text and then calls a tool. Their tests stay as they are,
  and `design.md` names each as not measured.
- No wait for the runtime's exit after an answer without usage, and no other way to tell a runtime that was ended
  from one that answered so and stayed: the recording shows no difference in the answer.

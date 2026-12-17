# Tasks

## 1. The engine port

- [x] 1.1 Add `Watch func(dialog.Message)` to `engine.Request` with the comment of design D-1; verify `go build ./...`.

## 2. Engine adapters report the message as it is written

- [x] 2.1 `claude`: write the failing unit tests "Pipeline: The Claude stream lines become reports", "Pipeline: A new
  thought after text shows the thinking again" and "Pipeline: The Claude CLI is asked for its thinking" (literal JSON
  lines; the arguments of `start`); see them fail; then add the two flags and the reading of `stream_event` and
  `thinking_tokens` lines (D-1); verify they pass and the reply is still built from the `result` line.
- [x] 2.2 `native`: write the failing unit tests "Pipeline: The provider's chunks become reports" and "Pipeline: A
  provider's stream that ends early fails the call" (literal event-stream text); see them fail; then send `stream: true`
  with `stream_options.include_usage` and read the stream (D-1); verify they and the existing tests pass.
- [x] 2.3 `antigravity`: write the failing unit test "Pipeline: The runtime's chunks become reports" (`SessionUpdate`
  on a runtime with a running call); see it fail; then report the call's snapshot (D-1); verify it passes and `go vet`
  reports no lock copied.

## 3. The channel port and the agent's drafter

- [x] 3.1 Add `channel.Draft`, `channel.Drafts` and `channel.ErrDraftLater` (D-2); verify `go build ./...`.
- [x] 3.2 Write the failing tests of `held` and of `draftOf` ("Pipeline: The beginning of the marker is held back");
  see them fail; then write them (D-3, D-6).
- [x] 3.3 Write the failing tests of the drafter in `internal/agent/live_test.go`, in `testing/synctest` bubbles, with a
  plain function as `Draft`: "Pipeline: The first draft is the thinking", "Pipeline: Only the latest state follows a
  slow draft", "Pipeline: No draft after the outcome", that `ErrDraftLater` ends nothing, and that an error E cancels
  the call with `errDraft{E}`; and of `failure` ("Pipeline: A refused draft fails the turn"); see them fail; then write
  `live.go` and wire it into `step` (D-3); verify they pass under `go test -race`.
- [x] 3.4 Verify the existing tests of `internal/agent` pass unchanged.

## 4. The Telegram channel draws drafts

- [x] 4.1 Add the five variables of D-9 to the adapter's variables, `deploy/.env.example`, `deploy/compose.yaml` and the
  environment of `test/e2e`; extend the tests of the adapter's variables; see them fail, then pass.
- [x] 4.2 Write the failing unit tests "Pipeline: The thinking text is the latest paragraph, cut", "Pipeline: An unclosed
  mark is drawn as text" and "Pipeline: The draft of a long answer is its first message" against the adapter's
  functions that make a draft's parameters; see them fail; then write them on `format` and `split` (D-4).
- [x] 4.3 Write the failing unit tests "Pipeline: The short limit skips a draft", "Pipeline: The long limit skips a
  draft" and "Pipeline: A 429 holds the drafts of the chat" (the limit with given times, and a `ta.Error` 429 with
  `retry_after` 3 to a hold); see them fail; then implement the limit and `Draft` (D-4, D-5); verify
  `go test ./internal/channel/telegram/` passes.

## 5. Checks

- [x] 5.1 Run every command of `AGENTS.md` "Commands" up to `openspec validate --all --strict`, one `go test` process
  at a time; verify all pass.

## 6a. The owner's revision of 17.12.2026: the thinking stays above the answer

- [x] 6a.1 `draftOf` keeps the thinking beside the text: change the cases of `TestTheDraftOfAMessage`; see them fail;
  then change `draftOf` and the comment of `channel.Draft` (D-2, D-3).
- [x] 6a.2 Write the failing unit tests "Pipeline: The thinking text is the latest paragraph in full" and "Pipeline: The
  thinking is cut only at Telegram's limit"; see them fail; then make the line the latest paragraph in full, cut at
  `richLimit` (D-4).
- [x] 6a.3 Write the failing unit tests "Pipeline: Every mark of the final message has its rich form" (each mark's rich
  form next to the final message's text and entities), "Pipeline: An unclosed mark is drawn as text", "Pipeline: The
  draft of a long answer is its first message" and "Pipeline: The thinking block comes first, then the answer"; see them
  fail; then write `rich` and the rich draft (D-4).
- [x] 6a.4 Remove `DUQ_TELEGRAM_THINKING_LENGTH` from the adapter's variables and their tests, `deploy/.env.example`,
  `deploy/compose.yaml` and the environment of `test/e2e` (D-9).
- [x] 6a.5 Run every command of `AGENTS.md` "Commands" up to `openspec validate --all --strict`, one `go test` process
  at a time; verify all pass.

## 6b. Found on production: the Antigravity runtime's failed request

- [x] 6b.1 Write the failing unit test "Pipeline: The Antigravity runtime's failed request fails the call with its
  text" (the runtime's frames of D-11 as literal JSON, through `SessionUpdate` and the call's `reply`); see it fail
  with `the engine reported no usage.`; then keep the latest message chunk and fail a prompt without usage with it
  (D-11); verify it passes.
- [x] 6b.2 Run every command of `AGENTS.md` "Commands" up to `openspec validate --all --strict`, one `go test` process
  at a time; verify all pass.

## 6c. Found on production: the answer twice after a rich draft

- [x] 6c.1 Write the failing unit tests "Pipeline: The final message is the rich message of the draft's answer" and
  "Pipeline: The thinking is left out when the answer fills the draft", and change "Pipeline: The draft of a long answer
  is its first message" and the split tests to the limit of a rich message; see them fail; then send every part with
  `sendRichMessage`, split at `richLimit` (D-12).
- [x] 6c.2 Run every command of `AGENTS.md` "Commands" up to `openspec validate --all --strict`, one `go test` process
  at a time; verify all pass.

## 6. Production (by a person, in the real Telegram)

- [ ] 6.1 Deploy, then verify every scenario of the spec delta without `Pipeline:` in its title, on Telegram Web and the
  mobile app: "Owner sees the answer grow", "Every engine streams", "The greeting of a version streams", "Thinking block
  before the answer", "Thinking words on every engine", "Thinking stays above the growing answer", "Thinking is gone from the
  answer", "Formatting is shown while
  it is written", "A long answer streams and arrives whole", "Restart in the middle of an answer", "A silent answer
  shows no text", "A streamed turn leaves the usual events" (a query of the table `events`) and "Engine reports the
  text before the reply" on each engine; record what was seen per scenario here; fix any defect found first.
- [ ] 6.2 Verify "Thinking stays above the growing answer" and "Formatting is shown while it is written" in each
  client: the thinking block above the answer, line breaks inside a paragraph shown, and the formatting of the draft the
  same as the final message's; record the look of a pre-formatted block and a quotation in the draft.
- [ ] 6.3 Count the `429` answers to drafts in the core's log of 6.1 and record them.
- [ ] 6.4 Verify "After the turn the chat holds the answer once" on Telegram Web A, Telegram Desktop and the mobile app,
  with a `Turn failed: ` message too; record how the rich final message looks against the draft, whether its text can
  be selected and copied, and the scenarios of the `telegram-text-turn` and `formatted-answers` deltas of this change.

## Workflow follow-up

- Set `live-answer` to `done` in `docs/capabilities.md` and archive the change after the owner accepts it on
  production.

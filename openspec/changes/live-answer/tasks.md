# Tasks

Start only after the owner has answered the open questions of `proposal.md` and the change has been revised to the
answers. Group 4 starts after the parallel change of the formatting of answers has reached `master`: it edits the same
package and reuses its function that makes the final message.

## 1. The engine port

- [ ] 1.1 Add `Watch func(dialog.Message)` to `engine.Request` with the comment of design D-3; verify `go build ./...`
  and `golangci-lint run` pass with no adapter changed yet (a nil `Watch` is never called).

## 2. Engine adapters report the message as it is written

- [ ] 2.1 `claude`: write the failing unit test "Pipeline: The Claude stream lines become reports" in `process_test.go`
  (literal `stream_event` JSON lines: a thinking block start, an empty `thinking_delta`, a text block start, the
  `text_delta`s `Hel` and `lo`; and a second thinking block after text that empties the text); see it fail; then add
  `--include-partial-messages` to `start` and the handling of `stream_event` in `call` (D-3); verify the test passes and
  that the reply is still built from the `result` line.
- [ ] 2.2 `native`: write the failing unit tests "Pipeline: The provider's chunks become reports" (literal event-stream
  text with a `:` comment line, reasoning and content chunks, a final chunk with `finish_reason` `stop` and usage, and
  `data: [DONE]`), a stream without `[DONE]` that fails with `the model provider's stream ended early.`, and a stream
  whose last chunk has no usage that fails with `engine.ErrNoUsage`; see them fail; then send `stream: true` with
  `stream_options.include_usage` and read the body as in D-3; verify the tests and the existing `native_test.go` pass.
- [ ] 2.3 `antigravity`: report the call's snapshot from `SessionUpdate` after each thought or message chunk (D-3);
  verify `go test ./internal/engine/antigravity/` passes and `go vet` reports no lock copied.

## 3. The channel port and the agent's drafter

- [ ] 3.1 Add `channel.Drafts` and `channel.Slow` (D-4); verify `go build ./...`.
- [ ] 3.2 Write the failing tests of the drafter in `internal/agent/live_test.go`, in `testing/synctest` bubbles, with a
  plain function as `Draft`: "Pipeline: Only the latest state follows a slow draft", "Pipeline: A draft answered with
  429 waits the time Telegram names" (the function returns `channel.Slow{After: 3s}`), "Pipeline: The draft is sent
  again after the pause and stops with the outcome", "Pipeline: A new thought after text shows the thinking again",
  and that the first draft is the empty message; see them fail; then write `internal/agent/live.go` (D-5); verify they
  pass under `go test -race`.
- [ ] 3.3 Write the failing tests of "Pipeline: A refused draft fails the turn": in `live_test.go`, that a `Draft` error E
  ends the drafter and cancels the call's context with the cause `errDraft{E}`; in `agent_test.go` (journal as the
  existing tests build it, Postgres of the test), that the step's outcome for a call context cancelled with that cause
  appends a `turn.finished` with the error `the live answer could not be shown: E` and no `model.replied`, and for a
  core whose own context ended appends nothing; see them fail; then wire the drafter into `step` with
  `context.WithCancelCause`, the draft id the turn's `seq`, compaction and model call under the call's context, and
  the outcome as one function of `step` (D-5); verify they pass under `go test -race`.
- [ ] 3.4 Verify the existing tests of `internal/agent` pass unchanged, which shows a channel without drafts answers as
  before and a streamed turn leaves the usual events.

## 4. The Telegram channel draws drafts

- [ ] 4.1 Add `DUQ_TELEGRAM_THINKING_LENGTH` and `DUQ_TELEGRAM_DRAFT_REFRESH` to the adapter's variables, to
  `deploy/.env.example` (120 and 20, with their rules) and to `deploy/compose.yaml` (D-8); extend the tests of the
  adapter's variables with an empty value and a malformed value of each and `DUQ_TELEGRAM_DRAFT_REFRESH` of 30; see them
  fail, then pass; verify `test/e2e/core_env_test.go` and `test/compose` pass with the new variables.
- [ ] 4.2 Write the failing unit tests "Pipeline: A thinking line is the last line, cut" (and `&`, `<`, `>` escaped, an
  empty reasoning giving an empty `<tg-thinking>`), "Pipeline: The draft of a long answer is its last message" and
  "Pipeline: An unclosed mark is drawn" against the adapter's function that turns a message into the draft's
  `InputRichMessage`; see them fail; then write it on top of the formatting change's function and `Split` (D-6); verify
  they pass.
- [ ] 4.3 Implement `Draft` with `SendRichMessageDraft` (chat, draft id, no stop button) and `Refresh`; map a `429` to
  `channel.Slow` with a unit test on a `ta.Error` value with `RetryAfter` 3 (seen failing first); verify
  `go test ./internal/channel/telegram/` passes and that the error of a failed draft holds no token (the existing
  `TestErrorOfACallDoesNotHoldTheToken` pattern).

## 5. Checks and production

- [ ] 5.1 Run every command of `AGENTS.md` "Commands" up to `openspec validate --all --strict`; verify all pass.
- [ ] 5.2 Deploy through the pipeline and verify on production, in the owner's chat in Telegram Web, every scenario of
  the spec delta without `Pipeline:` in its title: "Owner sees the answer grow", "Every engine streams" (switching the
  engine by the install command), "The greeting of a version streams", "Thinking block before the answer", "Thinking
  line follows the reasoning", "Thinking is gone from the answer", "Formatting is shown while it is written", "Long
  thinking keeps its draft", "Restart in the middle of an answer", "A streamed turn leaves the usual events" (a query of
  the table `events`) and "Engine reports the text before the reply" for each adapter; record what was seen per
  scenario in this file; fix any defect found before the next step.
- [ ] 5.3 Check the core's log of the production run for `429` answers to drafts; record their count beside 5.2.

## Workflow follow-up

- Set `live-answer` to `done` in `docs/capabilities.md` and archive the change after the owner accepts it on
  production.

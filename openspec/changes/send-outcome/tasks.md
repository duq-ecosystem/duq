Each task of sections 1 to 3 is one turn of the cycle: the scenario named becomes one test, the test is seen to fail
for the reason expected, then only the code that passes it and every earlier test is written.

## 1. The stop of the core

- [x] 1.1 `Pipeline: An append in an ended context appends nothing and returns the context's error`: the contract of
  the journal fails for the journal in memory (it appends); D-5: the journal in memory refuses an ended context; the
  journal of Postgres passes it as it is
- [x] 1.2 `Pipeline: An error that is not the stop is the error of Run after the stop too`: the test fails (`Run`
  returns nil); D-5: `Run` returns nil for an error that is `context.Canceled` and for no other; `ledger.fail` and
  `approvals.prepare` ask nothing of their context
- [x] 1.3 `Pipeline: A stop during a model call leaves the turn open`, `Pipeline: A send cut short by the stop leaves
  the turn to the next start` and the approved call cut short by the stop stay green (regression tests)
- [x] 1.4 D-5: `Channel.Receive` returns the error of its context; the Telegram adapter's loop and the channel in
  memory; the tests of `Receive` expect that error

## 2. The outcome of a send

- [x] 2.1 `Pipeline: A send Telegram will never take is refused for good, and any other failed send did not arrive`:
  the test fails (no `channel.ErrRefused`); D-3: `ErrRefused`, `telegram.forGood`, the statuses of `Send`
- [x] 2.2 `Pipeline: A part outside the text is an error`: the error is `channel.ErrRefused`
- [x] 2.3 `Pipeline: An answer that did not arrive is sent again before the next turn`: the test fails (the turn is
  closed with `answer.undelivered`); D-4: `deliverAnswer` reads the outcome, `advance` stops at an answer that did
  not arrive
- [x] 2.4 `Pipeline: A message of a long answer that did not arrive is the one sent again`
- [x] 2.5 `Pipeline: An answer that cannot be sent closes its turn and the next turn runs` and `Pipeline: A failed
  message of a long answer tells the model how many arrived`, with a refusal for good

## 3. The draft

- [x] 3.1 `Pipeline: A draft the platform does not show leaves the turn its answer`: the test fails (the turn fails
  with `the live answer could not be shown`); D-2: `Drafts.Draft` returns nothing, `draftError`, `failure` and
  `channel.ErrDraftLater` go, the drafter has a context of its own
- [x] 3.2 `Pipeline: A draft on its way ends when the model call returns`
- [x] 3.3 `Pipeline: A draft Telegram refuses is logged, and the answer is sent`, `Pipeline: A draft cut short by the
  end of its call is not logged`, `Pipeline: A 429 holds the drafts of the chat` with its line of the log: D-2 in
  `telegram.Channel.Draft`
- [x] 3.4 `Pipeline: The block being written is shown as its characters`: the test fails (the mark is closed); D-1:
  `asWritten` and `marks`; `closeMarks`, `blockOpeners`, `withoutOpeners`, `openMarks`, `lineMarks`, `opens`,
  `nextMark` and `markAt` go
- [x] 3.5 `Pipeline: A finished block is shown as its Markdown`, `Pipeline: A draft that names a price shows the
  price`, `Pipeline: A draft with a block being written fits in one message`, `Pipeline: No prefix of an answer
  drafts an unfinished construct`
- [x] 3.6 Refactoring, the tests green: `fences` in `cut.go`, asked by `hardBreaks`, `openBlock` and `asWritten`
  (D-1); the tests of the cut and of the line breaks stay green
- [x] 3.7 `Pipeline: The final message is the rich message of the draft's answer` and `Pipeline: A line break inside
  a paragraph is sent as a hard line break`, as the delta words them

## 4. Checks

- [x] 4.1 `go build ./...`, `go vet ./...`, the linter, `go test -short -race -count=1 ./...`, `govulncheck`,
  `openspec validate --all --strict`; the contract of the journal against Postgres in `test/integration`

## 5. Production and the archive

- [x] 5.1 Deploy, and verify on the production installation: `Formatting appears when its block is finished`,
  `A core stopped during a turn answers after its start`, and, unchanged by this change, `Owner sees the answer grow`,
  `After the turn the chat holds the answer once`, `A long answer streams and arrives whole`, `Lines of plain text keep
  their line breaks`, `An escaped mark is shown as its character`, `A long answer leaves one answer.part before its
  answer.delivered`
- [x] 5.1.1 Of `A list and a code block are written without a failed turn`: the two messages, three times each on
  `native`: no turn failed, and each of the six final messages is the list with its names bold or the code block
- [x] 5.1.2 Of 5.1: the same scenario: seen on production on 23.12 on `native`, the six messages again: the drafts of
  the three lists grew (22, 18 and 14 states); a code block of 19 tokens was written within a second, before a second
  draft, so the growth of one was seen on a longer block (15 states); the core's log held no `telegram draft not
  shown`
- [ ] 5.2 Archive the change: `openspec-archive-change`

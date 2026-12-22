Each task of sections 1 to 6 is one turn of the cycle: the scenario named becomes one test, the test is seen to
fail for the reason expected, then only the code that passes it and every earlier test is written. A scenario that
is carried over unchanged already has its test.

## 1. The journal

- [x] 1.1 `Pipeline: An event that holds the escape of the zero character is appended and read back`: the case in the contract suite of `internal/journal/journaltest`, run against Postgres by `test/integration`; then `internal/migrations/0003_events_json.sql`
- [x] 1.2 `Pipeline: The migrations create the table events`: the test of the migrations expects `json`
- [x] 1.3 Remove `journal.Event.Time`, its scan in `internal/journal/postgres` and the clock of the double

## 2. The channel port and the Telegram adapter

- [x] 2.1 `Pipeline: A text of two messages is sent one message a call`: `Channel.Send` by message in `internal/channel`, `internal/channel/telegram/send.go` and `internal/channel/channeltest`; the one loop of `internal/agent` over it, used by the replies, `Tell` and the delivery (D-2); remove `markdownParts`
- [x] 2.2 `Pipeline: A send that Telegram does not answer ends at the time bound`: `DUQ_TELEGRAM_CALL_TIMEOUT` in `adapter.go`, the bound in `caller.Call` (D-8), the two lines of `deploy/.env.example`
- [x] 2.3 `Pipeline: A long poll is not cut at the bound of a call`
- [x] 2.4 `Pipeline: A number of the Telegram adapter that is not above zero is refused by its name`: the seventh integer
- [x] 2.5 `Pipeline: Two messages that arrive under one update identifier are two inputs` and `Pipeline: A press is handed over under the identifier of its callback query` (D-10)
- [x] 2.6 `Pipeline: A press whose acknowledgement fails is confirmed and the failure logged` (D-11); remove the branch of `query is too old` and the test of the unconfirmed update
- [x] 2.7 `Pipeline: A thought of characters written as entities stays inside the limit` and `Pipeline: The thinking is cut only at Telegram's limit` with the whole draft counted (D-12)
- [x] 2.8 `Pipeline: A draft that names a price gains no dollar sign`
- [x] 2.9 Remove the cut of a card's description; make `cutText` and `cutMarkdown` one loop; state the contracts of `Inbound.ID` and `ApprovalCard.ID` in the port's comments; `channeltest.Choices` stays, as a test calls it

## 3. The core's own replies

- [x] 3.1 `Pipeline: A stranger's reply that cannot be sent is logged and the message is handled` (D-1); remove the test of the stranger's message that fails the handover
- [x] 3.2 `Pipeline: A fixed reply that cannot be sent is logged and the message is handled`
- [x] 3.3 `Pipeline: A command's reply that cannot be sent is logged and the message is handled`
- [x] 3.4 `Pipeline: Message of a stranger gets the stranger's reply`, by the test `TestPipelineMessageOfAStrangerGetsTheStrangersReply` of `internal/agent`, and `Pipeline: A stranger's start gets the stranger's reply` of `start-signal`, by the case `Pipeline_A_strangers_start_gets_the_strangers_reply` of `TestAMessageThatIsNotKeptGetsItsFixedReply`; neither is run on the production installation

## 4. The delivery of an answer

- [x] 4.1 `Pipeline: A reply of tool calls without text sends only the card` (D-7)
- [x] 4.2 `Pipeline: An answer of three messages is recorded message by message`: `answer.part`
- [x] 4.3 `Pipeline: A start continues an answer from the message after the last recorded one`
- [x] 4.4 `Pipeline: An answer that cannot be sent closes its turn and the next turn runs`: `answer.undelivered` (D-3); remove the test of the answer that stops the core
- [x] 4.5 `Pipeline: The model is told of the answer that was not delivered` (D-5)
- [x] 4.6 `Pipeline: A failed message of a long answer tells the model how many arrived`
- [x] 4.7 `Pipeline: A send cut short by the stop leaves the turn to the next start`
- [x] 4.8 `Pipeline: An answer the journal holds unsent is sent at the start`
- [x] 4.9 Keep the error of a channel the core does not run, which names the turn and the channel, with its test

## 5. Approvals

- [x] 5.1 `Pipeline: The start of an approved call is recorded before the provider is called`: `tool.started` (D-4); `Pipeline: Pressing Approve executes the frozen arguments and answers` and `Pipeline: A restart after tool execution does not run the tool twice` with the event
- [x] 5.2 `Pipeline: A call started before a stop is told to the model as interrupted`
- [x] 5.3 `Pipeline: A later call still sees the interrupted call`
- [x] 5.4 `Pipeline: A journal written before tool.started is read as it is`
- [x] 5.5 `Pipeline: An approved call whose provider fails is told to the model as an error`; remove the test of the approved call told as a failed turn
- [x] 5.6 `Pipeline: A card that cannot be edited is closed by the owner's next message` (D-6); the approvals hold the default channel's `channel.Approvals`: remove `approvals.cards`, `Agent.cards` and their errors
- [x] 5.7 `Pipeline: A card that cannot be sent is closed as unshown and told to the model`; the fold shortens the cards a turn owes: remove `unshown`'s copy and `decidedApproval`

## 6. The compaction

- [x] 6.1 `Pipeline: A journal that refuses the summary stops the core` (D-9)

## 7. Removals with the tests green

- [x] 7.1 Replace `inputKinds`, `inputKind` and the functions it names by a `switch` on the kind; remove the test of `Pipeline: An entry of a kind that leaves out a part does not build`
- [x] 7.2 The drafter stops by the cancelling of its model call's context: remove `stop` and the second `select`
- [x] 7.3 `identity/postgres.Owner` in one query, the contract suite of the identity green
- [x] 7.4 Tests: remove the tests of `internal/dialog/dialog_test.go` that compare a value with its copy; write the fixture of `events_test.go` with `content`; one builder of a pending approval in the tests of `internal/agent`
- [x] 7.5 `AGENTS.md`: the rows of `internal/channel`, `internal/agent` and `deploy/.env.example` as the code now is

## 8. Checks

- [x] 8.1 `go build ./...`, the linter, `go test -short -race -count=1 ./...`, `govulncheck`, the image, `go test -race -count=1 -v ./...`, `openspec validate --all --strict`
- [x] 8.2 The pull request states the working lines and the linter's findings before and after, measured 2441 → 2495, and per package the requirement each remaining added block serves

## 9. Production

- [ ] 9.1 Deploy; `The deployed installation holds the time bound of a call`; `The journal of an existing installation keeps its rows as json`; `Core creates the table of the journal`; `The owner is answered on the runtime's service`
- [ ] 9.2 `A message is stored under its chat and its number`; `Second message waits for the first`; `Redelivered update is answered once`; `Update received before a stop is answered after the start`; `A normal message gets a normal answer`
- [ ] 9.3 `Owner message in a group is ignored`; `Owner photo gets the fixed reply`
- [ ] 9.4 `An approved call leaves its start before its outcome`; `An approved call is stored as these events`; `A card the owner deleted is closed by the next message`; `A turn the model ends with a tool call and no words shows only the card`
- [ ] 9.5 `A long answer leaves one answer.part before its answer.delivered`; `Formatting is shown while it is written`; `A draft with an open mark is shown`
- [ ] 9.6 `An empty answer still fails the turn`; `Failed compaction fails the turn`; `Empty summary fails the turn`
- [ ] 9.7 Archive after `structure-agent`, `structure-channel` and `structure-core`

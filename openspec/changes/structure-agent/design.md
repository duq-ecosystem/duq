## Structure

The group `agent` is four packages and one package of a test double. The shape is the target: what the changes in
flight (`agent-runner`, `event-records`, `textless-intake`, `port-purity`, `edge-faults`, `dead-weight`,
`reading-rest`, `small-wheels`, `go-rules`, `linter-cover`, `test-style`) leave, and, where none of them covers a defect, what
this change states.

| Package | Its one duty | May import | Imported only by |
|---|---|---|---|
| `internal/agent` | The application: moves an input into the journal, runs the turns one at a time, assembles the context, delivers the answers | the standard library, `golang.org/x/sync/errgroup`, `internal/dialog`, `internal/approval`, the ports `internal/engine`, `internal/channel`, `internal/command`, `internal/identity`, `internal/journal`, `internal/tools` | `cmd/duq` |
| `internal/approval` | The gate every tool call passes: a tool with consequences is recorded as a pending call and runs only as an approved one | the standard library, `internal/tools` | `cmd/duq` (builds it), `internal/agent` (`Pending`, `Recorder`) |
| `internal/command` | The port of the core's own commands: `Command`, `Call`, `Reply`, `Choice` | the standard library | `internal/agent`, `internal/command/enginecommand`, `internal/connectors/manager`, `cmd/duq` |
| `internal/command/enginecommand` | The command `/engine` | the standard library, `internal/command` | `cmd/duq` |
| `internal/command/commandtest` | A recording command for tests | the standard library, `internal/command` | test files |

Inside `internal/agent`, one file per part: `agent.go` (builds, starts, runs), `ledger.go` (the one appender and
the fold), `intake.go`, `command.go`, `tell.go`, `events.go` (every event's stored form and fold), `context.go`
(what the model is given: the message of a turn as the model sees it, the notices, the summary's block, the choice
of the turns to summarise, the system text), `turns.go`, `approval.go`, `greet.go`, `live.go`, `silence.go`, and
the texts `system.md`, `compaction.md`, `version.md`.

Ports of the group: `command.Command` (`start-signal`), `agent.Gate` and `approval.Recorder` (`owner-approval`).
The application's own surface is `agent.New`, `Start`, `Run`, `Tell` (`telegram-text-turn`), `agent.Limits`
(`context-compaction`) and `agent.Version` (`version-greeting`). The ports the application is given (`channel`,
`engine`, `identity`, `journal`, `tools`) are stated by the capabilities of their own groups.

Stored: the table `events`, whose DDL `telegram-text-turn` gives once; every other capability of the group names
its rows of that table and has no table. No secret is kept by these packages.

Configuration: `DUQ_DEFAULT_CHANNEL` (`telegram-text-turn`), `DUQ_CONTEXT_LIMIT` and `DUQ_CONTEXT_KEEP_TURNS`
(`context-compaction`), all read by `cmd/duq`; the four `DUQ_TELEGRAM_DRAFTS_*` of the Telegram adapter
(`live-answer`). The packages of the group read no variable.

Libraries: the standard library, and `golang.org/x/sync/errgroup` for the start of the parts in `Run` and their
first error. Written by hand and why: the fold of the journal (it is the application);
the rule of the silence marker (twenty lines, OpenClaw's rule, no library holds it); the drafter (no library shows
the latest value one call at a time by events alone).

### Budget

Working code is counted without blank lines and comments; "now" is `master` at `d236d75`.

| Package | Working code now | Target | Real after G-13, G-14 | Tests now | Target | Real after G-13, G-14 |
|---|---|---|---|---|---|---|
| `internal/agent` | 1 271 | 1 000 | 1 125 | 2 543 | 930 | 1 469 |
| `internal/approval` | 91 | 80 | 74 | 236 | 80 | 98 |
| `internal/command` | 20 | 20 | 20 | 0 | 0 | 0 |
| `internal/command/enginecommand` | 53 | 53 | 55 | 151 | 53 | 77 |
| `internal/command/commandtest` | — | — | 36 | — | 15 | 0 |
| The group | 1 435 | 1 153 | 1 310 | 2 930 | 1 078 | 1 644 |

The real numbers are those left by the work of G-13 and G-14 (before it, at `363c4da`: `internal/agent` 1 229 and
1 629, `internal/approval` 87 and 200, `enginecommand` 55 and 130), counted the same way; the table below gives
them per file. `internal/approval` is under its target. `internal/agent` is not, and these are the reasons, found
by doing the removals: the fold keeps ten event types, each with its stored form and its handler (322 lines, about
50 of them the structs of the stored forms that `telegram-text-turn` states); the approvals keep a card's
showing, its decision, its unanswered closing and the approved call, each a scenario of `owner-approval`; every
further cut found would merge two duties of the design into one function or drop a scenario's branch. The tests
are above theirs because the deltas hold about eighty scenarios, half of them `Pipeline:` scenarios that run the
agent through `Run` with the doubles of its ports; each keeps a test that tells it apart, rows of one table where
they share a setup, and a scenario run through `Run` takes ten to twenty lines: 930 would leave about eleven lines
a scenario. `commandtest` is a test double, counted as working code of its package, which has no tests.

The share of the group is 900 lines of working code. It does not hold: `internal/approval`, `internal/command` and
`enginecommand` take 153, which leaves 747 for `internal/agent`, and `internal/agent` needs 1 000. The 253 lines
over the share are all in `internal/agent`, and this is why, file by file (now → target):

| File | Now | Target | Real after G-13 | What the lines are |
|---|---|---|---|---|
| `agent.go` | 186 | 150 | 168 | `Parts`, the checks of `New`, `Start`, `Run`, the runner |
| `ledger.go` | 66 | 65 | 76 | the appender, the fold's entry, the methods the parts ask |
| `intake.go` | 69 | 50 | 60 | the owner check, the stranger's and the textless reply, the two kinds of input |
| `command.go` | 40 | 35 | 37 | a command's call, a press on a choice, a reply as buttons or text |
| `connect.go` → `tell.go` | 11 | 10 | 15 | `Tell` |
| `events.go` | 280 | 280 | 322 | ten event types with their stored forms, the table of the input kinds, the fold |
| `context.go` | — | 80 | 82 | what the model sees of a turn, the notices, the cut, the summary's block |
| `turns.go` | 164 | 100 | 122 | the loop, the step, the compaction, the delivery |
| `approval.go` | 294 | 100 | 109 | show, decide, close unanswered, run the approved call |
| `greet.go` | 35 | 30 | 29 | the input of a version |
| `live.go` | 105 | 80 | 84 | the drafter |
| `silence.go` | 21 | 20 | 21 | the marker's rule |

The fold of ten event types (280) and the life of an approval (225 over three files) are half of the package; both
are the journal's facts, and a fact cut from the fold is a capability cut. The number 1 000 is what remains after
every removal the changes in flight name (the eleven checks of an ended context, the flag `contextAdded`, the
`sync.Once` of the drafter, the three writers of a failed turn, the owner check written three times) and G-12
below. A smaller number would be a guess.

By capability, of the 1 000 lines of `internal/agent`: `telegram-text-turn` 540, `owner-approval` 225,
`live-answer` 80, `context-compaction` 60, `start-signal` 40, `version-greeting` 35, `chosen-silence` 20,
`prompt-cache` 0. Tests, of the 930: 320, 220, 90, 80, 60, 80, 30, 50.

## Requirements replaced

| Capability | Requirement | Why | Takes its place |
|---|---|---|---|
| `telegram-text-turn` | Turns of a chat run one at a time, in order | a scenario named `sendMessage`, which no code calls | the same requirement, modified |
| `telegram-text-turn` | Core reads three Telegram variables and its engine configuration | the adapter reads seven; the default channel was not named | The core names the variable it cannot start with |
| `telegram-text-turn` | A core restart runs the interrupted turn again | its pipeline scenario asserted private fields | An interrupted turn is run again after a restart |
| `context-compaction` | Production compacts its context | a past deployment, not a behaviour | The limits come from the configuration (kept) |
| `chosen-silence` | Every input reaches the model, which may choose silence | two scenarios compared `system.md` with its own phrases | Every input reaches the model, which may answer with the marker |
| `owner-approval` | A pending approval is shown in the default channel | the check belongs to `New`; thirty days on a clock test no timer | A gated call is shown as a card in the default channel |
| `owner-approval` | Approving runs the frozen call once and answers from its outcome | buttons "cleared as approved": a channel only removes them | Approve runs the frozen call once |
| `owner-approval` | Rejecting, duplicate presses and stranger presses never run the tool | the same; the events of a press on a closed card were not said | Reject, a repeated press and a stranger's press run no tool |
| `owner-approval` | A new owner message closes pending approvals as unanswered | the same | The owner's next message closes the open approvals as unanswered |
| `live-answer` | Nothing of a draft is stored | named a bus the stack does not have | A draft leaves nothing in the journal |

## Requirements left to others

Not touched here, so that two deltas do not change one requirement:

- `telegram-text-turn`: `A private text is served when it is the owner's` (replaced by `textless-intake`); `Long
  answers are split`, `A long approval card is sent in parts`, `A split keeps the formatting` (changed by
  `telegram-markdown`).
- `live-answer`: the five requirements `telegram-markdown` changes or removes.
- `version-greeting`: `Every version has its notes` and `The notes of 0.0.0.0 do not promise a sign-in in the chat`
  (both replaced by `dead-weight`).
- Requirements whose subject is the Telegram adapter or an engine adapter (polling, the token, the limits of
  drafts, the reports of the adapters, the cache counts of the runtimes) are kept as they are; their packages
  belong to other groups. Seen while reading and left to the owner of `internal/channel/telegram`: `live-answer`,
  `The thinking stays above the answer`, still speaks of blocks in its scenario `The thinking block comes first,
  then the answer`, where a draft is Markdown now.
- The purpose of `telegram-text-turn` still says "the engine node"; a delta cannot change a purpose. It is to be
  corrected when the change is archived.

## Gaps the code must close

Each is a difference between `master` and the shape the specs state. The owner is the change in flight that names
it; "none" means no change covers it.

- **G-1** `agent.New` does not refuse a default channel without approvals (`Start` does); the owner's place is a
  shared pointer `Start` fills; `Tell` before `Start` sends to an empty address. Owner: `agent-runner` D-9. The text
  `agent: not started` is this change's.
- **G-2** An ended context is turned into a stop in eleven places, and a failed turn is written in three. Owner:
  `agent-runner` D-6.
- **G-3** `approval.go` holds events, their fold, what the model sees and the part `approvals`; the parts read
  `ledger.state` fields; the table of input kinds holds steps with I/O. Owner: `agent-runner` D-7, D-8. The file
  `context.go` is this change's name for "the context assembly".
- **G-4** The intake computes "is the owner" three times and cuts a command's words from the text by an index.
  Owner: `agent-runner` D-10 (`channel.Inbound.Words`).
- **G-5** The turns name an approval; the drafter is closed twice behind a `sync.Once`. Owner: `agent-runner` D-11.
- **G-6** `connect.go` holds only `Tell`. Owner: `agent-runner` D-5.
- **G-7** `engine.Summary` builds the summary's block in the port; each adapter decides what a reply without text
  is. Owners: `port-purity` D-3, `edge-faults` D-3.
- **G-8** The linter's rule `agent` denies neither the adapters' packages (`internal/engine/adapter`,
  `internal/channel/adapter`) nor `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`. Owners:
  `port-purity` D-4, `linter-cover`.
- **G-9** `internal/approval`: `normalizeArguments` repeats the rule of `tools.Arguments` (no owner); one branch
  answers both a card's error and its refusal (`reading-rest` D-9 gives the refusal its own result; the split of
  the branch has no owner); `ForTurn` calls `panic` (`go-rules` D-2 names an error return there; `ForTurn` is
  called for every step by one caller that always gives both arguments, so the spec states the smaller shape: the
  check is deleted); `Pending` carries JSON names though `event-records` made it no stored form (no owner).
- **G-10** `enginecommand.New` returns the interface and keeps the caller's slice. Owner: `go-rules` D-7, D-8.
  Its menu's line `Switch: ` with no other engine is behaviour of `engine-command` and is left to that spec.
- **G-11** `internal/command/commandtest` does not exist. Owner: `agent-runner` D-1.
- **G-12** Every place that appends an event marshals its data and handles that error itself (`event(...)` at seven
  call sites). The ledger takes the typed data and builds the events in one place. Owner: none.
- **G-13** `internal/agent` has 1 271 lines of working code and `internal/approval` 91; the targets are 1 000 and
  80. `agent-runner` names the removals and no number. Owner of the number: none.
- **G-14** The tests are 2 543, 236 and 151 lines against 1 271, 91 and 53 of working code; the targets are 930, 80
  and 53. Owners of the way: `agent-runner` D-1…D-5 (every test runs the agent through `Run` and the doubles of
  the ports), `test-style` (`internal/approval`, `enginecommand`). Owner of the numbers: none.
- **G-15** The row of `AGENTS.md` for `internal/agent` names `connect.go` and not `context.go` and `tell.go`.
  Owner: the change that closes G-3 and G-6.

## Decisions

- **D-1** One fact, one place: the DDL of `events` is in `telegram-text-turn` only; `DUQ_DEFAULT_CHANNEL` likewise;
  a capability whose item is empty says so in one requirement ("reads no variable and uses no library").
- **D-2** The scenario of a budget is read in a pull request's description (lines before and after). It adds no
  step to the pipeline and no program.
- **D-3** A replaced requirement keeps the titles of the scenarios it carries over, since the requirement that held
  them is removed in the same delta.

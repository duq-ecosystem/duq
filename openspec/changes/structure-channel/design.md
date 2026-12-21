## Structure

The target shape of the group, after the changes in flight (`port-purity`, `install-app`, `agent-runner`,
`linter-cover`) and the gaps below. Lines are working code (no blank line, no comment) and tests, now → target.

| Package | One duty | May import | Imported only by | Working | Tests |
|---|---|---|---|---|---|
| `internal/channel` | The port: what the application asks of a channel (`Channel`, `Drafts`, `Approvals`, `Choices`, `Pairing`, `Inbound` and their values) | the standard library, without `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall` | anyone | 86 → 58 | 0 → 0 |
| `internal/channel/adapter` | What a channel adapter declares to the composition root and the installer (`Adapter`, `Install`, `Credential`, `Texts`) | the standard library, `internal/channel` | the channel adapters, `internal/channel/registry`, `internal/install`, `internal/provision`, `cmd/duq`; never `internal/agent` | — → 33 | — → 0 |
| `internal/channel/registry` | The channel adapters by name | the standard library, `internal/channel/adapter`, every channel adapter | `cmd/duq` | 23 → 18 | 0 → 0 |
| `internal/channel/telegram` | The Telegram adapter, the only caller of the Bot API | the standard library, `internal/channel`, `internal/channel/adapter`, `internal/environment`, `github.com/mymmrac/telego`, `github.com/cenkalti/backoff/v5` | `internal/channel/registry` | 670 → 786 | 930 → 1088 |
| `internal/channel/channeltest` | One recording channel in memory | the standard library, `internal/channel` | test files | — → 0 | — → 160 |
| The group | | | | 779 → 895 | 930 → 1248 |
| the link, inside `internal/install/screen` (not the group's package) | The hyperlink and the plain line of a link | as that package | `cmd/duq` | 22 → 25 | 72 → 60 |

Ports: `channel.Channel`, `channel.Drafts`, `channel.Approvals`, `channel.Choices`, `channel.Pairing` (signatures
in the delta of `channel-choice`); `install.Pairing`, the terminal of the pairing (delta of `link-buttons`).
Stored: no table; the line `DUQ_DEFAULT_CHANNEL` of `.env` and the secret `channel/<adapter>`. Libraries: `telego`
v1.14.0 and `backoff/v5` v5.0.3 in the Telegram adapter, `lipgloss` and `colorprofile` for the link; none is added.
The Bot API's limit of a rich message, 32768 UTF-16 units, is a constant of the protocol in `telegram.go`, not
configuration.

The files of `internal/channel/telegram`, lines: `adapter.go` 65, `telegram.go` 88, `receive.go` 108,
`pairing.go` 41, `send.go` 63, `cut.go` 90, `draft.go` 213, `approval.go` 98, `choice.go` 20.

The numbers above are the counts after round 4 of the review and the defects seen on production, not the targets
first written (`telegram` 640 and 640, the group 755 and 700): the adapter gained the hard line break of a paragraph
(`send.go`) and the closing of a draft's open marks (`draft.go`, about 80 lines), which the owner ruled after the
targets were set; its tests gained those two, and the cases of messages and presses now go through `Receive` and
assert the offset that confirms them, and the cases of the cut, the draft and the thinking go through `Send`,
`Draft` and `SendApproval`, where they went through private functions; `channeltest` holds the approvals,
choices and drafts of the agent's tests and the pairing and check of the core's and the pairing's. No line was found that does not carry a behaviour the owner observes.

## The share of 450 lines

The group's own capabilities fit: the port 60, the declaration 30, the registry 25, and of the Telegram adapter the
260 lines of `formatted-answers` and `channel-choice` (`send.go`, `cut.go`, `adapter.go`, `telegram.go`): 375.

The packages do not fit, by 305 lines, and no honest number makes them: `internal/channel/telegram` also holds the
adapter side of five capabilities of other groups, 380 lines — `draft.go` 134 (`live-answer`: the draft, the
thinking, the pace of Telegram's two limits), `approval.go` 89 (`owner-approval`: the card and its buttons),
`receive.go` 95 (`telegram-text-turn`, and the presses of `owner-approval` and `engine-command`), `pairing.go` 45
(`owner-identity`), `choice.go` 20 (`engine-command`). Each is one behaviour the owner observes in Telegram; none
can go without its capability. Either the shares of those groups carry these 380 lines, or the share of this group
is 755.

Tests: the adapter's tests are 1088 lines (see the reason under the table). No check program and no pipeline
step counts the lines: the two counts are the figures a pull request already states in its description.

## Changes in flight that touch the same requirements

- `telegram-markdown` (on `master`, not archived) modifies `Formatting reaches Telegram as formatting` and removes
  six requirements of `formatted-answers`. This delta touches none of them; the two archive in any order.
- `dead-weight` removes `The pairing and the closing line speak the channel's texts` and adds `The pairing and the
  closing line are the channel's texts`. This delta does the same under the same name, and its text also drops the
  old owner variable. Whichever is archived second: `dead-weight` drops its delta of `channel-choice`; this change
  turns its pair into one `MODIFIED` of the requirement `dead-weight` added.

## Not known from the code

Since `telegram-markdown`, Telegram renders the Markdown, so two kept requirements of `formatted-answers` hold only
if Telegram draws them so: `Text without marks is shown as written` (a single line break, a backslash escape, an
entity reference) and `Emphasis is shown as bold, italic and strikethrough` (`__text__`). They are verified on the
production installation with the scenarios of this delta before it is archived; one that Telegram draws otherwise is
corrected in the spec, not in the adapter.

Seen on the production installation: Telegram joins the lines of a paragraph by a space. The owner ruled that a
line break reaches Telegram as a line break, so the adapter makes it hard (`hardBreaks` in `send.go`: two spaces
before the break, GitHub Flavored Markdown's hard break, which the Bot API's page names its Markdown compatible with;
at the end of any other block two spaces are nothing). The page states no form of a gap between paragraphs: Telegram
draws an empty line between two paragraphs as a new line only, and the adapter adds nothing for it until the owner
names the form.

Seen on the production installation: a draft showed the `**` of a bold run not yet closed, and a `$` formula not yet
closed as an empty place. For the scenario `A draft with an open mark is shown` of `telegram-markdown`, a draft closes the
marks the last paragraph of its answer left open (`closeMarks` in `draft.go`) before the answer is cut, so that a
draft with the marks added never exceeds the limit of one message: the marks of
the Bot API's Markdown that open and close a run (`$$`, `**`, `__`, `~~`, `==`, `||`, a backtick, `$`; a single `*`
or `_` is also a bullet and a character of a name, and is not counted), a mark opening before a character that is
not white space and closing after one, the latest closed first after the answer's trailing white space, and a mark
that ends the answer left out. Inside a code span only its backtick counts; an answer inside a fenced code block is
left as it is. The final message is sent as the model wrote it.

## Gaps the code must close

In flight, named here so that the spec and the code meet:

- **G-1** (`port-purity` D-2) `Adapter`, `Install`, `Credential` and `Texts` move to `internal/channel/adapter`;
  `internal/channel` imports neither `net/http` nor `log/slog`.
- **G-2** (`install-app` R-5, D-3) `Install.OldOwner`, `DUQ_TELEGRAM_OWNER_ID` and the pairing by it are deleted;
  `internal/install` is given the adapters by its options and imports no registry; `registry.Adapters()` is exported.
- **G-3** (`agent-runner` D-1, D-10) `internal/channel/channeltest` replaces every hand-written double of a channel;
  `Inbound.Words` is cut in the adapter where the command's name is cut.

Covered by no change in flight:

- **G-4** `channel.ApprovalStatus` and its three constants leave the port: since `ResolveApproval` lost `status` no
  channel reads them. They are declared in `internal/agent`, which decides an approval and stores the decision.
- **G-5** `internal/channel/telegram/telegram.go`, 348 lines of six duties, is cut into `adapter.go`, `telegram.go`,
  `receive.go`, `pairing.go` and `send.go` as the delta names them; no function changes.
- **G-6** The adapter's configuration is stated twice, `variables` and `Config` with `Limit`, joined by
  `readVariables`: the channel is built from the variables read, and `Config`, `Limit` and the copying go (about 20
  lines). The parse of a button's data in `approval.go` is two `strings.Cut` (about 9 lines). The adapter is then
  at most 640 lines.
- **G-7** The tests of `internal/channel/telegram` go from 930 lines to at most 640: one table per function with
  rows in place of the tests that repeat a request's reading, and the tests of `New(Config{…})` led through the
  adapter's `New`.
- **G-8** `.golangci.yaml`: the allow list of `internal/channel/telegram` loses `internal/dialog` and
  `internal/gen/`, which it does not import, and gains `internal/channel/adapter`; a strict rule
  for `internal/channel/adapter`, and `internal/channel` in the rule `port`, which also denies the packages of the machine
  (`net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`); `internal/channel/channeltest`, a `<port>test`
  package, has no rule (`A-3`); `internal/channel/registry` is refused outside
  `cmd/duq`.
- **G-9** The tests of the link in `internal/install/screen/link_test.go` (72 lines without the QR code's) go to at
  most 60, without the assertion helpers `checkHyperlink` and `checkNoButton` (`install-app` R-8 names them).

## Structure

The target shape of the group, after the changes in flight (`port-purity`, `install-app`, `agent-runner`,
`linter-cover`) and the gaps below.

| Package | One duty | May import | Imported only by |
|---|---|---|---|
| `internal/channel` | The port: what the application asks of a channel (`Channel`, `Drafts`, `Approvals`, `Choices`, `Pairing`, `Inbound` and their values) | the standard library, without `net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall` | anyone |
| `internal/channel/adapter` | What a channel adapter declares to the composition root and the installer (`Adapter`, `Install`, `Credential`, `Texts`) | the standard library, `internal/channel` | the channel adapters, `internal/channel/registry`, `internal/install`, `internal/provision`, `cmd/duq`; never `internal/agent` |
| `internal/channel/registry` | The channel adapters by name | the standard library, `internal/channel/adapter`, every channel adapter | `cmd/duq` |
| `internal/channel/telegram` | The Telegram adapter, the only caller of the Bot API | the standard library, `internal/channel`, `internal/channel/adapter`, `internal/environment`, `github.com/mymmrac/telego`, `github.com/cenkalti/backoff/v5` | `internal/channel/registry` |
| `internal/channel/channeltest` | One recording channel in memory | the standard library, `internal/channel` | test files |
| the link, inside `internal/install/screen` (not the group's package) | The hyperlink and the plain line of a link | as that package | `cmd/duq` |

Ports: `channel.Channel`, `channel.Drafts`, `channel.Approvals`, `channel.Choices`, `channel.Pairing` (what each
offers is in the delta of `channel-choice`); `install.Pairing`, the terminal of the pairing (delta of `link-buttons`).
Stored: no table; the line `DUQ_DEFAULT_CHANNEL` of `.env` and the secret `channel/<adapter>`. Libraries: `telego`
v1.14.0 and `backoff/v5` v5.0.3 in the Telegram adapter, `lipgloss` and `colorprofile` for the link; none is added.
The Bot API's limit of a rich message, 32768 UTF-16 units, is a constant of the protocol in `send.go`, beside the
one `send`, not configuration.

The files of `internal/channel/telegram`: `adapter.go`, `telegram.go`, `receive.go`, `pairing.go`, `send.go`,
`cut.go`, `draft.go`, `approval.go`, `choice.go`.

`internal/channel/telegram` also holds the adapter side of five capabilities of other groups: `draft.go`
(`live-answer`: the draft, the thinking, the pace of Telegram's two limits), `approval.go` (`owner-approval`: the card
and its buttons), `receive.go` (`telegram-text-turn`, and the presses of `owner-approval` and `engine-command`),
`pairing.go` (`owner-identity`), `choice.go` (`engine-command`). Each is one behaviour the owner observes in
Telegram; none can go without its capability.

The adapter's tests lead the cases of messages and presses through `Receive` and assert the offset that confirms
them, and the cases of the cut, the draft and the thinking through `Send`, `Draft` and `SendApproval`, not through
private functions; `channeltest` holds the approvals, choices and drafts of the agent's tests and the pairing and
check of the core's and the pairing's.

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
- **G-5** `internal/channel/telegram/telegram.go`, of six duties, is cut into `adapter.go`, `telegram.go`,
  `receive.go`, `pairing.go` and `send.go` as the delta names them; no function changes.
- **G-6** The adapter's configuration is stated twice, `variables` and `Config` with `Limit`, joined by
  `readVariables`: the channel is built from the variables read, and `Config`, `Limit` and the copying go. The parse
  of a button's data in `approval.go` is `strings.CutPrefix` of the prefix and `strings.Cut` of the rest.
- **G-7** The tests of `internal/channel/telegram` have one table per function with
  rows in place of the tests that repeat a request's reading, and the tests of `New(Config{…})` led through the
  adapter's `New`.
- **G-8** `.golangci.yaml`: the allow list of `internal/channel/telegram` loses `internal/dialog` and
  `internal/gen/`, which it does not import, and gains `internal/channel/adapter`; a strict rule
  for `internal/channel/adapter`, and `internal/channel` in the rule `port`, which also denies the packages of the machine
  (`net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`); `internal/channel/channeltest` has the strict
  rule `channel-double`, the standard library and `internal/channel`; `internal/channel/registry` is refused outside
  `cmd/duq`. Corrected after the code: the gap first said `channeltest` has no rule, and `A-3` later gave every test
  double a strict rule of its own (commit `a639974`).
- **G-9** The tests of the link in `internal/install/screen/link_test.go` lose the assertion helpers `checkHyperlink` and `checkNoButton` (`install-app` R-8 names them).

Corrected after the code: the refusal of a `DUQ_DEFAULT_CHANNEL` that names no adapter is the registry's error,
`no channel adapter named "<name>"`, as `structure-core` states it for `duq pair`; the delta first gave another text.

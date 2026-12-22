## Context

**The port.** `internal/channel/channel.go` declares `Channel` (`Name`, `Receive`, `Send`), the error `ErrRefused`,
the optional ports `Drafts`, `Approvals`, `Choices` and `Pairing`, and the values they carry. Its comments say what
each promises.

**The suites of the other ports.** `journaltest.Contract(t, open)` runs a table of named cases, each on a new
journal `open` returns; `journaltest`'s own test runs it on the journal in memory and `test/integration` on
Postgres. `enginetest.Contract(t, newEngine)` gives each case's script to the opener, and each engine adapter's
package turns the script into what its runtime answers through the transport of the test.

**The channel in memory.** `channeltest.Channel` records every call as a line, hands over what the test hands it
(`Hand`), fails every call with one error (`Fail`), shows a text as a number of messages (`Messages`) and offers the
optional ports through views (`Plain`, `Approvals`, `Choices`, `Drafts`).

**The adapter's tests.** `internal/channel/telegram` builds its channel through a transport of the test (`through`,
`recorder`), which records the calls of the Bot API and answers them.

## Structure

| Name | What changes | Decision |
|---|---|---|
| `channeltest.Contract` | New: the suite, a table of named cases as `journaltest.Contract` has | D-1, D-3 |
| `channeltest.Platform` | New: the platform's side the opener returns with the channel | D-2 |
| `channeltest.Channel` | Is its own platform's side: counts the messages it took and keeps the buttons under each | D-2 |
| `internal/channel/channeltest` tests | New: the suite on the four views of the channel in memory; a channel that breaks a promise fails a case | D-4 |
| `internal/channel/telegram` tests | New file: the platform's side over the package's recording transport, and the one call of the suite | D-5 |

`channeltest` keeps its imports: the standard library and `internal/channel`. No working package changes, and no
library is added.

## Decisions

- **D-1 The form is `journaltest.Contract`.** One exported function of the test and an opener; inside, a table of
  cases, each run as a subtest on a channel opened for it. The opener returns the channel and its platform's side.

- **D-2 The platform's side is asked in the port's words.** `Platform` is what the suite needs to see a promise
  from outside the channel, and nothing an adapter would have to invent:
  the delivery of one arrival to the running `Receive`, given as the `channel.Inbound` the channel is to hand over,
  whose identifier the platform's side chooses; a switch that refuses every later send for good with a text; a
  switch that lets every later send not arrive; the number of messages posted; the labels of the buttons under a
  posted message; and a text the platform shows as two messages. The channel in memory answers each from what it
  records; the adapter's test answers each through its transport.

  *Rejected:* a script of the platform's raw answers: it would name a platform. *Rejected:* reading the recorded
  lines of the channel in memory: an adapter has none.

- **D-3 The cases are the port's comments.** Each case of the delta is one sentence of `channel.go`. An optional
  port is found by a type assertion on the opened channel; its cases run when it is offered. Waiting for `Receive`
  is by `testing/synctest`, as the tests of the agent wait.

- **D-4 The suite is shown to fail.** Two tests of `channeltest` run a case each, the refused send and the arrivals,
  on a channel that breaks it, against a `testing.TB` of the test that records the failure, so a suite that checks
  nothing is seen.

- **D-5 The adapter's side.** The Telegram package's test builds the channel with `through` and a transport that
  turns a delivery into the update of `getUpdates`, a refusal for good into the Bot API's answer of a refused
  request with the text, a send that does not arrive into a failed round trip, and reads the posted messages and
  their buttons from the recorded calls. It lives in the adapter's package, which may name its platform; the suite
  does not.

## Risks

- The platform's side of an adapter is test code that could be wrong in the adapter's favour. The adapter's own
  tests, which read the recorded requests, stay.
- If the Telegram adapter cannot hand over an arrival with a field the suite gives (an address or a sender the Bot
  API has no place for), the case is reworded to what the port promises; the implementer stops and reports instead
  of weakening the suite.

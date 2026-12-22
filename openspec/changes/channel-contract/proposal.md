## Why

The project owner: all channels work through the one interface, and a new channel must be easy to add; the port
`channel` must be covered by a shared contract suite.

The ports `journal`, `secrets`, `identity`, `nodes`, `tools`, `connectors` and `engine` each have one suite of
tests, `<port>test.Contract`, which their implementation in memory and every adapter pass. The port `channel` has
none: `internal/channel/channeltest` is a recording channel in memory, and what `internal/channel/channel.go`
promises the application is held only by the tests of the one adapter, `internal/channel/telegram`, in that
adapter's own words. Nothing shows that the channel in memory, which every test of the application runs on, behaves
as an adapter does, and a second adapter would have nothing to be held to.

## What Changes

- **`channeltest.Contract`** is one suite of what the port `channel` promises the application, in the form of
  `journaltest.Contract`: a function of the test and of an opener, which returns for each case a new channel with
  the platform's side of it. It names no adapter.
- **The platform's side** is what the suite asks of whoever opens the channel, as `enginetest.Contract` asks a
  script: to deliver an arrival, to refuse sends for good with a text, to let sends not arrive, to tell how many
  messages were posted and which buttons a message has, and to give a text the platform shows as two messages.
- **The suite runs twice**: in the tests of `internal/channel/channeltest`, on the channel in memory, and in the
  tests of `internal/channel/telegram`, on the channel the adapter builds, its calls going through the
  `http.RoundTripper` of the test, as that package's tests do today (`A-14`: a test answers for an outside system
  through the transport it gives the code).
- **The channel in memory gains the platform's side**: it tells the messages it took and the buttons under them.
- **Every channel adapter keeps the suite**: stated as a requirement. No linter rule holds that a package calls a
  suite, for this port or for any other, and none is added.

The cases, each derived from the comments of `internal/channel/channel.go`:

1. A message of text, a command with its words, an approval press and a choice press are handed over with every
   field.
2. An error of `accept` ends `Receive` with that error.
3. `Receive` whose context ends returns the context's error.
4. `Send` posts one message a call and tells whether one follows.
5. A part that is not a message of the text is `channel.ErrRefused`, and nothing is posted.
6. A send the platform refuses for good is `channel.ErrRefused` with the platform's text; a send that did not
   arrive is an error that is not `ErrRefused`.
7. A draft the platform does not show has no outcome, and the answer is sent all the same (`Drafts`).
8. A card returns the identifier of its message, which has buttons, and loses them when it is resolved
   (`Approvals`).
9. A text with choices is sent with one button per choice, and a press on one arrives as its `ChoicePress`
   (`Choices`).

Cases 7 to 9 run on a channel that implements the optional port and are skipped by none: a channel without the port
has no such case.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `channel-choice`: the contract of the port `channel` as one suite; the channel in memory passes it and tells the
  platform's side of itself; every channel adapter passes it.

## Requirements of open changes this change builds on

None is modified. The suite reads the port as `send-outcome` left it (`ErrRefused`, a draft without an outcome) and
as `core-one-owner` left `Receive` (the context's error); this change is archived after both.

Pull requests 266 and 267 touch no file and no requirement of this change. `channel-switch` adds a requirement that
names what a new channel takes; this change adds the suite to that list, whichever merges second.

## Impact

Code: `internal/channel/channeltest` (`Contract`, the platform's side of the channel in memory, its own test);
`internal/channel/telegram` (one test file that opens the adapter's channel for the suite); `AGENTS.md` (the row of
`internal/channel/channeltest`). No working code changes.

Stored: nothing.

Dependencies: none added.

Deliberately absent:

- **No case that a message which was not accepted is offered again.** The port promises that it is not confirmed to
  the platform; that it comes again is the platform's doing, and the tests of each adapter hold the missing
  confirmation in the adapter's own words.
- **No case that a channel offers exactly the optional ports it declares.** Nothing declares them: a channel offers
  an optional port by implementing it, and `adapter.Adapter` names none.
- No case of `Pairing`: it is the installer's, not what the application asks of a channel.
- No linter rule that an adapter's tests call the suite.
- No double of a platform outside the tests: the working code is not changed.

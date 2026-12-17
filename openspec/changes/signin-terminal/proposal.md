## Why

The owner reversed `channel-setup`: the engine is signed in on the installer's terminal again, for every engine, and
the dialogue in the default channel is cancelled. What `channel-setup` made uniform stays: every adapter's sign-in is
made of the same two steps of `engine.Dialogue`, a link and a question, and every engine's link and the pairing's link
are drawn by one function of Duq's screen, so that the owner sees one kind of link however the engine signs in.

The owner also reported that the Claude sign-in link of release `454b4f4` could not be copied in the terminal panel of
a desktop application (xterm.js): the triple-click and Ctrl+Shift+C of the hint ended the installer with
`duq: interrupted`. The bytes of that screen were captured and replayed in xterm.js 6.0.0: no mouse tracking mode or
alternate screen is turned on, the link's rows are written once and never again, a triple-click selects exactly the
link and the selection survives every later write, Ctrl+Shift+C with that selection sends nothing to the program, and
the link provider opens the whole link on Ctrl+click. Nothing in Duq's output explains the report, so this change
fixes nothing there; it adds a pipeline test that keeps those properties at the widths 40, 80 and 120.

## What Changes

- **The sign-in on the terminal.** `duq login` runs one attempt of the configured engine's sign-in through
  `engine.Dialogue`, implemented by `internal/install/screen`: `Link` is the screen's one `Link`, the same the pairing
  uses (prompt, the link alone on its line in the accent colour, the two hint lines, the QR code where it fits); `Ask`
  is a field titled with the question that stays with `The answer is empty.` under it while the answer is empty. A
  refused attempt ends `duq login` with the status 1 and its error; Ctrl-C ends it with 130. `duq login --status`
  stays.
- **Adapters.** `claude` and `antigravity` keep reading their CLI's screen on a pseudo-terminal the owner does not see,
  inside their adapters, with their contract tests; `native` asks for the key. Their questions become field titles:
  `Paste the code from the page`, `Paste the authorization code from the page`, `API key of the model provider`.
- **The installer.** Back to the order of `454b4f4`: configuration, pairing, sign-in of a signed-out engine in the
  core's container on the installer's terminal, then the start of the stack and the node. The hint the installer
  showed above an engine whose CLI drew its own link is gone: no engine's CLI draws on the terminal any more.
- **The core.** It no longer signs in. At every start it has the runner greet the owner on its version (the input of
  `version-greeting`); a signed-out engine fails that turn, and every turn, with
  `Turn failed: the engine is signed out; run the install command on the server again.` `DUQ_DEFAULT_CHANNEL` stays:
  it names the channel of the greeting, and the core refuses a name of no channel it runs.
- **Removed.** The core-led sign-in (`internal/agent/signin.go`), `agent.Setup`, `engine.Questions`,
  `engine.Progress`, `engine.Step`, `engine.Outcome`; `channel.Setup` and `Channel.Delete`, `Inbound.Message` and
  `Inbound.Sent`, and Telegram's `deleteMessage`; `bus.Publish` and `bus.Subscribe`; the installer's progress screen
  (`Screen.Follow`); the package `internal/questions/postgres`; the core's reading of the sign-in limits; the
  `channel-setup` change, which was never archived.

## What is stored

- The table `credentials` stays as it is: what a sign-in hands to Duq.
- The table `sign_in_questions` is dropped by the new migration `0006_drop_sign_in_questions.sql`; the applied
  migration `0005` that created it is left as it is. Nothing reads or writes it any more.

## Deliberately absent

- No retry of a refused attempt inside `duq login`: the install command, run again, asks again.
- No change to the terminal modes the Charm stack turns on (focus reporting, bracketed paste, keyboard enhancements):
  the replay shows none of them takes the link's selection away.
- No bus message: `duq.signin.v1.Progress` is retired by deleting its file and naming it under `FILE_NO_DELETE` in
  `proto/buf.yaml`.

## Capabilities

### New Capabilities

- `signin-terminal`: the sign-in of every engine on the installer's terminal through one screen of a link and a
  question; the default channel of the greeting.

### Modified Capabilities

- `engine-claude`: the token is taken through Duq's screen, not the CLI's.
- `engine-native`: the key is asked in Duq's field; a refused key ends `duq login`.
- `install`: the hint above a CLI's own link is gone.

## Impact

`cmd/duq` (`login`, `core`), `internal/agent`, `internal/engine` and its three adapters' questions,
`internal/install`, `internal/install/screen`, `internal/channel`, `internal/channel/telegram`, `internal/bus`,
`internal/migrations`, `proto/`, `.golangci.yaml`, `deploy/.env.example`, `docs/`, `README.md`, `AGENTS.md`, tests.
The pending changes `claude-signin-link`, `link-open-copy`, `installer-links` and `version-greeting` are archived
before this one; `version-greeting`'s spec is aligned with the terminal sign-in in this change.

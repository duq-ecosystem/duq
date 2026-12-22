## Context

`duq login` (`cmd/duq/login.go`) runs the adapter's `RuntimeSignIn` once on the owner's terminal, then the attempts
of the adapter's `Login` on Duq's sign-in screen (`screen.ForSignIn`). Between the installer's step and the runtime's
own screen Duq shows nothing, and after it only the adapter's question. What an adapter is to the installer is the
struct `adapter.Adapter` of `internal/engine/adapter`; the registry is its only reader by name.

Facts the steps are stated from:

- Claude: `claude setup-token` shows a link of `claude.ai/oauth/authorize`, asks for the code of the page, prints
  the token and exits (`engine-claude`, the archived `claude-token-question`); the token starts with `sk-ant-oat01-`
  and is wrapped over rows by a terminal narrower than it (`claude-token-paste`).
- Antigravity: `agy login --no-browser` shows a link of `accounts.google.com/o/oauth2/auth` whose `redirect_uri` is
  on `antigravity.google` and asks `Paste the authorization code`
  (`TestTheInstalledAntigravityCLISignsInOnTheOwnersTerminal` of `test/integration`); after an exit with 0 Duq asks
  nothing and reads `agy login --status` (`signin-native-screens`).

## Decisions

- **D-1 The steps are a declaration of the adapter.** `adapter.Adapter` gains `RuntimeSignInSteps []string`: what the
  screen of `RuntimeSignIn` asks of the owner and what follows it, in order, one sentence or two a step, each shorter
  than 77 characters so that its numbered line fits 80 columns. An adapter without them leaves the field empty.
- **D-2 Duq's sign-in screen shows them.** The value `screen.ForSignIn` returns gains `Steps(steps []string) error`.
  Both screens write the same text: the heading `The steps of this sign-in:`, each step on a line as `<n>. <step>`,
  and an empty line; no steps, nothing. The styled screen writes the heading bold in the accent colour through the
  writer of its other lines; the plain screen writes it as it is. The text is built by one function of the package.
- **D-3 `duq login` shows them before the runtime's sign-in.** `login` builds the sign-in screen first and, for an
  adapter with a `RuntimeSignIn`, calls `Steps` with the adapter's declaration, then `RuntimeSignIn`, then the
  attempts on the same screen. No name of an adapter is read. An adapter without a `RuntimeSignIn` is shown no steps.
  The steps are shown whether or not the input is a terminal: a sign-in that then refuses to start without one (the
  Claude adapter's) fails as before, under the steps.
- **D-4 The Claude question tells to paste.** `tokenQuestion` is `Paste the token the Claude CLI printed above`.
  `subscriptionToken` and the two refusals of the token's form are untouched.
- **D-5 Both adapters with a sign-in of their own declare steps.** The Claude adapter's five and the Antigravity
  adapter's three are in the `signin.go` of each, beside its `RuntimeSignIn`; the Claude step that names the prefix
  reads the constant `tokenPrefix`.

## Structure

| Package | What changes | Decision |
|---|---|---|
| `internal/engine/adapter` | `Adapter` gains the field `RuntimeSignInSteps` | D-1 |
| `internal/engine/claude` | `signin.go` declares the steps; `tokenQuestion` changes; `Adapter()` sets the field | D-4, D-5 |
| `internal/engine/antigravity` | `signin.go` declares the steps; `Adapter()` sets the field | D-5 |
| `internal/install/screen` | The sign-in screens gain `Steps`; one function builds the text | D-2 |
| `cmd/duq` | `login` shows the steps before `RuntimeSignIn` | D-3 |

No package, port, table, secret, variable or library is added, and no import rule of `.golangci.yaml` changes:
`internal/install/screen` takes the steps as strings and does not import `internal/engine/adapter`. Libraries: the
ones the screen already draws with, `charm.land/lipgloss/v2` for the heading's style
(<https://pkg.go.dev/charm.land/lipgloss/v2#Style.Render>).

## Tests

- `Pipeline: The token question keeps a token the CLI accepts` and the other scenarios of the token keep their tests of
  `internal/engine/claude`, which read the new question.
- `Pipeline: The steps of a runtime's sign-in are shown before it runs` is a test of `cmd/duq`: for each adapter of
  the registry that declares steps, `duq login` without a terminal and with a runtime that does not exist leaves the
  heading and the adapter's steps alone on the standard output and exits with 1. It names no adapter.
- The three scenarios of the screen are tests of `internal/install/screen`: the styled drawing is read off
  `screentest`, the plain one off its writer.
- The texts of the steps themselves are read on the production installation, by the two scenarios of the owner.

## Alternatives

- **A branch on the engine's name in `cmd/duq` or in the screen.** Refused: `A-11`; what an adapter is to the
  installer is declared by the adapter.
- **The steps written by `RuntimeSignIn` itself to the owner's terminal.** Refused: the adapter would draw on the
  terminal in a style of its own, beside Duq's screen, and each adapter would decide the heading and the numbering.
- **A longer label of the field in place of the steps.** Refused: the field comes after the CLI has ended, when the
  owner must already have copied the token.

## Risks

- [A vendor changes what its sign-in screen asks] → the steps are one function beside the `RuntimeSignIn` that runs
  that screen, and the screen of the CLI stays the one the owner acts on.
- [A terminal narrower than a step] → the terminal wraps the line; nothing of the step is lost.

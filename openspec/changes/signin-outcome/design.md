## Context

`claude.Login` runs `claude setup-token` on a pseudo-terminal of 50 × 200, shows the CLI's link, asks for the code and
writes `code + "\r"` to the pseudo-terminal in one write. It then waits, at most `Config.SignInOutcomeTimeout`, for a
row with `OAuth error: ` or for the end of the CLI's output.

Measured on the development machine, CLI 2.1.351 (the vendor's `latest` on 17 Dec 2026; `stable` 2.1.345) and 2.1.335,
each installed by the vendor's script with the version as its argument into a temporary home, `setup-token` on a
pseudo-terminal of 50 × 200 with the adapter's environment, a made-up code of 45 characters, `#` and 43 characters:

| Typed | What the CLI wrote after it | Both versions |
|---|---|---|
| `code + "\r"`, one write | the field redrawn with the code masked, `***…BBBBBB`, then nothing for 40 seconds | the same |
| `code`, then `"\r"` once the CLI has drawn the code | `✶ Finishing sign-in…`, then 0.2–0.3 s later `✘ OAuth error: That code wasn't accepted. …` | the same |

So the cause is how the adapter types, not a change of the CLI. The bundle of 2.1.351 holds the field's text
`Paste code here if prompted` and paste handling of its input (`onPaste`, `takesUnmarkedPaste`); the measurement shows
its effect: a carriage return that arrives in one read with text before it is not taken as Enter. A person's Enter
arrives in a read of its own.

## Goals / Non-Goals

**Goals:** the Claude CLI submits the owner's code; the pipeline covers the submission and the refusal with the real
CLI; the terminal shows progress while any engine checks the answer; a passed limit says what the CLI showed.

**Non-Goals:** reading a new screen format; a pinned CLI version; any other engine's limit errors.

## Decisions

### D-1. The code, then Enter

`signIn.outcome(ctx, code, limit)` replaces the write in `Login` and the call of `token`:

1. `passed := s.after(limit)`, once: one limit for the whole outcome, as before.
2. It notes how many bytes the CLI has written, writes `code` to the pseudo-terminal, and waits (`wait`, on `passed`)
   until the CLI has written more bytes than noted, or its output has ended.
3. It writes `"\r"`.
4. It waits, on the same `passed`, for the refusal or the end of the CLI's output, and reads the token, as `token` did.

`wait` takes the channel of the limit instead of the limit, so that one limit spans steps 2 and 4; `link` makes its own
channel from `SignInLinkTimeout`. A limit passing in step 2 or step 4 is the outcome error. No pause, no other timer.

The comment at the top of `signin.go` says that the code and Enter are typed separately, and why.

### D-2. The screen in a limit error

`shownScreen()` returns the non-empty rows of the CLI's screen, trimmed of spaces, joined by ` | `, with every match of
`[A-Za-z0-9_#*-]{20,}` replaced by `[masked]`: a subscription token (`sk-ant-oat01-…`), the owner's code
(`<part>#<part>`), the CLI's masked field (`***…BBBBBB`, whose last characters are the code's) and the long parameters
of the link. English words, the banner and the box drawing of the CLI's art do not match.

Both limit errors end with it:

- `the Claude CLI 2.1.351 showed no sign-in link within 30 seconds: the output of the installed Claude CLI is not what
  Duq expects; the CLI's screen: <rows>`
- `the Claude CLI 2.1.351 showed neither a token nor a refusal of the code within 120 seconds: the output of the
  installed Claude CLI is not what Duq expects; the CLI's screen: <rows>`

They still wrap `errUnexpectedOutput`.

### D-3. Progress while the answer is checked

`engine.Dialogue` gains `Check(ctx, run func(ctx) error) error`: it runs `run`, which works on the owner's last answer,
while the screen shows it is being checked, and returns `run`'s error.

- Styled (`screen.SignIn` on a terminal): the spinner element of the installer's steps (`styled.spin`, the one of
  `Starting Duq`) with the title `Checking the answer`; then `✓ Signed in`, or `✗ Checking the answer` when `run`
  failed, above the refusal or the error that follows. Ctrl-C cancels `run`'s context and returns `ErrInterrupted`, as
  in every step.
- Plain: runs `run` and prints `Signed in` as a line after a success.

Each adapter puts everything after the answer inside `Check`:

- `claude`: `outcome`, the check of the token by one step, and keeping it.
- `antigravity`: the write of the code, its outcome and the status check.
- `native`: the check of the key with `GET <URL>/models` and keeping it.

The texts are the screen's, so they are the same for every engine.

### D-4. The pipeline goes past the link

`TestTheInstalledCLIShowsItsSignInLink` becomes `TestTheInstalledCLIShowsItsLinkAndRefusesAMadeUpCode`. After the
link, it calls `outcome` with a made-up code of the real form (45 characters of `A`, `#`, 43 of `B`) and the outcome
limit of `deploy/.env.example`, and requires an `engine.Refusal` that holds `errCodeRefused`. The CLI asks the vendor's
endpoint, which refuses the code; no account is used and nothing is signed in. What breaks it: the CLI no longer takes
typed input as before, its refusal is drawn differently, or the vendor's endpoint is unreachable.

## Testing

- `internal/engine/claude`, unit tests on a `signIn` whose terminal is a pipe and whose output is written by the test
  (recorded output of the real CLI, not a program that imitates it):
  - the code is written without a carriage return; with no output after it and the limit fired, nothing more is
    written and the outcome error is returned;
  - once output follows the code, the carriage return is written, and the recorded refusal then ends the attempt
    with a refusal;
  - the limit errors carry the screen with the code, the masked field and the link's long parameters masked;
  - `shownScreen` masks a token.
- `internal/engine/claude`, the contract test of D-4 against the CLI the vendor's installer gives at the time of the
  run.
- `internal/engine/native`: the dialogue's `Check` runs the check of the key.
- `internal/install/screen`: `Check` on the styled screen (pseudo-terminal and `github.com/vito/midterm`) shows
  `✓ Signed in` after a success and `✗ Checking the answer` after a failure; the plain one prints `Signed in`.
- On production: the owner pastes the code of the page; the terminal shows `Checking the answer` and then
  `✓ Signed in`, and the install command ends with `Duq is installed.`

## Risks / Trade-offs

- A CLI that does not draw anything after the typed code ends at the outcome limit, now with its screen in the error.
- The contract test needs the vendor's token endpoint: an outage of it fails the pipeline.
- A run of 20 such characters in a CLI's sentence would be masked in the error; the CLI's sentences hold none.

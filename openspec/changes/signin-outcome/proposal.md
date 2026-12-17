## Why

On a clean installation with the engine `claude` (Claude CLI 2.1.351), the owner pasted the code of the sign-in page
and pressed Enter. The field disappeared, the terminal showed nothing for two minutes, and then the install command
ended with `the Claude CLI 2.1.351 showed neither a token nor a refusal of the code within 120 seconds: the output of
the installed Claude CLI is not what Duq expects`.

Reproduced with the CLI 2.1.351 and 2.1.335 on a pseudo-terminal of 50 × 200 with the adapter's environment and a
made-up code of the same form (`<45 characters>#<43 characters>`):

- The adapter writes the code and its carriage return in one write (`code + "\r"`). The CLI draws the code in its field,
  masked (`****…BBBBBB`), and then nothing at all for 40 seconds: the carriage return was not taken as Enter.
- The code in one write and the carriage return in a second write after the CLI has drawn the code: the CLI shows
  `Finishing sign-in…` and, 0.2 seconds after the carriage return, `OAuth error: That code wasn't accepted. …`.

Both versions behave the same, so the cause is not a new CLI version: the CLI reads input that arrives in one read with
text before a carriage return as a paste, in which a carriage return is part of the pasted text and not Enter. The code
was never submitted. The pipeline did not see it, because its test of the real CLI stops at the link.

The owner also saw a terminal that looked hung for two minutes, and an error that did not say what the CLI showed.

## What Changes

- **The Claude sign-in submits the code.** The adapter writes the code, waits until the CLI has drawn something after
  it, and only then writes the carriage return. Both waits are within the existing outcome limit
  (`DUQ_ENGINE_SIGNIN_OUTCOME_TIMEOUT`). The workaround is in `internal/engine/claude/signin.go` with its reason.
- **The pipeline goes past the link.** The test of the installed CLI also types a made-up code of the real form through
  the adapter and requires the CLI's refusal, read as a refusal, within the outcome limit of `.env.example`.
- **A progress line while the answer is checked.** From the moment the owner submits the code or the key until its
  outcome, the sign-in screen shows the spinner of the installer's steps with `Checking the answer`, then
  `✓ Signed in`, or a cross before the refusal or the error. Every engine (`claude`, `antigravity`, `native`) does it
  through the one sign-in dialogue.
- **A diagnosable limit error.** When a limit of the Claude sign-in passes (the link or the outcome), the error ends
  with `; the CLI's screen: <rows>`: the non-empty rows of the CLI's screen, trimmed, joined by ` | `, with every run of
  20 or more characters of a token or a code (`A–Z a–z 0–9 _ - # *`) replaced by `[masked]`.

## What is stored

Nothing new.

## Deliberately absent

- A pinned CLI version: the cause is not a CLI version; the installer and the test keep taking the vendor's current
  release.
- A pause between the code and the carriage return: the adapter waits for the CLI's output, not for a time.
- Bracketed paste of the code: not needed; the code typed as plain input and Enter after the CLI has drawn it is
  submitted by both measured versions.
- The CLI's screen in the error of any engine but `claude`, and in any error but a passed limit.
- A limit or a retry of the progress line itself.

## Capabilities

### New Capabilities

- `signin-outcome`: the outcome of the owner's answer to a sign-in is awaited visibly, the Claude CLI is given the code
  so that it submits it, and a Claude CLI that shows no outcome is named with what it showed.

### Modified Capabilities

None.

## Impact

- `internal/engine`: `Dialogue` gains `Check`.
- `internal/engine/claude`: the code and Enter are typed separately; the limit errors carry the masked screen; the
  sign-in's outcome runs inside `Check`; the contract test types a made-up code.
- `internal/engine/antigravity`, `internal/engine/native`: the outcome of the answer runs inside `Check`.
- `internal/install/screen`: `SignIn.Check`, styled and plain.
- Libraries: none new.

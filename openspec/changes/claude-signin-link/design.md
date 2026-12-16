## Context

`duq login` runs in the core's container on the installer's terminal (`docker compose run -e TERM duq login`). With
the engine `claude` it starts `claude setup-token` on a pseudo-terminal of the size of that terminal, copies the
owner's keys to it and its output to the owner, and reads the token off the screen the CLI leaves when it exits.

Recorded from `claude setup-token` 2.1.351 on a pseudo-terminal of 70 columns, with exactly the adapter's environment
(no `TERM`), the part after the banner:

```
ESC[2GBrowser ESC[10Gdidn't ... ESC[52GESC[38;5;248m(c ESC[55Gto ESC[58Gcopy)ESC[39m CR CR LF CR CR LF
ESC]8;id=1rzk5ly;https://claude.ai/oauth/authorize?I9ie…QrU8 BEL ESC[38;5;248mhttps://claude.ai/oauth/authorize?I9ie…3_k
ESC[39m ESC]8;; BEL CR CR LF
ESC]8;id=1rzk5ly;https://claude.ai/oauth/authorize?I9ie…QrU8 BEL ESC[38;5;248meGr5QrU8 ESC[39m ESC]8;; BEL CR CR LF
CR CR LF ESC[2GPaste ESC[8Gcode ESC[13Ghere ESC[18Gif ESC[21Gprompted CR CR LF ESC[2G> …
```

The private modes it sets are `?25l/h`, `?1004h`, `?2004h` and `?2031h`; no mouse mode and no alternate screen. On
`c` it writes `ESC]52;c;<base64 of the link>BEL` and `(Sent via OSC 52 · select the URL manually if paste fails)`.

Typed into its pseudo-terminal, a code and a carriage return in one write are taken: it shows `Finishing sign-in…`.
A code it refuses is answered, without the CLI exiting, by

```
✘ OAuth error: That code wasn't accepted. It may be incomplete, expired, already used, or from an earlier sign-in
  attempt. Sign in again to get a new code.

 Press Enter to retry
```

An empty line is ignored. A code it accepts makes it print the token and exit, which is how `Login` reads the token
today. Nobody answering its queries of the terminal does not stop it.

## Goals / Non-Goals

**Goals:** the owner sees the Claude sign-in link drawn by Duq the way the pairing link is drawn, enters the code in
Duq's own field, and never sees the CLI's screen.

**Non-Goals:** the Antigravity sign-in; a second try of a refused code within one run; any change to how the token is
kept or checked.

## Decisions

### D-1. The port: Duq's own screen of a sign-in

`engine.Stdio` gets the field `Screen engine.Screen`:

```go
// Screen is Duq's own screen on the terminal of a sign-in, for an adapter that shows its runtime's link and asks for
// its code itself.
type Screen interface {
	// Link shows the link the owner opens, after what the owner does with it.
	Link(prompt, link string) error
	// Code asks the question until the answer is not empty, and returns it without the spaces around it.
	Code(ctx context.Context, question string) (string, error)
	// Wait runs run while it shows the title, then shows the line run returned.
	Wait(ctx context.Context, title string, run func(ctx context.Context) (string, error)) error
}
```

It names nothing of a runtime (`A-11`). The adapter `antigravity` ignores it; `native` asks its key as it does today.

### D-2. The screen: `screen.SignIn`

`internal/install/screen` gets `SignIn`, the interface `Pairing` and the method `Code`, and `ForSignIn(in, out
*os.File) SignIn`: the styled screen when `in` and `out` are terminals, the plain one otherwise (as `ForPairing`).
`screen.SignIn` satisfies `engine.Screen` without importing it.

- Styled `Code`: one `huh` input field with the question as its title, as `Ask` draws it; an empty answer keeps the
  field with `The code is empty.` under it; Ctrl-C returns `screen.ErrInterrupted`.
- Plain `Code`: prints `<question>: ` and reads a line, until one is not empty.
- `Link` and `Wait` are those of the pairing. The QR rule of `installer-links` is kept and its constant renamed from
  `pairingRows` to `linkRows`: the five rows besides the code are, for the pairing, the prompt, the link, the hint, the
  empty line and the wait's line, and, for a sign-in, the prompt, the link, the hint, the field's title and the field.

### D-3. The adapter runs the CLI unseen

`claude.Login`:

1. As today, fails with `the Claude sign-in needs a terminal` when `stdio.In` is not a terminal, and takes that
   terminal's size (`pty.GetsizeFull`).
2. Starts `<CLI> setup-token` with the adapter's environment on a new pseudo-terminal of that size
   (`pty.StartWithSize`). Nothing of the owner's terminal is passed to it, and nothing it writes is passed to the
   owner.
3. One goroutine copies what the CLI writes into a record of the sign-in: the bytes as written and the screen they draw
   (`midterm.Terminal` of the same size), under a mutex. Each write signals a channel of capacity one; the end of the
   output (`EIO` once the CLI has exited) closes another. Every wait below is a wait for a condition on that record,
   checked on each signal: no timer, no poll.
4. Waits for the first OSC 8 hyperlink with a target in the bytes: the regular expression
   `ESC ] 8 ; <params> ; <target> (BEL | ESC \)`. Its target is the link. An output that ends first fails with
   `the Claude CLI showed no link` and the CLI's exit error.
5. Calls `Screen.Link("Open this link to sign in to Claude", link)` and `Screen.Code(ctx, "Paste the code from the
   page")`, and writes the code and a carriage return to the pseudo-terminal in one write.
6. Calls `Screen.Wait(ctx, "Signing in to Claude", …)`, which waits until the output ends or the screen holds a row with
   `OAuth error: `. On the row, it fails with `the Claude CLI refused the code: <text>`: the text after
   `OAuth error: ` and the rows under it up to the first empty row, trimmed and joined by spaces; D-3.7 stops the CLI. On the end, it waits for the CLI's exit, reads the token off the screen as
   `printedToken` does today, checks it by one step and keeps it, and returns `Signed in to Claude`.
7. On any return the CLI is killed if it still runs, the pseudo-terminal is closed and the copy has ended.

`Setup.Link` of the adapter is no longer set.

### D-4. Interrupts

`cmd/duq` `Login` gives the adapter `screen.ForSignIn(os.Stdin, os.Stdout)` and returns the interrupted error (exit
status 130) for `screen.ErrInterrupted` as it does for `engine.ErrInterrupted`. Ctrl-C in the field is a key of the
form; during the wait it ends the run's context, so the wait returns and D-3.7 stops the CLI.

### D-5. `installer-links`

Its two scenarios of the Claude CLI's link and its tasks 4.5 and 4.6 are removed: the CLI no longer draws a link on
the owner's terminal. Its requirement stays true for the engines whose CLI draws its sign-in, `antigravity`.

## Alternatives (not taken)

- **Keep the CLI's screen and fix it from outside** (rewrite its output as it passes): a filter over a vendor's
  drawing, which the owner's terminal would still have to honour, and which a version of the CLI breaks.
- **Read the link off the screen**: needs joining the rows the CLI cut it into, which depends on the width. The OSC 8
  target is whole at any width.
- **Drive the CLI's retry** after a refused code (Enter, wait for the link again, ask again): more states for a rare
  mistake; running the install command again costs one question.

## Testing

- `internal/engine/claude`, unit tests on recorded bytes of the real CLI 2.1.351 (not a program that imitates it):
  the link is the target of the first OSC 8 sequence, whole when the CLI broke its text over two rows, with either
  terminator; the refusal's text is read off the screen of the recorded refusal; no refusal is read off the screen
  with the link.
- `internal/install/screen`, on a pseudo-terminal: the styled `Code` returns the typed code, keeps the field with
  `The code is empty.` for an empty answer, and returns `ErrInterrupted` on Ctrl-C; the plain `Code` asks again after
  an empty line; the styled sign-in shows the prompt, the link as one hyperlink, the hint and the field.
- `internal/install`: the hint test over the registry stays; it now expects the hint only for `antigravity`, from the
  adapters' `Setup.Link`, without naming an adapter.
- With the real CLI on the development machine, on tmux: `duq login` with the engine `claude` shows Duq's screen and
  not the CLI's, and a made-up code ends it with the CLI's refusal.
- The owner's terminal, a real code, the QR code and Ctrl-C are verified on the production installation.

## Risks / Trade-offs

- A CLI that stops writing its link as OSC 8 makes `duq login` fail with `the Claude CLI showed no link`, at once and
  named; the recorded tests show the expected bytes.
- A CLI that words its refusal differently leaves the wait turning until Ctrl-C.
- The QR code of a sign-in link opens the page on the phone; the code it gives must then be typed on the terminal.
  The link itself is the main path.

## Why

The owner ran the install command with the engine `claude` from the terminal panel of a desktop application over SSH
and reported, twice, that the sign-in link of the Claude Code CLI is neither opened by a click nor easy to copy. The
change `installer-links` put a hint line above the CLI's sign-in and left the CLI's own screen as it is; the link the
owner looks at is still the CLI's.

What the CLI writes on its terminal was recorded raw from `claude setup-token`, versions 2.1.335 and 2.1.351, on a
pseudo-terminal with the adapter's environment (the design's Context holds the bytes):

- It turns on no mouse reporting (`ESC[?1000h`, `?1002h`, `?1003h`, `?1006h`) and no alternate screen (`?1049h`). It
  turns on focus reports (`?1004h`), bracketed paste (`?2004h`) and colour-scheme reports (`?2031h`), and asks the
  terminal for its background colour, its device attributes, its version and its keyboard protocol. A click and a
  drag reach the terminal, not the CLI.
- It writes the link as an OSC 8 hyperlink with an `id` whose target and text are the same whole link, dim grey.
- On a terminal narrower than the link it breaks the link itself: the first part, a carriage return and a line feed,
  then the rest on the next row, each part in its own OSC 8 sequence. The terminal holds two lines, not one wrapped
  line: its URL detection sees two pieces, and a selection copies the link with a line break in it.
- `c` sends the link with OSC 52 (`ESC]52;c;<base64 of the link>BEL`) and nothing else; a terminal without OSC 52
  copies nothing, and the CLI then says to select the URL by hand.
- It redraws its frame by moving the cursor up and rewriting the rows.

So the link depends on how the owner's terminal treats a vendor's drawing: OSC 8, OSC 52, and a link the CLI has cut
into rows. The installer already draws a link that holds in any terminal: the pairing link of `installer-links`, a
hyperlink on a line of its own that the terminal wraps, with the hint and a QR code.

## What Changes

- `duq login` with the engine `claude` runs `claude setup-token` on a pseudo-terminal of its own that the owner does
  not see. It takes the link from the OSC 8 hyperlink the CLI writes there and shows it on Duq's own screen: the line
  `Open this link to sign in to Claude:`, the whole link on a line of its own as a terminal hyperlink, the hint line of
  `installer-links`, and a QR code of the link where the terminal has room for it, by the rule of the pairing's code.
- Under the link the screen asks `Paste the code from the page`. The adapter types the code into the CLI. An empty
  answer is asked again with `The code is empty.` under the field, because the CLI ignores an empty line.
- While the CLI exchanges the code and the adapter checks the token, the screen shows the duck beside
  `Signing in to Claude`, then `✓ Signed in to Claude`.
- A code the CLI refuses ends `duq login` with `the Claude CLI refused the code: <the CLI's text>`; the owner runs the
  install command again.
- Ctrl-C in the field or during the wait ends `duq login` as interrupted (exit status 130) and stops the CLI.
- Without a terminal on its output, `duq login` prints `Open this link to sign in to Claude: <link>` and asks
  `Paste the code from the page: ` as plain lines.
- The CLI's own screen is not shown: neither its banner, nor its link, nor its `c to copy`, nor its field.
- The adapter `claude` no longer declares `Setup.Link`: the hint is part of its link on Duq's screen, so the installer
  does not print it above the sign-in. The Antigravity adapter is unchanged: its CLI keeps drawing its own sign-in.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `engine-claude`: the sign-in shows the CLI's link and asks for the code on Duq's own screen; a refused code is
  named.
- `install`: the change `installer-links`, not archived yet, loses its two scenarios of the Claude CLI's link, which
  this change replaces; its requirement holds for the engines whose CLI still draws its sign-in.

## Impact

- `internal/engine`: `Stdio` gets the field `Screen` of a new port interface `Screen` (`Link`, `Code`, `Wait`): Duq's
  own screen of a sign-in. Only the adapter `claude` uses it.
- `internal/engine/claude`: `Login` runs the CLI on its own pseudo-terminal without passing its output on, reads the
  link and the outcome from it, and types the code; `Setup.Link` is no longer set.
- `internal/install/screen`: a new interface `SignIn` (`Pairing` and `Code`) with `ForSignIn`; the styled and the
  plain screens implement `Code`.
- `cmd/duq`: `duq login` gives the sign-in the screen of `screen.ForSignIn` and treats its Ctrl-C as an interrupt.
- `openspec/changes/installer-links`: the Claude scenarios and their tasks 4.5 and 4.6 are removed.
- Libraries: none new. `github.com/creack/pty` and `github.com/vito/midterm` (already used by the adapter), the
  standard `regexp`, `sync` and `os/exec`; the screen's `charm.land/huh/v2`, `charm.land/bubbletea/v2` and
  `github.com/boombuler/barcode` as they are.
- Stored: nothing new. The token stays where it is kept today, in the table `credentials`.
- Deliberately absent:
  - A second try of a refused code inside one run: the CLI then waits for Enter to start over, a state the adapter
    would have to drive; the install command is run again instead.
  - A timeout of the sign-in: the owner ends it with Ctrl-C.
  - Showing the CLI's screen next to Duq's, its `c to copy`, or answering the CLI's queries of the terminal.
  - Reading the link off the screen the CLI draws: the hyperlink's target is the whole link whatever the width.
  - Masking the code: it is used once.
  - A change of the Antigravity sign-in.

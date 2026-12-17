## Why

The owner runs the install command over SSH in the terminal panel of the Claude desktop application on Linux and has
reported three times that a link the installer shows (the pairing link, the Claude sign-in link) is neither opened by
a click nor convenient to copy. The changes `installer-links` and `claude-signin-link` print the link on a line of its
own as an OSC 8 hyperlink with the hint `Open the link with Ctrl+click (Cmd+click on macOS) where supported, or copy
it.` Both guessed what the panel does. This change starts from what the panel's code does; the design's Context holds
the evidence, read from the application's own bundle:

- The panel is xterm.js. It turns a visible `http(s)://` URL into a link with its own link provider, and opens it on a
  click with no confirmation. A click with Ctrl (Cmd on macOS), Shift or Alt opens it in the system browser; a plain
  click opens a link outside claude.ai and anthropic.com in the application's built-in browser pane.
- An OSC 8 hyperlink there takes a further step: the click shows a confirmation dialog `Open link?` with the host, and
  the link opens only after the owner confirms.
- The panel does not handle OSC 52: a program cannot put text on its clipboard.
- The panel copies a selection with Ctrl+Shift+C (Cmd+C on macOS); copying on selection is a setting that is off by
  default. A triple-click selects a whole line, wrapped rows included.

So the panel opens a plain URL directly and an OSC 8 hyperlink only through a dialog, and copying is a selection and a
key. Every terminal the installer meets (GNOME Terminal, kitty, iTerm2, Windows Terminal, VS Code, the panel) detects a
visible URL on its own and opens it with Ctrl+click (Cmd+click on macOS), and selects a line with a triple-click.

## What Changes

- The styled screen prints a link as plain text in the accent colour, alone on its line, with no OSC 8 sequence: the
  pairing link of `duq pair` and the Claude sign-in link of `duq login`.
- The hint becomes two dim lines that say exactly what works in the owner's terminal and in the common ones:
  `Open the link: Ctrl+click it (Cmd+click on macOS).` and
  `Copy the link: triple-click it, then press Ctrl+Shift+C (Cmd+C on macOS).` The same two lines precede the sign-in
  dialogue of an engine whose CLI draws its own link.
- The QR code is drawn where the terminal has room for it and the six other rows of the link (the prompt, the link,
  the two hint lines, and two rows of what follows), one more than before.
- The plain screen (no terminal) is unchanged: `<prompt>: <link>` on one line and no hint.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `owner-identity`: the styled pairing shows the link as plain text with the two hint lines; the QR code's room counts
  six rows.
- `install`: the hint before an engine's own sign-in is the two lines.
- `engine-claude`: the Claude sign-in link is plain text with the two hint lines.

## What is stored

Nothing. No table, no file, no setting.

## What is deliberately absent

- No OSC 8 hyperlink: in the owner's terminal it adds a confirmation dialog, and every terminal above detects the
  visible URL without it.
- No OSC 52 copy key: the owner's terminal ignores OSC 52, so a key that sends it would promise a copy that does not
  happen.
- No detection of the terminal by environment variables: one rendering holds in every terminal above.
- No change to the links an engine's CLI draws itself (the Antigravity CLI); only the hint before them changes.

## Impact

- `internal/install/screen`: `styled.Link`, the hint, `linkRows`, and their tests.
- `openspec/changes/link-open-copy`; archived after `installer-links` and `claude-signin-link`, whose requirements it
  modifies.

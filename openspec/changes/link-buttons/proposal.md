## Why

The owner wants, in the terminal, a button that copies a link and a link that opens by a click, the same for every
link the installer shows: the engines' sign-in links and the pairing link, all drawn by the one `Link` of
`internal/install/screen`. The link never opens by itself.

Checked by hand in GNOME Terminal 3.52 (VTE 0.76) with real clicks: text wrapped in an OSC 8 hyperlink opens its URL on
Ctrl+click, and a right-click on it offers `Open Hyperlink` and `Copy Hyperlink Address`, which puts the whole URL on the
clipboard. GNOME Terminal does not execute OSC 52, so a program cannot put text on its clipboard.

## What Changes

- The styled `Link` shows, under `<prompt>:`, a row of two buttons `[ Open ]` and `[ Copy link ]` in the accent
  background, each an OSC 8 hyperlink to the link; then the whole link on one logical line, itself an OSC 8 hyperlink
  and still plain text a selection takes; then the dim line `Ctrl+click opens the link · right-click copies it`; then
  the QR code as before.
- Every hyperlink cell of one link carries the one parameter `id=duq-link`, so that the link's rows the terminal wraps
  are one link.
- The two hint lines `Open the link: …` and `Copy the link: …` are removed.
- A terminal whose colour profile strips every escape sequence (`TERM=dumb`) shows the prompt and the link only: no
  buttons and no hint, which there would name what does not work.
- The plain screen (no terminal) is unchanged: `<prompt>: <link>` on one line, no escape sequence.

## What is stored

Nothing.

## What is deliberately absent

- No OSC 52: GNOME Terminal and the desktop application's terminal panel do not execute it.
- No mouse tracking mode: it takes the click away from the terminal, so the hyperlink's click and the native selection
  stop working.
- No opening of the link by Duq: a link opens only by the owner's click.
- No detection of the terminal by environment variables.
- No new dependency: the sequence is written by Duq around the styled text, outside lipgloss.

## Impact

- `internal/install/screen`: `styled.Link`, the hint constant; its tests.
- Spec: `signin-terminal` (the requirement of the one `Link`), the new capability `link-buttons`.
- `docs/capabilities.md`: the row of `link-buttons`.

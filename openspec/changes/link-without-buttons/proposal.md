## Why

The owner saw the pairing link of `link-buttons` on a real terminal and decided that the buttons `[ Open ]` and
`[ Copy link ]` are not needed. The link itself already does both: it is an OSC 8 hyperlink, so Ctrl+click opens it and
its right-click menu copies its address, and it is plain text a selection takes.

## What Changes

- The styled `Link` shows, under `<prompt>:`, the whole link on one logical line, an OSC 8 hyperlink with the parameter
  `id=duq-link` and plain text a selection takes; then the dim hint `Ctrl+click opens the link · right-click copies it`,
  which stays true of the link alone; then the QR code as before.
- The row of the two buttons is removed, and with it two of the three hyperlinks of a link.
- `TERM=dumb` and the plain screen are unchanged.

## What is stored

Nothing.

## What is deliberately absent

- No button of any kind, and no other row in place of the buttons.
- No change of the hint, the hyperlink sequence, its `id`, the QR code or its rule of fitting.

## Capabilities

### Modified Capabilities

- `link-buttons`: the requirement of the buttons becomes the requirement of the link and its hint; its scenarios name
  one hyperlink and no buttons.
- `signin-terminal`: the one `Link` draws no row of buttons; the link is on the row under the prompt.

## Order of archiving

The requirements this change modifies are last stated by the unarchived change `signin-native-screens`, which modifies
those of `link-buttons` and `signin-terminal`. This change is archived after them.

## Impact

- `internal/install/screen`: `styled.Link`, the button constants and `linkRows`; their tests.
- `docs/capabilities.md`: the row of `link-without-buttons`.

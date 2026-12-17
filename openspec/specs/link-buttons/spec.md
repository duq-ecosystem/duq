# link-buttons Specification

## Purpose

TBD - created by archiving change link-buttons. Update Purpose after archive.

## Requirements

### Requirement: A link has an Open and a Copy link button
On a terminal, every link the installer shows SHALL be drawn under `<prompt>:` as: one row of the two buttons
`[ Open ]` and `[ Copy link ]` in the accent background, each an OSC 8 hyperlink to the link; the whole link on one
logical line, an OSC 8 hyperlink to the link and plain text a selection takes; the dim line
`Ctrl+click opens the link · right-click copies it`; then the QR code. The only such link is the pairing's: an engine's
sign-in link is its CLI's own.

#### Scenario: Pipeline: The buttons, the link and the hint are hyperlinks to the exact link
- **GIVEN** the styled pairing on a terminal of 100 × 30
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the screen shows the prompt, `[ Open ]  [ Copy link ]`, the link and the hint on rows of their own in that
  order, and the output holds three hyperlinks, each opened with `id=duq-link` and that exact link and closed, the
  third around exactly the link

#### Scenario: The owner opens and copies the pairing link in GNOME Terminal
- **GIVEN** the install command run over SSH in GNOME Terminal, with no owner paired
- **WHEN** the owner Ctrl+clicks `[ Open ]`, then right-clicks `[ Copy link ]`, chooses `Copy Hyperlink Address` and
  pastes into the browser
- **THEN** Telegram opens the bot, the pasted text is the whole link, and the installer still waits with
  `Waiting for you in Telegram`

### Requirement: The hyperlinks of a link are one link opened only by a click
Every hyperlink of one link SHALL carry the parameter `id=duq-link` and end with ST, so that the rows the terminal wraps
are one link. The link SHALL open only by the owner's click, and no OSC 52 sequence and no mouse tracking mode SHALL be
written. Without colours the hyperlinks SHALL stay.

#### Scenario: Pipeline: Without colours the buttons stay hyperlinks
- **GIVEN** the styled pairing with `NO_COLOR=1`
- **WHEN** the link is shown
- **THEN** the output holds the buttons, the link, the hint and the three hyperlinks, and no colour and no QR code

### Requirement: A link without hyperlinks is shown alone
Where the terminal keeps no escape sequence (`TERM=dumb`), the prompt and the link SHALL be shown alone, without the
buttons and the hint. Without a terminal, `<prompt>: <link>` SHALL be one line with no escape sequence.

#### Scenario: Pipeline: A dumb terminal shows the link alone
- **GIVEN** the styled pairing with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output is the prompt and the link, with no escape sequence, no button, no hint and no QR code

#### Scenario: Pipeline: The plain link is one line
- **GIVEN** the plain screen
- **WHEN** the link is shown
- **THEN** it prints `<prompt>: <link>` and a line end, with no escape sequence

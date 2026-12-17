## MODIFIED Requirements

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

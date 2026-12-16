## MODIFIED Requirements

### Requirement: The pairing on a terminal is styled
On a terminal `duq pair` SHALL show `Open this link in Telegram:` with the link on a line of its own as a terminal
hyperlink (OSC 8) whose target is the link, the dim line `Open the link with Ctrl+click (Cmd+click on macOS) where
supported, or copy it.` under it, a QR code of the link under the hint where the terminal has room for it, an
animated duck with `Waiting for you in Telegram` while it waits, and `✓ Owner: <name>` once paired; Ctrl-C there SHALL
end it as an interrupt does.

#### Scenario: Pipeline: The pairing on a terminal shows the link, the duck and the owner
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown and the wait ends with `Owner: Ann`
- **THEN** the screen shows `Open this link in Telegram:`, the link, the hint line and a duck with
  `Waiting for you in Telegram` while it waits, and `✓ Owner: Ann` in place of the duck's line once it ended

#### Scenario: Pipeline: The pairing link is one terminal hyperlink
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output holds `ESC]8;;https://t.me/duq_bot?start=ABCDEFGH BEL`, the link, and `ESC]8;; BEL` (written
  without the spaces), and the hint line follows on a row of its own

#### Scenario: Pipeline: Without colours the pairing link stays a hyperlink
- **GIVEN** the styled screen on a terminal with `NO_COLOR` set
- **WHEN** the link is shown
- **THEN** the output holds the hyperlink sequence around the link, no colour sequence and no QR code

#### Scenario: Pipeline: A dumb terminal gets the pairing link as text
- **GIVEN** the styled screen on a terminal with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output holds the link and the hint line, no escape sequence and no QR code

#### Scenario: The owner opens the bot by the QR code
- **GIVEN** the install command run over SSH from GNOME Terminal of 80 columns and 24 rows on the owner's desktop,
  without an owner paired
- **WHEN** the owner points the phone's camera at the QR code under the hint and opens what it reads
- **THEN** Telegram on the phone opens the bot with the start code, and following it pairs the owner

#### Scenario: The owner opens the pairing link with Ctrl+click
- **GIVEN** the install command run over SSH from GNOME Terminal on the owner's desktop, without an owner paired
- **WHEN** the owner Ctrl+clicks the link under `Open this link in Telegram:`
- **THEN** the browser opens the bot's page with the start code, and following it pairs the owner

#### Scenario: The owner copies the pairing link from the right-click menu
- **GIVEN** the install command run over SSH from GNOME Terminal on the owner's desktop, showing the pairing link
- **WHEN** the owner right-clicks the link and chooses Copy Link, and pastes it into the browser's address bar
- **THEN** the pasted text is exactly the link, on one line, and opening it shows the bot's page with the start code

#### Scenario: A terminal without hyperlinks shows the pairing link whole
- **GIVEN** the install command run over SSH inside tmux without the `hyperlinks` terminal feature, without an owner
  paired
- **WHEN** the pairing link is shown
- **THEN** the screen shows the whole link as text on its own row, with no stray characters around it

## ADDED Requirements

### Requirement: The styled pairing shows a QR code of the link
On a terminal that shows colours, the styled pairing SHALL draw under the hint line a QR code of the pairing link, of
error correction level L with a quiet zone of 2 modules, in half-block characters (`▀`, `▄`, `█` and the space; two
rows of modules to a row of the terminal, one module to a column), dark modules in the ANSI 256 colour 16 on light
modules in 231. Where the terminal shows no colours, and in the plain pairing, there SHALL be no QR code.

#### Scenario: Pipeline: The QR code under the hint is the pairing link
- **GIVEN** the styled screen on a colour terminal of 100 columns and 30 rows
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the rows under the hint line, read as modules from their half-block characters, are the QR code of level L
  of the link with a quiet zone of 2 modules, and the empty line and the wait follow them

### Requirement: The QR code is drawn only where it fits
The styled pairing SHALL draw the QR code only when the terminal has at least as many columns as the code with its
quiet zone has modules, and at least as many rows as the code takes plus 5 (the prompt, the link, the hint, the empty
line and the wait's line); otherwise it SHALL show the pairing without a QR code.

#### Scenario: Pipeline: A terminal exactly as large as the QR code needs shows it
- **GIVEN** the styled screen on a colour terminal exactly as wide as the code with its quiet zone and exactly as
  high as its rows plus 5
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the QR code is drawn

#### Scenario: Pipeline: A terminal too narrow or too short shows no QR code
- **GIVEN** the styled screen on a colour terminal one column narrower, and on one one row shorter, than the code
  needs
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the screen shows the prompt, the link and the hint, and no half-block character

### Requirement: Without a terminal the pairing prints the link as text
When its standard input or its standard output is not a terminal, `duq pair` SHALL print
`Open this link in Telegram: <link>` as one line without any escape sequence, and no hint line.

#### Scenario: Pipeline: The plain pairing prints the link as one line
- **GIVEN** the plain pairing
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output is `Open this link in Telegram: https://t.me/duq_bot?start=ABCDEFGH` and a line end, with no
  escape sequence

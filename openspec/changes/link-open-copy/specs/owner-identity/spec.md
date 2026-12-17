## MODIFIED Requirements

### Requirement: The pairing on a terminal is styled
On a terminal `duq pair` SHALL show `Open this link in Telegram:`, the link under it as plain text in the accent
colour alone on its line with no terminal hyperlink sequence, the two dim hint lines under the link, a QR code of the
link under them where the terminal has room for it, an animated duck with `Waiting for you in Telegram` while it waits,
and `✓ Owner: <name>` once paired; Ctrl-C there SHALL end it as an interrupt does.

#### Scenario: Pipeline: The pairing on a terminal shows the link, the duck and the owner
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown and the wait ends with `Owner: Ann`
- **THEN** the screen shows `Open this link in Telegram:`, the link, the two hint lines and a duck with
  `Waiting for you in Telegram` while it waits, and `✓ Owner: Ann` in place of the duck's line once it ended

#### Scenario: Pipeline: The pairing link is plain text on a row of its own
- **GIVEN** the styled screen on a terminal
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the output holds no `ESC]8;` sequence, the row under the prompt is exactly the link, and the next two rows
  are `Open the link: Ctrl+click it (Cmd+click on macOS).` and
  `Copy the link: triple-click it, then press Ctrl+Shift+C (Cmd+C on macOS).`

#### Scenario: Pipeline: Without colours the pairing link is plain text
- **GIVEN** the styled screen on a terminal with `NO_COLOR` set
- **WHEN** the link is shown
- **THEN** the output holds the link and the two hint lines, no `ESC]8;` sequence, no colour sequence and no QR code

#### Scenario: Pipeline: A dumb terminal gets the pairing link as text
- **GIVEN** the styled screen on a terminal with `TERM=dumb`
- **WHEN** the link is shown
- **THEN** the output holds the link and the two hint lines, no escape sequence and no QR code

#### Scenario: The owner opens the bot by the QR code
- **GIVEN** the install command run over SSH from the owner's terminal of at least 80 columns and 24 rows, without an
  owner paired
- **WHEN** the owner points the phone's camera at the QR code under the hint and opens what it reads
- **THEN** Telegram on the phone opens the bot with the start code, and following it pairs the owner

#### Scenario: The owner opens the pairing link with Ctrl+click in the Claude desktop terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, without
  an owner paired
- **WHEN** the owner Ctrl+clicks the link under `Open this link in Telegram:`
- **THEN** the system browser opens the bot's page with the start code without a confirmation dialog, and following it
  pairs the owner

#### Scenario: The owner copies the pairing link in the Claude desktop terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, showing
  the pairing link
- **WHEN** the owner triple-clicks the link, presses Ctrl+Shift+C and pastes into the browser's address bar
- **THEN** the pasted text is exactly the link, and opening it shows the bot's page with the start code

### Requirement: The QR code is drawn only where it fits
The styled pairing SHALL draw the QR code only when the terminal has at least as many columns as the code with its
quiet zone has modules, and at least as many rows as the code takes plus 6 (the prompt, the link, the two hint lines,
the empty line and the wait's line); otherwise it SHALL show the pairing without a QR code.

#### Scenario: Pipeline: A terminal exactly as large as the QR code needs shows it
- **GIVEN** the styled screen on a colour terminal exactly as wide as the code with its quiet zone and exactly as
  high as its rows plus 6
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the QR code is drawn

#### Scenario: Pipeline: A terminal too narrow or too short shows no QR code
- **GIVEN** the styled screen on a colour terminal one column narrower, and on one one row shorter, than the code
  needs
- **WHEN** the link `https://t.me/duq_bot?start=ABCDEFGH` is shown
- **THEN** the screen shows the prompt, the link and the two hint lines, and no half-block character

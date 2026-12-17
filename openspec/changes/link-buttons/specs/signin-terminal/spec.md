## MODIFIED Requirements

### Requirement: Every link is drawn by one function of the screen
The sign-in of every engine and the pairing SHALL show a link through the one `Link` of the screen: `<prompt>:`, the
row of buttons of `link-buttons`, the whole link on the next row as one run of characters that the terminal wraps
itself, the hint line of `link-buttons`, and the QR code by the pairing's rule. The link's rows SHALL NOT be written
again while the owner uses it, and no mouse tracking mode or alternate screen SHALL be turned on.

#### Scenario: Pipeline: The link is one line the terminal wraps at 40, 80 and 120 columns
- **GIVEN** the pairing's link, the Claude CLI's link and a Google authorization link, on terminals of 40, 80 and 120
  columns
- **WHEN** each is shown by the sign-in, then its field, and by the pairing, then its wait, while focus leaves and
  returns
- **THEN** the output without its hyperlink sequences holds the link once as one run of characters, every hyperlink
  sequence carries the exact link, the rows under the buttons joined are the link and are the same after the wait, and
  no sequence turns on a mouse tracking mode or the alternate screen

#### Scenario: The owner copies the link from the terminal panel of the desktop application
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application, with the engine
  `claude` signed out
- **WHEN** the owner triple-clicks the link, presses Ctrl+Shift+C and pastes into the browser
- **THEN** the pasted text is the whole link and the installer still waits in the code field

## MODIFIED Requirements

### Requirement: The Claude sign-in link is drawn by Duq
On a terminal, `duq login` with the engine `claude` SHALL show `Open this link to sign in to Claude:`, the whole
link of the CLI under it as plain text in the accent colour alone on its line with no terminal hyperlink sequence, the
two dim hint lines of the pairing, and a QR code of the link by the rule of the pairing's QR code. Nothing the CLI
draws SHALL reach the terminal, and the installer SHALL NOT print the hint lines above this sign-in.

#### Scenario: Pipeline: The styled sign-in shows the link, the hint and the code field
- **GIVEN** the styled sign-in screen on a terminal of 100 × 30
- **WHEN** it shows a link and asks for the code
- **THEN** the output holds no `ESC]8;` sequence, and the screen shows the prompt, the link alone, the two hint lines
  and the question on rows of their own in that order, and the typed code is returned

#### Scenario: Pipeline: The link is the CLI's whole hyperlink target
- **GIVEN** the bytes the Claude CLI 2.1.351 writes on a terminal narrower than its link
- **WHEN** the adapter reads the link from them
- **THEN** the link is the whole target of the CLI's hyperlink, not the part on the first row

#### Scenario: The owner opens the Claude sign-in link from the installer
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, with the
  engine `claude` signed out
- **WHEN** the sign-in step comes and the owner Ctrl+clicks the link
- **THEN** the terminal shows Duq's lines and field and none of the CLI's screen, the system browser opens the
  claude.ai authorization page without a confirmation dialog, and the code it gives, pasted into the field, ends the
  install with `Duq is installed.`

#### Scenario: The owner copies the Claude sign-in link on a narrow terminal
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux,
  narrower than the link, with the engine `claude` signed out
- **WHEN** the owner triple-clicks the link, presses Ctrl+Shift+C and pastes into the browser
- **THEN** the pasted text is the whole link on one line, and the browser opens the claude.ai authorization page

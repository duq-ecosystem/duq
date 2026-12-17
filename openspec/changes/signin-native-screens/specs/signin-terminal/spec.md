## MODIFIED Requirements

### Requirement: The engine is signed in on the installer's terminal
`duq login` SHALL run the sign-in of the configured engine on its terminal: for an engine whose runtime has a sign-in
of its own (`claude`, `antigravity`), that sign-in on the runtime's own screen, as `A runtime's own sign-in runs on its
own screen` of `signin-native-screens` says; for the engine `native`, its key question through Duq's screen of a
sign-in. A refused key SHALL be followed by a new attempt, as `A refused attempt is shown and a new one starts` of
`signin-retry` says; any other failure SHALL end it with the status 1 and `duq: <error>`; Ctrl-C at Duq's question
SHALL end it with the status 130 and `duq: interrupted`. The core SHALL NOT sign its engine in.

#### Scenario: A refused key ends the install command
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the owner types a key the provider refuses into the field `API key of the model provider`
- **THEN** the terminal shows `✗ the provider refused this key` and the field again, and the install command goes on
  once a key the provider accepts is typed

### Requirement: Every link is drawn by one function of the screen
The pairing SHALL show its link through the one `Link` of the screen: `<prompt>:`, the row of buttons of
`link-buttons`, the whole link on the next row as one run of characters that the terminal wraps itself, the hint line
of `link-buttons`, and the QR code by the pairing's rule. The link's rows SHALL NOT be written again while the owner
uses it, and no mouse tracking mode or alternate screen SHALL be turned on. The sign-in screen SHALL show no link.

#### Scenario: Pipeline: The link is one line the terminal wraps at 40, 80 and 120 columns
- **GIVEN** links of the forms of the pairing's link, of a short authorization link and of a long one, on terminals of
  40, 80 and 120 columns
- **WHEN** each is shown by the pairing, then its wait, while focus leaves and returns
- **THEN** the output without its hyperlink sequences holds the link once as one run of characters, every hyperlink
  sequence carries the exact link, the rows under the buttons joined are the link and are the same after the wait, and
  no sequence turns on a mouse tracking mode or the alternate screen

## REMOVED Requirements

### Requirement: The Antigravity sign-in reads its CLI's screen inside its adapter
**Reason**: The owner's decision: the Antigravity sign-in runs on the CLI's own screen; Duq reads nothing off it, types
nothing into it, and has no time limit for it.
**Migration**: `The Antigravity sign-in is decided by the CLI's status` of `signin-native-screens`.

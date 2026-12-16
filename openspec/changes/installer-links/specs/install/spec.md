## ADDED Requirements

### Requirement: The installer says how to open a sign-in link
On a terminal, before the sign-in dialogue of a signed-out engine whose sign-in shows a link, the installer SHALL show
the dim line `Open the link with Ctrl+click (Cmd+click on macOS) where supported, or copy it.` on a line of its own.
It SHALL NOT show it for an engine whose sign-in shows no link, for a signed-in engine, or without a terminal. The
link the engine's CLI draws SHALL reach the terminal as the CLI wrote it.

#### Scenario: Pipeline: The hint precedes the sign-in of an engine with a link
- **GIVEN** each registered engine adapter
- **WHEN** the installer prepares its sign-in on a screen
- **THEN** the screen is asked for the hint line exactly for the adapters whose sign-in shows a link

#### Scenario: Pipeline: The styled hint is a line and the plain hint is nothing
- **GIVEN** the styled screen on a terminal and the plain screen
- **WHEN** each is asked for the hint line
- **THEN** the styled screen shows the hint on a row of its own, and the plain screen writes nothing

#### Scenario: The owner opens the Antigravity sign-in link
- **GIVEN** the install command run over SSH from GNOME Terminal on the owner's desktop, with the engine
  `antigravity` signed out
- **WHEN** the hint line is shown above the CLI's sign-in and the owner Ctrl+clicks the CLI's link
- **THEN** the browser opens the Google sign-in page of the link

#### Scenario: No hint for a sign-in without a link
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the installer asks `API key of the model provider:`
- **THEN** no hint line is shown

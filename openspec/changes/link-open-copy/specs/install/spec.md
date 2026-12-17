## MODIFIED Requirements

### Requirement: The installer says how to open a sign-in link
On a terminal, before the sign-in dialogue of a signed-out engine whose CLI draws its own sign-in link, the installer
SHALL show the dim lines `Open the link: Ctrl+click it (Cmd+click on macOS).` and
`Copy the link: triple-click it, then press Ctrl+Shift+C (Cmd+C on macOS).`, each on a line of its own. It SHALL NOT
show them for an engine whose sign-in shows no link, for an engine whose sign-in link Duq draws, for a signed-in
engine, or without a terminal. The link the engine's CLI draws SHALL reach the terminal as the CLI wrote it.

#### Scenario: Pipeline: The hint precedes the sign-in of an engine with a link
- **GIVEN** each registered engine adapter
- **WHEN** the installer prepares its sign-in on a screen
- **THEN** the screen is asked for the hint lines exactly for the adapters whose CLI draws its own sign-in link

#### Scenario: Pipeline: The styled hint is two lines and the plain hint is nothing
- **GIVEN** the styled screen on a terminal and the plain screen
- **WHEN** each is asked for the hint lines
- **THEN** the styled screen shows the two hint lines on rows of their own, and the plain screen writes nothing

#### Scenario: The owner opens the Antigravity sign-in link
- **GIVEN** the install command run over SSH in the terminal panel of the Claude desktop application on Linux, with the
  engine `antigravity` signed out
- **WHEN** the hint lines are shown above the CLI's sign-in and the owner Ctrl+clicks the CLI's link
- **THEN** the system browser opens the Google sign-in page of the link

#### Scenario: No hint for a sign-in without a link
- **GIVEN** the install command on a terminal with the engine `native` signed out
- **WHEN** the installer asks `API key of the model provider:`
- **THEN** no hint line is shown

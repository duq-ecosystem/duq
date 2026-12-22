## MODIFIED Requirements

### Requirement: A runtime's own sign-in runs on its own screen
`duq login` with an engine whose runtime has a sign-in of its own (`claude`, `antigravity`) SHALL run that sign-in
once on the owner's terminal, given as its standard streams, shown as the runtime draws it. Duq SHALL NOT read
anything off its screen, SHALL NOT draw a link or a field of the code for it, and SHALL NOT type into it.

#### Scenario: The owner signs the Claude engine in on the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `claude` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows the Claude CLI's own screen with its link and its field of the code, and no link or field
  of Duq's; the owner opens the CLI's link and enters the code into the CLI, which prints the token; then Duq's field
  `Token the Claude CLI printed above` follows under it, the owner pastes the token, and the command ends with
  `Duq is installed.`

#### Scenario: The owner signs the Antigravity engine in on the CLI's screen
- **GIVEN** the install command run over SSH on a terminal, with the engine `antigravity` signed out
- **WHEN** the sign-in step comes
- **THEN** the terminal shows the lines of `agy login --no-browser` with its link and its question of the code, and no
  link or field of Duq's; the owner opens the link, enters the code into the CLI, and the command ends with
  `Duq is installed.`

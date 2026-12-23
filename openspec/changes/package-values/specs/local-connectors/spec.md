## ADDED Requirements

### Requirement: A package is given the switch that starts its server

A named argument without a value SHALL be given to the program as its name alone when it is required and of the format
`boolean`, or when its name without its dashes consists of the words `mcp` and `stdio`, joined by dashes. Any other
argument without a value SHALL be left out, and a required one SHALL keep its package from being run.

#### Scenario: Duq connects a server whose package needs a switch
- **GIVEN** the production installation and a server of the registry whose package declares `--mcp` without a value
- **WHEN** the owner asks Duq to connect it and approves the card
- **THEN** Duq's message says that the server is connected, and names its tools

#### Scenario: Pipeline: The switches of a package are given
- **GIVEN** a package with the arguments `--mcp`, `--mcp-stdio`, the required `--start` of the format `boolean`, the
  optional `--verbose` of the format `boolean`, and the optional `--root`, all without a value
- **WHEN** it is connected
- **THEN** the arguments of the kept package are `--mcp`, `--mcp-stdio` and `--start`

## MODIFIED Requirements

### Requirement: The values a package asks for come from the owner past the model

A required variable of the package without a value SHALL be asked of the owner as the key of a server is, by `/key`,
kept in the secret `connector/<identity>` and given to the server's process. A variable the owner gave a value by its
name SHALL be given with that value, any other with a value with its own; the rest SHALL NOT be given. The value the
owner gave SHALL be neither in the journal nor in the table `connectors`.

#### Scenario: Pipeline: The variables of a process
- **GIVEN** a package with the required variable `A` without a value, `B` with the value `1`, and `C`, neither
  required nor valued, and the owner's value `k` kept for `A`
- **WHEN** a session with its server is opened
- **THEN** of the package's variables its process is given `A=k` and `B=1`

#### Scenario: Pipeline: The owner's values stand in place of the declared ones
- **GIVEN** the connected server of that package
- **WHEN** the owner sends `/key notes B 2` and `/key notes C c`
- **THEN** the next session gives its process `A=k`, `B=2` and `C=c`

#### Scenario: Pipeline: A package waits for every value it requires
- **GIVEN** a package with the required variables `A` and `B` without values
- **WHEN** it is connected, and the owner gives two values by `/key`
- **THEN** the owner is asked for `A`, then for `B`, no process is started before the second answer, and the last
  text says it is connected

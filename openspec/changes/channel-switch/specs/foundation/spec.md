## MODIFIED Requirements

### Requirement: The commands of duq are one table
Every command of `duq` SHALL be one row of one table: its name and a function of the context and the arguments
after the name. The exit status SHALL be 0 without an error, the code of an error that carries one (3 for a
`--status` that answers no; 2 for a `--status` that cannot tell, for `switch`, `switch-channel` and `deploy` given
wrong arguments; 130 for an interrupt, that of a `--status` included), and 1 otherwise; a `--status` that answers no
SHALL print nothing.

#### Scenario: Pipeline: A flag a command does not have is refused
- **WHEN** `duq pair --bogus` is called through the program's function
- **THEN** it returns 1 and standard error is `duq: flag provided but not defined: -bogus`

#### Scenario: Pipeline: A status that answers no ends with 3
- **GIVEN** an identity in memory without an owner
- **WHEN** `duq pair --status` is called through the program's function
- **THEN** it returns 3 and has written nothing to standard output or standard error

### Requirement: The programs and the installer share their names
`internal/programs` SHALL be the one place of what `duq`, `duq-node` and the installer that starts them agree on:
the names of the commands the installer and the node run (`credential`, `pair`, `login`, `node`, `install`,
`switch`, `switch-channel`), the flags `--status`, `--name` and `--env-file`, the exit statuses `StatusNo` (3) and
`StatusInterrupted` (130), and the paths `/health` and `/nodes/<name>`. It SHALL import nothing of this module, and
no other package SHALL write one of them as a literal.

#### Scenario: Pipeline: The installer asks a status the program answers
- **GIVEN** the image of the commit and an install directory without a kept credential, on the real Docker Compose
- **WHEN** `duq install` runs there without a terminal and with an empty standard input
- **THEN** it fails with `no answer to the question` of the channel's credential, and not with an error of a status
  command

## MODIFIED Requirements

### Requirement: The package deploy and the install script

The package `deploy` SHALL hold `compose.yaml` and `.env.example` embedded as `Compose` and `EnvExample` and the
rule of a line of `.env`, import the standard library only, and be imported only by `internal/install` and tests.
`scripts/install.sh` SHALL be one POSIX `sh` brace group closed by `}` on its last line, which checks root and
Docker, takes `duq` out of the image into a file beside its place, renames it to `<DUQ_DIR>/duq`, and runs
`<DUQ_DIR>/duq install` on the terminal.

#### Scenario: A partly downloaded install script does nothing
- **WHEN** the install command of `README.md` is cut off at any byte before the closing `}` of the script reaches
  `sh`
- **THEN** nothing is pulled, written or started on the machine

#### Scenario: The install command run again replaces the program whole
- **GIVEN** the production installation, whose `duq` is the inode `I`
- **WHEN** the install command of `README.md` is run again
- **THEN** `<DUQ_DIR>/duq` is another inode than `I`, the directory holds no other file than `compose.yaml`, `.env`,
  `duq` and `duq-node`, and the command ends with `Duq is installed.`

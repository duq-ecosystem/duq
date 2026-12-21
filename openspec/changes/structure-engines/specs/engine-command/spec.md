## ADDED Requirements

### Requirement: engine-command is built of these packages
The capability SHALL be built of `internal/command` (the port of a command of the core),
`internal/command/enginecommand` (the command `/engine`), the run of a command past the journal in `internal/agent`,
the choice buttons of `internal/channel`, the request `SwitchEngine` of `internal/nodes`, and `duq switch` of
`internal/install`, joined in `cmd/duq` alone. `enginecommand` SHALL import the standard library and
`internal/command` only, and only `cmd/duq` SHALL import it.

#### Scenario: Pipeline: The engine command imports its port alone
- **WHEN** a file of `internal/command/enginecommand` imports `internal/nodes`, `internal/channel` or
  `internal/engine/registry`
- **THEN** the linter fails the pipeline

### Requirement: The port command.Command
`command.Command` SHALL offer its `Name`, the name the owner calls it by without its slash, and `Run`, which answers
one `Call`. A `Call` carries its identifier (`<channel>:<message id>`), its words and its `Reply`; a `Reply` carries
a text, its choices (each an argument and a label) and its plain line. An error of `Run` SHALL leave the message unaccepted. The port names no error.

#### Scenario: Pipeline: A reply that fails leaves the command's message unaccepted
- **GIVEN** the engine command and a call whose `Reply` returns an error
- **WHEN** the command runs
- **THEN** `Run` returns that error

### Requirement: The engine command is given what it shows and how it switches
`enginecommand.New` SHALL be the one constructor, given the engine the core runs on, the names of the registered
adapters, sorted, and the switch, which `cmd/duq` makes of `nodes.SwitchEngine` and `DUQ_NODE_NAME`. The command
SHALL keep a copy of the names and SHALL call the switch with the call's identifier.

#### Scenario: Pipeline: The switch is asked with the identifier of its message
- **GIVEN** a core on `native` whose node records what it is asked
- **WHEN** the owner sends `/engine claude` in the message `telegram:7`
- **THEN** the node was asked once, for the engine `claude` with the request identifier `telegram:7`

### Requirement: What engine-command stores
The capability SHALL store nothing: no table, no row, no secret, no event of the journal. The engine an installation
runs on SHALL be kept in one place, `DUQ_ENGINE` of `.env` on the server, which `duq switch` rewrites; the core SHALL
hold it only as the value it was started with.

#### Scenario: The switched engine is kept in the configuration alone
- **GIVEN** the production installation on `antigravity`
- **WHEN** the owner sends `/engine claude`, and after `Engine: claude` the stack is restarted
- **THEN** `.env` names `claude`, the journal holds no event of the command, and the core that starts answers
  `/engine` with `Engine: claude`

### Requirement: The configuration of engine-command
The core SHALL read `DUQ_NODE_NAME` (string; refused when empty), the node it asks to switch, and `DUQ_ENGINE`
(`engine-native`), the engine it shows. The names of the other engines are no variable: they are the registry's.
None has a default in code.

#### Scenario: Pipeline: The choices are the registered adapters without the running one
- **GIVEN** a core on `claude`
- **WHEN** the owner sends `/engine`
- **THEN** the reply's choices are `antigravity` and `native`, in this order

### Requirement: The libraries of engine-command
`internal/command` and `internal/command/enginecommand` SHALL use the standard library alone. The buttons are the
channel adapter's, the request to the node is the node link's, and the rewriting of `.env` and the restart of the
stack are `duq switch`'s: the command SHALL repeat none of them.

#### Scenario: Pipeline: The command's packages use no library
- **WHEN** a file of `internal/command` or of `internal/command/enginecommand` imports a module other than this one
- **THEN** the linter fails the pipeline

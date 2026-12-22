## REMOVED Requirements

### Requirement: The port command.Command

**Reason**: its one scenario requires a command to return the error of its `Reply`, and no reply of the core returns
one since `core-survives`: a reply that cannot be sent is logged and its message counts as handled.

**Migration**: `The port command.Command answers through a reply that cannot fail` states the port.

## ADDED Requirements

### Requirement: The port command.Command answers through a reply that cannot fail
`command.Command` SHALL offer its `Name`, the name the owner calls it by without its slash, and `Run`, which answers
one `Call`. A `Call` carries its identifier (`<channel>:<message id>`), its words and its `Reply`, which returns
nothing; a `Reply` carries a text, its choices (each an argument and a label) and its plain line. An error of `Run`
SHALL leave the message unaccepted. The port names no error.

#### Scenario: Pipeline: The node's error of a switch is told to the owner
- **GIVEN** the engine command of a core on `three`, whose switch fails with `boom`
- **WHEN** the command runs with the word `two`
- **THEN** it replies `Switching the engine to two.` and then `Engine not switched: boom`, and `Run` returns nil

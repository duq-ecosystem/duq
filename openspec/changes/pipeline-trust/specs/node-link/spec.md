## REMOVED Requirements

### Requirement: The node switches the engine at the core's request
**Reason**: its sentence and its scenario `Pipeline: The switch is given only the home directory and the path` pin
`switchEnvironment`, a guard over the installer's programs inheriting the variables of Duq. The installer now gives
its programs the machine's variables only, so the switch needs no environment of its own.
**Migration**: the requirement `A node switches the engine when the core asks` keeps the rest and its four other
scenarios; what the guard protected is seen on the production installation by `A switch of the engine in the chat
keeps the image of the installation` of `install`.

## ADDED Requirements

### Requirement: A node switches the engine when the core asks

Asked through the port `internal/nodes` to switch the engine, a node SHALL run `duq switch <engine>` of the directory
its own program lies in, and SHALL answer with nothing when it exits with 0,
otherwise with what it wrote to its standard error. The port SHALL report a name with no connected node as not connected and a stream that ends while
the request waits as `node disconnected`.

#### Scenario: Pipeline: A switch request is answered by the connected node
- **GIVEN** the link service and the node's client `alpha`, joined in one process, whose switch succeeds
- **WHEN** the switch of `alpha` to `claude` is asked with the request identifier `0123`
- **THEN** the request returns no error, the node's switch was called with `claude`
- **AND** the node's standard output contains a JSON line with `msg` equal to `engine switch request`, `request_id`
  equal to `0123` and `engine` equal to `claude`

#### Scenario: Pipeline: A switch that fails on the node returns its text
- **GIVEN** the link service and the node's client `alpha`, joined in one process, whose switch fails with `boom`
- **WHEN** the switch of `alpha` to `claude` is asked
- **THEN** the request fails with the node's error `boom`

#### Scenario: Pipeline: A switch asked of a name without a node is not connected
- **WHEN** the switch of a name with no connected node is asked
- **THEN** the request fails as not connected

#### Scenario: Pipeline: A switch that waits when the stream ends fails as disconnected
- **GIVEN** a node whose switch does not return
- **WHEN** the node's stream ends while the request waits
- **THEN** the request fails with `node disconnected`

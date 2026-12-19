## ADDED Requirements

### Requirement: The node switches the engine at the core's request

Asked through the port `internal/nodes` to switch the engine, a node SHALL run `duq switch <engine>` of the directory
its own program lies in, giving it of its environment only `HOME` and `PATH`, and SHALL answer with nothing when it exits with 0, otherwise with what it wrote to its
standard error. The port SHALL report a name with no connected node as not connected and a stream that ends while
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

#### Scenario: Pipeline: The switch is given only the home directory and the path
- **GIVEN** a node's environment with `HOME`, `PATH`, `DUQ_ENGINE` and `DUQ_NODE_KEY`
- **WHEN** the environment of the switch is computed
- **THEN** it holds `HOME` and `PATH` with their values and nothing else

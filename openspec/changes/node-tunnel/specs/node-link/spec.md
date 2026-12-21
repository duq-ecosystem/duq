## ADDED Requirements

### Requirement: The core's requests to a node are RPCs of one service

The node SHALL serve the gRPC service `NodeService` over a reverse tunnel it opens to the core with its name and its
key, and the core SHALL call that service as a client of the tunnel of the node's name. The core SHALL call
`Accepted` once a tunnel it accepted is open; the node SHALL send its readiness and log `ready` when it serves that
call. Every requirement of the link that names a stream SHALL hold of the tunnel's stream.

#### Scenario: Pipeline: An accepted tunnel is told to the node

- **WHEN** a node opens a tunnel with the name and the key the core keeps the hash of
- **THEN** the node's service is called `Accepted`, and the node sends its readiness once

#### Scenario: Pipeline: A tunnel with a wrong key is refused before it opens

- **WHEN** a node opens a tunnel with a key whose hash the core does not keep
- **THEN** the stream ends with the status Unauthenticated, and no call reaches the node

#### Scenario: Pipeline: A second tunnel of a name closes the first

- **WHEN** a second tunnel is accepted for a name that has one
- **THEN** the first is closed, and a request to that name is served over the second

#### Scenario: The node is connected and switches the engine over the tunnel

- **WHEN** the new version is deployed, and the owner chooses another engine by `/engine` and then the first again
- **THEN** the server's node is connected, and Duq answers on each chosen engine

## MODIFIED Requirements

### Requirement: The port Pairing
`internal/channel` SHALL declare the port `Pairing`. `Link` returns the address a person opens to send a code.
`Paired` waits for the first private message that carries the code, confirms it and every message before it to the
platform, and returns its sender (`Peer`: the sender's identifier in the channel, the address and the name).

#### Scenario: Pipeline: The message that carries the code is confirmed before its sender is returned
- **GIVEN** a channel whose platform delivers a private message with the code
- **WHEN** `Paired` is called with that code
- **THEN** it asks the platform for one update past that message, and returns the sender with the chat as the address

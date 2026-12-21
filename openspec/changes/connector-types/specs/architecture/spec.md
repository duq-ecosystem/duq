## ADDED Requirements

### Requirement: The connectors' manager holds the owner's actions only

Where a server is found and what Duq keeps of a server in the store of secrets SHALL each be a type of its own. The
manager of the connectors SHALL call neither the registry nor the store of secrets itself.

#### Scenario: Pipeline: A shipped server resolves without the registry

- **WHEN** the catalogue resolves the name of a server of the shipped list
- **THEN** it returns the server's name, title, address and transport, and the registry is not asked

#### Scenario: Pipeline: A server is reached with its kept key

- **WHEN** the keys of a connector are kept and the connector declares a required header that is asked of the owner
- **THEN** the server the connector is reached by carries the header with the kept value

#### Scenario: Pipeline: Forgetting a server removes its key and its grant

- **WHEN** a connector with kept keys and a kept grant is forgotten
- **THEN** the store of secrets holds neither

#### Scenario: The owner uses and lists the connected servers as before

- **WHEN** the owner sends `/connectors`, asks Duq a question a free tool of a connected server answers, and asks
  one a tool that asks answers
- **THEN** Duq lists the servers, answers the first with the tool's result, and shows a card for the second and
  answers after the approval

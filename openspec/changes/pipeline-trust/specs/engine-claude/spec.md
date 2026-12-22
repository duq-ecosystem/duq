## MODIFIED Requirements

### Requirement: A token the CLI refuses in a step signs the Claude engine out
A step the CLI refuses for its token SHALL fail with the signed-out error and SHALL remove the token.

#### Scenario: Refused token signs the engine out
- **GIVEN** a running core with the engine `claude` and a kept token that the CLI refuses
- **WHEN** the owner sends `hello`
- **THEN** the answer is `Turn failed: the engine is signed out; run the install command on the server again.`
- **AND** `duq login --status` exits with 3, and the volume `engine-data` holds no file `credential`

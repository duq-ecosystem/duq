## MODIFIED Requirements

### Requirement: The engine cannot act on the machine
The engine runtime SHALL be started without its built-in tools and configured to ask permission for any built-in tool
that remains; the adapter SHALL reject every built-in tool request and allow only Duq's MCP bridge (`duq`), whose calls
pass through the approval gate. A rejection SHALL NOT fail the turn: the model is told and answers; a turn that then
ends without text SHALL fail as every turn without text does, with `the engine returned no text.`

#### Scenario: Tool permission is rejected
- **WHEN** the runtime asks permission to use a built-in tool during the turn of the owner's message, the turn ends
  without text, and then the owner sends `second`
- **THEN** the owner receives `Turn failed: the engine returned no text.` and then the answer to `second`

## MODIFIED Requirements

### Requirement: The engine cannot act on the machine
The engine runtime SHALL be started without its built-in tools and configured to ask permission for any built-in tool
that remains; the adapter SHALL reject every built-in tool request and allow only Duq's MCP bridge (`duq`), whose calls
pass through the approval gate. A turn ending without text after a built-in tool rejection SHALL fail with
`the model tried to use a tool Duq did not offer.`

#### Scenario: Tool permission is rejected
- **WHEN** the runtime asks permission to use a built-in tool during the turn of the owner's message, the turn ends
  without text, and then the owner sends `second`
- **THEN** the owner receives `Turn failed: the model tried to use a tool Duq did not offer.` and then the
  answer to `second`

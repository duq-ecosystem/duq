## MODIFIED Requirements

### Requirement: The engine cannot act on the machine
The engine runtime SHALL be configured to ask permission for every tool, and the node SHALL reject every such
request except a call of a tool of one of the session's tool servers. A turn that ends without text after a rejection fails
with the cause `the model tried to use a tool; tools are not available yet.`

#### Scenario: Tool permission is rejected
- **WHEN** the owner sends `!act` and then `second`
- **THEN** the Telegram double records `Turn failed: the model tried to use a tool; tools are not available yet.`
  and then `echo: second`

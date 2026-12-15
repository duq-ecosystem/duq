## ADDED Requirements

### Requirement: The lead hands a task to a specialist
The lead agent SHALL have the tool `delegate` with the string arguments `agent` and `task`. A call SHALL run one turn
of the named specialist with `task` as its text and return the specialist's answer as the tool's result. Only that
result SHALL enter the lead's conversation.

#### Scenario: Delegated task is answered by the specialist
- **WHEN** the owner sends `!delegate analyst one`
- **THEN** the answer is `delegated: echo: one`

#### Scenario: Lead's conversation holds only its own messages
- **WHEN** the owner sends `one`, then `!delegate analyst two`, then `!history`
- **THEN** the third answer is `echo: one|!delegate analyst two`

### Requirement: A specialist works in a context of its own
Every delegation SHALL run in a new engine session whose system text is the specialist's instructions. The specialist
SHALL NOT see the lead's conversation or an earlier delegation, SHALL have no tools, and SHALL NOT be able to
delegate.

#### Scenario: Specialist does not see the conversation
- **WHEN** the owner sends `one`, then `!delegate analyst !history`
- **THEN** the second answer is `delegated: echo: ` followed by nothing

#### Scenario: Specialist does not see an earlier delegation
- **WHEN** the owner sends `!delegate analyst one`, then `!delegate analyst !history`
- **THEN** the second answer is `delegated: echo: ` followed by nothing

#### Scenario: Specialist gets its own instructions
- **WHEN** the owner sends `!delegate analyst !system`
- **THEN** the answer is `delegated: echo: ` followed by the instructions of the agent `analyst`

#### Scenario: Specialist cannot delegate
- **WHEN** the owner sends `!delegate analyst !delegate analyst one`
- **THEN** the answer is `delegated: echo: no tool server`

### Requirement: The lead knows its specialists
The system text of the lead's session SHALL be the lead's instructions followed by one line for every specialist:
`- <name>: <description>`, in alphabetical order of the names.

#### Scenario: Lead gets its instructions and the list of specialists
- **WHEN** the owner sends `!system`
- **THEN** the answer is `echo: ` followed by the instructions of the agent `duq`, an empty line, and the line
  `- analyst: ` followed by the description of the agent `analyst`

### Requirement: A failed delegation is reported to the lead
When the named agent is not a specialist, or the specialist's turn fails, `delegate` SHALL return a tool error whose
text is the cause, and the lead's turn SHALL continue.

#### Scenario: Unknown agent is refused
- **WHEN** the owner sends `!delegate ghost one`
- **THEN** the answer is `delegate failed: unknown agent: ghost`

#### Scenario: The lead cannot be delegated to
- **WHEN** the owner sends `!delegate duq one`
- **THEN** the answer is `delegate failed: unknown agent: duq`

#### Scenario: Specialist's failed turn is reported
- **WHEN** the owner sends `!delegate analyst !fail`, and then `second`
- **THEN** the first answer starts with `delegate failed: `
- **AND** the second answer is `echo: second`

### Requirement: Tools are served to the engine on the node only
The node SHALL serve its tools over the Model Context Protocol on a loopback address, and SHALL refuse a request that
does not carry the secret the node generated at its start.

#### Scenario: Tool request without the secret is refused
- **GIVEN** a running node whose tool server address the test has read from the node's `tools listening` log line
- **WHEN** a client sends an MCP `initialize` request to that address without an `Authorization` header
- **THEN** the response status is 401

### Requirement: Every engine adapter passes the tool and system text scenarios
The conformance suite SHALL check, for every registered adapter against its double: that the system text given for a
new session reaches the runtime, that the runtime can call a tool of the given tool server and gets its result, and
that a session without a tool server has no tools.

#### Scenario: Engine passes the system text
- **WHEN** a turn with the text `!system` and the system text `be brief` is run in a new session
- **THEN** the answer is `echo: be brief`

#### Scenario: Engine calls a tool of the tool server
- **GIVEN** a tool server whose tool `delegate` returns `ok: <agent> <task>`
- **WHEN** a turn with the text `!delegate a b c` is run with that tool server
- **THEN** the answer is `delegated: ok: a b c`

#### Scenario: Engine reports a tool error
- **GIVEN** a tool server whose tool `delegate` returns the tool error `boom`
- **WHEN** a turn with the text `!delegate a b` is run with that tool server
- **THEN** the answer is `delegate failed: boom`

#### Scenario: Engine without a tool server has no tools
- **WHEN** a turn with the text `!delegate a b` is run without a tool server
- **THEN** the answer is `echo: no tool server`

### Requirement: Production delegates a task
On the production server the lead SHALL be able to delegate to `analyst` on the real runtime, also after a restart of
the node.

#### Scenario: Pipeline: production delegates a task
- **WHEN** the owner asks Duq in Telegram to hand a named task to the analyst and to quote its result, the node is
  then restarted, and the owner asks the same again
- **THEN** both answers quote a result, and the node's log has two `delegation done` lines with `agent` equal to
  `analyst`

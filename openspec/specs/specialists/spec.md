# specialists Specification

## Purpose

The owner talks to one lead agent whose context stays small. The work of a subject area is done by the specialist
of its domain in a context of its own, which returns only a short result. A domain — a description, instructions,
and tool servers, or its own runtime behind a tool server — is added as a directory, without code.

## Requirements

### Requirement: Tests use test domains and a tool server double
Tests SHALL give the node the domains `alpha` (`Alpha things`, instructions `You are alpha.`, tool server
`alpha-tools`), `beta` (`Beta things`, `You are beta.`, no tool server), and `remote` (`Remote things`, runner
`remote-runner`). Tool servers are doubles whose tools `echo` and `run` return `<server>: <text>`, or the tool error
`boom` for the text `boom`. The engine double gains `!system`, `!delegate <agent> <task>`, and
`!tool <server> <text>`.

#### Scenario: Pipeline: specialist tests pass without credentials
- **GIVEN** a pipeline run that holds no engine login and reaches no tool server outside the runner
- **WHEN** it runs the tests
- **THEN** all tests pass

### Requirement: A domain is a directory
A domain SHALL be a directory named `<name>` (`^[a-z][a-z0-9-]{0,31}$`, not `duq`) with `domain.json` (a
`description` of one non-empty line and optional `tools`: each a `name` of the same form, an `http` or `https` `url`,
and an optional `secret_env`) and `agent.md` (non-empty instructions). The node SHALL load its built-in domains and
every directory of `DUQ_NODE_DOMAINS_DIR` at start.

#### Scenario: Domain from the directory becomes a specialist
- **WHEN** the owner sends `!delegate alpha !system`
- **THEN** the answer is `delegated: echo: You are alpha.`

#### Scenario: Built-in domains are loaded
- **WHEN** the owner sends `!system`
- **THEN** the answer contains one line that starts with `- ` for each of `operator`, `scout`, `secretary`,
  `shopper`, and `steward`

### Requirement: A broken domain stops the node at start
If `DUQ_NODE_DOMAINS_DIR` is absent, empty, not an absolute path, or cannot be created, or a domain in it is not of
the required form, has the name of a built-in domain, or names a `secret_env` variable that is unset or empty, the
node SHALL write one line `duq-node: <error>` to standard error and exit with code 1. The error names the variable,
or the domain and what is wrong with it.

#### Scenario: Domains directory is relative
- **GIVEN** `DUQ_NODE_DOMAINS_DIR=domains`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error is one line that contains `DUQ_NODE_DOMAINS_DIR`

#### Scenario: Domain without instructions stops the node
- **GIVEN** a domains directory with the directory `gamma` that holds only a valid `domain.json`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error is one line that contains `gamma` and `agent.md`

#### Scenario: Domain with an unknown field stops the node
- **GIVEN** a domains directory with the domain `gamma` whose `domain.json` has the field `command`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error is one line that contains `gamma` and `command`

#### Scenario: Domain with the name of a built-in one stops the node
- **GIVEN** a domains directory with a valid domain `steward`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error is one line that contains `steward`

#### Scenario: Domain with an unset secret variable stops the node
- **GIVEN** a domains directory with the domain `gamma` whose tool server has `secret_env` equal to `GAMMA_SECRET`,
  and no such variable
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error is one line that contains `gamma` and `GAMMA_SECRET`

### Requirement: The lead knows its domains
The system text of the lead's session SHALL be the lead's instructions, an empty line, and one line
`- <name>: <description>` for every domain, in alphabetical order of the names.

#### Scenario: Lead gets its instructions and the list of domains
- **WHEN** the owner sends `!system`
- **THEN** the answer is `echo: ` followed by the lead's instructions, an empty line, and the lines of `alpha`,
  `beta`, `operator`, `remote`, `scout`, `secretary`, `shopper`, and `steward`, in that order
- **AND** the line of `alpha` is `- alpha: Alpha things`

### Requirement: The lead hands a task to a specialist
The lead SHALL have the tool `delegate` with the string arguments `agent` and `task`. A call SHALL run one turn of
the specialist of the domain `agent` with `task` as its text and return the specialist's answer as the tool's result.
Only that result SHALL enter the lead's conversation.

#### Scenario: Delegated task is answered by the specialist
- **WHEN** the owner sends `!delegate alpha one`
- **THEN** the answer is `delegated: echo: one`

#### Scenario: Lead's conversation holds only its own messages
- **WHEN** the owner sends `one`, then `!delegate alpha two`, then `!history`
- **THEN** the third answer is `echo: one|!delegate alpha two`

### Requirement: A specialist works in a context of its own
Every delegation SHALL run in a new engine session whose system text is the specialist's instructions. The specialist
SHALL NOT see the lead's conversation or an earlier delegation and SHALL NOT be able to delegate.

#### Scenario: Specialist does not see the conversation
- **WHEN** the owner sends `one`, then `!delegate alpha !history`
- **THEN** the second answer is `delegated: echo: ` followed by nothing

#### Scenario: Specialist does not see an earlier delegation
- **WHEN** the owner sends `!delegate alpha one`, then `!delegate alpha !history`
- **THEN** the second answer is `delegated: echo: ` followed by nothing

#### Scenario: Specialist cannot delegate
- **WHEN** the owner sends `!delegate alpha !delegate beta one`
- **THEN** the answer is `delegated: echo: no tool server duq`

### Requirement: A domain's tools belong to its specialist
A specialist SHALL be able to call the tools of its own domain's tool servers, with the server's secret when the
domain names one. No other agent SHALL be able to call them: not the lead, not the specialist of another domain.

#### Scenario: Specialist uses a tool of its domain
- **WHEN** the owner sends `!delegate alpha !tool alpha-tools hi`
- **THEN** the answer is `delegated: tool: alpha-tools: hi`

#### Scenario: Tool server gets the domain's secret
- **GIVEN** the domain `alpha` names `secret_env` and the tool server double requires that variable's value
- **WHEN** the owner sends `!delegate alpha !tool alpha-tools hi`
- **THEN** the answer is `delegated: tool: alpha-tools: hi`

#### Scenario: Specialist cannot use a tool of another domain
- **WHEN** the owner sends `!delegate beta !tool alpha-tools hi`
- **THEN** the answer is `delegated: echo: no tool server alpha-tools`

#### Scenario: Lead cannot use a domain's tool
- **WHEN** the owner sends `!tool alpha-tools hi`
- **THEN** the answer is `echo: no tool server alpha-tools`

### Requirement: A domain may run its specialist itself
A domain whose `domain.json` has `runner` (a `url` and an optional `secret_env`) instead of `agent.md` and `tools`
SHALL get its delegations through that tool server: `delegate` SHALL call the server's tool `run` with the argument
`task` and return its text result, or its error, to the lead. The node runs no engine session for such a domain. A
domain with both `runner` and `agent.md`, or both `runner` and `tools`, is broken.

#### Scenario: Domain with a runner answers a delegation
- **WHEN** the owner sends `!delegate remote one`
- **THEN** the answer is `delegated: remote-runner: one`

#### Scenario: Runner gets the domain's secret
- **GIVEN** the domain `remote` names `secret_env` and its runner double requires that variable's value
- **WHEN** the owner sends `!delegate remote one`
- **THEN** the answer is `delegated: remote-runner: one`

#### Scenario: Runner's error is reported
- **WHEN** the owner sends `!delegate remote boom`, and then `second`
- **THEN** the first answer is `delegate failed: boom`
- **AND** the second answer is `echo: second`

#### Scenario: Domain with a runner and instructions stops the node
- **GIVEN** a domains directory with the domain `gamma` that has a `runner` in `domain.json` and an `agent.md`
- **WHEN** the node is started
- **THEN** it exits with code 1 and standard error is one line that contains `gamma` and `runner`

### Requirement: A conversation started earlier gets the current instructions
A session of the lead that was opened before the node started SHALL get the current system text and the current tool
servers when the node first continues it.

#### Scenario: Conversation from before a node restart can delegate
- **WHEN** the owner sends `one`, the answer arrives, the node is stopped and started again, and the owner sends
  `!delegate alpha two`, and then `!system`
- **THEN** the second answer is `delegated: echo: two`
- **AND** the third answer starts with `echo: ` followed by the lead's instructions

### Requirement: A failed delegation is reported to the lead
When `agent` names no domain, or the specialist's turn fails, `delegate` SHALL return a tool error whose text is the
cause, and the lead's turn SHALL continue.

#### Scenario: Unknown agent is refused
- **WHEN** the owner sends `!delegate ghost one`
- **THEN** the answer is `delegate failed: unknown agent: ghost`

#### Scenario: The lead cannot be delegated to
- **WHEN** the owner sends `!delegate duq one`
- **THEN** the answer is `delegate failed: unknown agent: duq`

#### Scenario: Specialist's failed turn is reported
- **WHEN** the owner sends `!delegate alpha !fail`, and then `second`
- **THEN** the first answer starts with `delegate failed: `
- **AND** the second answer is `echo: second`

### Requirement: The node's own tools are served on the node only
The node SHALL serve the tool `delegate` over the Model Context Protocol on a loopback address, and SHALL refuse a
request that does not carry the secret the node generated at its start.

#### Scenario: Tool request without the secret is refused
- **GIVEN** a running node whose tool server address the test has read from the node's `tools listening` log line
- **WHEN** a client sends an MCP `initialize` request to that address without an `Authorization` header
- **THEN** the response status is 401

### Requirement: Every engine adapter passes the tool and system text scenarios
The conformance suite SHALL check, for every registered adapter against its double: that the system text given for a
new session reaches the runtime, that the runtime can call a tool of a tool server of the session and gets its result
or its error, and that a tool server the session does not have cannot be called.

#### Scenario: Engine passes the system text
- **WHEN** a turn with the text `!system` and the system text `be brief` is run in a new session
- **THEN** the answer is `echo: be brief`

#### Scenario: Engine calls a tool of a tool server
- **GIVEN** a tool server double named `t`
- **WHEN** a turn with the text `!tool t hi` is run with that tool server
- **THEN** the answer is `tool: t: hi`

#### Scenario: Engine reports a tool error
- **GIVEN** a tool server double named `t`
- **WHEN** a turn with the text `!tool t boom` is run with that tool server
- **THEN** the answer is `tool failed: boom`

#### Scenario: Engine cannot call a tool server the session does not have
- **GIVEN** a tool server double named `t`
- **WHEN** a turn with the text `!tool u hi` is run with that tool server
- **THEN** the answer is `echo: no tool server u`

### Requirement: Production delegates a task
On the production server the lead SHALL be able to delegate on the real runtime, also after a restart of the node.

#### Scenario: Pipeline: production delegates a task
- **WHEN** the owner asks Duq in Telegram to hand a named task to the scout and to quote its result, the node is then
  restarted, and the owner asks the same again
- **THEN** both answers quote a result, and the node's log has two `delegation done` lines with `agent` equal to
  `scout`

## MODIFIED Requirements

### Requirement: The engine packages write nothing the standard library gives

`process.Start` SHALL split a runtime's standard error into lines by `bufio.Reader`, and the Antigravity adapter
SHALL write its agent file by `fmt`. `enginetest.CredentialsContract` SHALL take the keeper it checks and run one
sequence: nothing kept, a removal of nothing, a saved secret loaded, a removed secret not kept.

#### Scenario: Pipeline: The agent file of the Antigravity CLI is written whole as before

- **WHEN** a step runs on the Antigravity adapter with tools offered, and another without
- **THEN** the agent file holds, to the character, `inheritMcp: true` with tools and `inheritMcp: false` without, the
  name `"duq"`, `excludeDefaultComponents: true`, no tool, no MCP server, and the system text after `# Instructions`

#### Scenario: Pipeline: A runtime's standard error is logged by lines as before

- **WHEN** the integration tests of `process.Start` run: a line of 70 000 bytes, a last line without a newline, and
  a child that holds standard error
- **THEN** every one passes as before the change

#### Scenario: Pipeline: Every keeper of a sign-in passes the one sequence

- **WHEN** `CredentialsContract` runs on the keeper in memory, on the keeper in a file and on the keeper in the store
  of secrets
- **THEN** each passes the four steps in order

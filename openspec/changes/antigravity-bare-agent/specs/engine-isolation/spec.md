## MODIFIED Requirements

### Requirement: The Antigravity engine runs the Antigravity CLI
The adapter `antigravity` SHALL keep one process `<runtime> acp --cli_dir_name=duq --agent duq
--include-default-customizations=false` between steps, spoken to in the Agent Client Protocol, and SHALL start
another when the system text, the bridge's address or the offered tools differ. Before a start it SHALL write the
agent file `duq`, with the system text, `excludeDefaultComponents: true`, no built-in tool and no MCP server, and
the settings `{"toolPermission":"strict"}`.

#### Scenario: Core answers through the Antigravity engine
- **GIVEN** a running core with the engine `antigravity` and a signed-in runtime
- **WHEN** the owner sends two messages, one after the other's answer
- **THEN** both are answered, by the same process `agy`, and the data of `model.replied` holds the token counts the
  runtime reported and a session that is not empty

#### Scenario: Pipeline: Another description of a tool starts another runtime
- **GIVEN** two offers of one tool that differ in the tool's description
- **WHEN** the adapter asks whether the runtime started for the first serves the second
- **THEN** it does not

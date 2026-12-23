## MODIFIED Requirements

### Requirement: The core reads the bounds it gives the application
The core SHALL read, each an integer above zero, `DUQ_TOOLS_SEARCH_LIMIT`, `DUQ_TOOLS_LISTING_LIMIT`,
`DUQ_JOURNAL_TURNS`, `DUQ_JOURNAL_TEXT_LIMIT`, `DUQ_JOURNAL_RESULT_LIMIT`, `DUQ_CONNECTORS_SEARCH_LIMIT`,
`DUQ_CONNECTORS_TIMEOUT`, `DUQ_CONNECTORS_SIGNIN_TIMEOUT`, `DUQ_CONNECTORS_TEXT_LIMIT`,
`DUQ_CONNECTORS_RESULT_LIMIT`, `DUQ_CONNECTORS_BODY_LIMIT` and `DUQ_ENGINE_DOWN_AFTER` (seconds);
`DUQ_CONTEXT_KEEP_TURNS`, zero or more; and `DUQ_MCP_REGISTRY_URL`, an absolute `http` or `https` address.

#### Scenario: Pipeline: A bound that is not above zero stops the core
- **GIVEN** a complete environment with `DUQ_CONNECTORS_TIMEOUT=0`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_CONNECTORS_TIMEOUT: not above zero: 0`

#### Scenario: Pipeline: A count of kept turns below zero stops the core
- **GIVEN** a complete environment with `DUQ_CONTEXT_KEEP_TURNS=-1`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_CONTEXT_KEEP_TURNS: below zero: -1`

#### Scenario: Pipeline: DUQ_ENGINE_DOWN_AFTER not above zero stops the core
- **GIVEN** a complete environment with `DUQ_ENGINE_DOWN_AFTER=0`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error is `duq: DUQ_ENGINE_DOWN_AFTER: not above zero: 0`

#### Scenario: Pipeline: A journal bound that is absent or not above zero stops the core
- **GIVEN** a complete environment with `DUQ_JOURNAL_TURNS`, `DUQ_JOURNAL_TEXT_LIMIT`, or `DUQ_JOURNAL_RESULT_LIMIT`
  absent or set to `0`
- **WHEN** the core's function is called
- **THEN** it returns 1 and standard error names the missing or invalid variable

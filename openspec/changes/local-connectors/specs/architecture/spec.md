## MODIFIED Requirements

### Requirement: The engine port holds no logic of its adapters

The engine port package SHALL hold interfaces, values and their constructors. What the adapters share to bound a
step and to keep a runtime SHALL be in packages only the adapters import; the start of a program in a process group
of its own, killed whole, SHALL be `internal/child`, which only `internal/engine/process` and
`internal/connectors/packages` import. An engine adapter SHALL read nothing of the machine's environment past its
configuration.

#### Scenario: Pipeline: The shared code of the adapters is imported by the adapters only

- **WHEN** the linter runs
- **THEN** it refuses an import of `internal/engine/step` anywhere but `internal/engine/native`,
  `internal/engine/claude`, `internal/engine/antigravity` and `internal/engine/process`, and an import of
  `internal/engine/process` anywhere but `internal/engine/claude` and `internal/engine/antigravity`, and an import of
  `internal/child` anywhere but `internal/engine/process` and `internal/connectors/packages`

#### Scenario: The owner talks to Duq on the engine of a vendor's CLI as before

- **WHEN** the owner asks for a tool of a connected server, approves its card, and then sends `/engine`
- **THEN** the tool's answer follows the approval, and the engines are offered as choices

## MODIFIED Requirements

### Requirement: The message contract is checked by tools
The pipeline SHALL fail when a file under `proto/` violates the Buf `STANDARD` lint rules, when deleting
`internal/gen` and generating it again leaves any difference in the working tree, or when a change breaks a message
present in the base commit (Buf `FILE` breaking rules), skipped only when the base commit has no directory `proto`.
A message is retired only by deleting its file and naming it in `proto/buf.yaml` under `FILE_NO_DELETE`.

#### Scenario: Pipeline: generated code is current
- **WHEN** the pipeline deletes `internal/gen` and runs code generation
- **THEN** `git status --porcelain` prints nothing

#### Scenario: Pipeline: contract passes lint and compatibility
- **WHEN** the pipeline runs Buf lint and, when the base commit has the directory `proto`, the Buf breaking check
- **THEN** both exit with code 0

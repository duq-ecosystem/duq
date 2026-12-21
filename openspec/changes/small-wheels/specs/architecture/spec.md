## ADDED Requirements

### Requirement: What the standard library gives is not written again

The five places named in the change `small-wheels` SHALL use the standard library or the library already in use.

#### Scenario: Pipeline: A value that must be above zero is refused when it is read

- **WHEN** a program is started with `DUQ_ENGINE_TIMEOUT=0`
- **THEN** it ends with the same line as today, naming the variable and `not above zero`

#### Scenario: Pipeline: A replaced file is synced before it takes its name

- **WHEN** `atomicfile.Write` replaces a file
- **THEN** the new content is in the file under its name, with its mode, and no temporary file is left

#### Scenario: The core answers after the deployment

- **WHEN** the new version is deployed with the engine of a vendor's runtime and the owner sends a message
- **THEN** Duq answers

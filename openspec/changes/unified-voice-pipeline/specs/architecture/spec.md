## MODIFIED Requirements

### Requirement: Every package has an import rule
Every Go package of this repository outside `internal/gen` and the tests' packages SHALL be matched by a strict depguard rule. `internal/gen` and gRPC SHALL be importable only by the adapters of a gRPC service and the composition roots. `internal/channel/node` and `internal/voice/brain` SHALL replace `internal/channel/voice` and `internal/voice/acpserver`, and all communication between `P-1` and `P-7` SHALL use gRPC `VoiceService` over the internal `voice` network without ACP.

#### Scenario: Pipeline: A package without a rule fails the linter's own check
- **WHEN** `golangci-lint run` runs on `internal/channel/node` and `internal/voice/brain`
- **THEN** all depguard rules pass with zero issues

#### Scenario: Pipeline: A port may not import the generated code
- **WHEN** a file of `internal/nodes` imports `internal/gen/duq/node/v1`
- **THEN** the linter refuses it

## MODIFIED Requirements

### Requirement: Login status tells an error from a signed-out runtime

`duq login --status` SHALL exit with 2 and one line `duq: <error>` on standard error when it cannot tell whether the
runtime is signed in. The installer SHALL run the sign-in only when the status is 1; any other non-zero status SHALL
end the installer with a non-zero status, after the output of `duq login --status`.

#### Scenario: Login status reports an error
- **GIVEN** `DUQ_ENGINE=nothing`
- **WHEN** `duq login --status` runs
- **THEN** it exits with 2 and standard error is
  `duq: DUQ_ENGINE: unknown engine "nothing": one of antigravity, claude, native`

#### Scenario: Failed login status fails the install
- **GIVEN** a `duq login --status` that exits with 2
- **WHEN** `duq install` runs
- **THEN** it exits with a non-zero status after the line `duq: <error>` of the status, and has neither run the
  sign-in nor started the stack

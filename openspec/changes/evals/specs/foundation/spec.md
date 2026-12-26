## MODIFIED Requirements

### Requirement: A program runs only the commands it has
`duq` SHALL run the core without arguments, and otherwise the command its first argument names: `healthcheck`, `login`, `install`, `pair`, `credential`, `node`, `nest`, `engine`, `packages`, `switch`, `deploy`, or `eval`. `duq-node` SHALL run the node, or `install`, `upgrade`, or `uninstall`. Another first argument SHALL end the program with `<program>: unknown command: <argument>`, and an argument a command does not take with `<program>: unexpected argument: <argument>`, both with exit code 1.

#### Scenario: Unknown core subcommand
- **WHEN** `duq frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq: unknown command: frobnicate`

#### Scenario: Unknown node subcommand
- **WHEN** `duq-node frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq-node: unknown command: frobnicate`

#### Scenario: Extra argument after healthcheck
- **WHEN** `duq healthcheck extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

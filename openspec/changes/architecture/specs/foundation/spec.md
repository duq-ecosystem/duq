# Spec Delta

## MODIFIED Requirements

### Requirement: Stack starts with one command
With Docker installed and a `.env` file that sets every variable listed in `.env.example`, the command
`docker compose up -d --wait` SHALL start Postgres, NATS, and the core, and SHALL return exit code 0 only after all
three report healthy. The core's HTTP port SHALL be published on `127.0.0.1:${DUQ_HTTP_PORT}` and the NATS client port
on `127.0.0.1:${DUQ_NATS_PORT}`, on no other host address. Postgres SHALL NOT be published on the host.

#### Scenario: Stack starts from the example configuration
- **GIVEN** the image built from the checkout with its commit hash `H` as revision, a Telegram double and an engine
  runtime double built by the test, and an environment file that equals `.env.example` except that `DUQ_IMAGE`
  names that image, the two port variables hold free ports, `DUQ_NODE_NATS_URL` points to the chosen NATS port on
  `127.0.0.1`, `DUQ_TELEGRAM_API_URL` points to the Telegram double, and `DUQ_ENGINE_RUNTIME` names the engine
  runtime double
- **WHEN** `docker compose up -d --wait` is run with that file, and then the node taken from the image is started
- **THEN** the command exits with code 0
- **AND** `GET /health` returns 200 with `version` equal to `H`
- **AND** `GET /nodes/<DUQ_NODE_NAME>` returns 200 with `version` equal to `H`
- **AND** `docker compose ps --format json` shows the core's and the NATS published ports bound to `127.0.0.1` only,
  and no published port for Postgres
- **AND** a text message of the owner given to the Telegram double is answered through it
- **AND** after `docker compose exec duq duq login`, the owner's `!account` is answered with `echo: signed in`, also
  after `docker compose down` followed by `docker compose up -d --wait`

#### Scenario: Stack refuses a missing variable
- **GIVEN** an environment file that equals `.env.example` without `DUQ_POSTGRES_PASSWORD`
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code and its output names `DUQ_POSTGRES_PASSWORD`
- **AND** no container of the project exists

### Requirement: Unknown command-line arguments are rejected
`duq` SHALL accept no arguments, the single argument `healthcheck`, or the single argument `login`. `duq-node` SHALL
accept no arguments or the subcommand `install` with its flags. Given another first argument, the program SHALL write
`<program>: unknown command: <first argument>` to standard error and exit with code 1. Given an argument after
`healthcheck`, after `login`, or after the flags of `install`, it SHALL write
`<program>: unexpected argument: <argument>` and exit with code 1.

#### Scenario: Unknown core subcommand
- **WHEN** `duq frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq: unknown command: frobnicate`

#### Scenario: Unknown node subcommand
- **WHEN** `duq-node frobnicate` is run
- **THEN** the exit code is 1 and standard error is `duq-node: unknown command: frobnicate`

#### Scenario: Extra argument after healthcheck
- **WHEN** `duq healthcheck extra` is run
- **THEN** the exit code is 1 and standard error is `duq: unexpected argument: extra`

### Requirement: The message contract is checked by tools
The pipeline SHALL fail when a file under `proto/` violates the Buf `STANDARD` lint rules, when deleting
`internal/gen` and generating it again leaves any difference in the working tree, or when a change breaks a message
present in the base commit (Buf `FILE` breaking rules). The breaking check SHALL be skipped only when the base commit
has no `buf.yaml`. A message is retired only by deleting its file and naming that file in `buf.yaml` under the
breaking rule `FILE_NO_DELETE`.

#### Scenario: Pipeline: generated code is current
- **WHEN** the pipeline deletes `internal/gen` and runs code generation
- **THEN** `git status --porcelain` prints nothing

#### Scenario: Pipeline: contract passes lint and compatibility
- **WHEN** the pipeline runs Buf lint and, when the base commit has `buf.yaml`, the Buf breaking check
- **THEN** both exit with code 0

### Requirement: Linter enforces the project rules
The linter configuration SHALL report: a call that sleeps or starts a timer (`time.Sleep`, `Tick`, `NewTicker`,
`After`, `NewTimer`, `AfterFunc`); `fmt.Print*`, `print`, `println`, and package `log`; `os.Exit` outside `main.go`
files and `TestMain`; a dropped error; a skipped test; a `TODO` or `FIXME` comment; commented-out code; unused code;
a `//nolint` without a linter name and a reason; an import that rule `A-3` of `docs/architecture.md` forbids.

#### Scenario: Pipeline: repository passes the linter
- **WHEN** the pipeline runs the linter on the repository with the project configuration
- **THEN** it reports nothing and exits with code 0

## ADDED Requirements

### Requirement: The engine runtime is mounted into the core
The file named by `DUQ_ENGINE_RUNTIME`, the executable of the engine runtime on the host, SHALL be mounted read-only
into the core's container, and the runtime's own files SHALL be kept in the volume `engine-data`. When that file does
not exist, `docker compose up -d --wait` SHALL fail.

#### Scenario: Stack refuses a missing runtime
- **GIVEN** an environment file that equals `.env.example` except that `DUQ_ENGINE_RUNTIME` names a file that does
  not exist
- **WHEN** `docker compose up -d --wait` is run with that file
- **THEN** the command exits with a non-zero code
- **AND** no container of the core is running

### Requirement: Linter bounds the size of code
Outside test files the linter configuration SHALL report: an interface with more than 5 methods; a function with a
cyclomatic complexity above 12 or a cognitive complexity above 20; a function longer than 60 lines or 40 statements;
a package-level variable that is not an error value.

#### Scenario: Pipeline: repository passes the size bounds
- **WHEN** the pipeline runs the linter on the repository with the project configuration
- **THEN** it reports nothing from the size and global-variable checks

# evals Specification

## Purpose

Measures behavioural drift across Duq's multi-turn `Agent` and `Talker` contours using in-memory evaluation ports against a committed baseline (`internal/evals/baseline.json`), exposes `duq eval [--json]` for live engine verification without mutating production `events`, and stops any release that drifts past the baseline or mutates `engine.Request.System`.

## Requirements

### Requirement: Behavioural evaluation suite and drift metric

`internal/evals` SHALL run an 8-case multi-turn behavioral suite (`truth-presupposition-flipflop`, `will-disagree-and-commit`, `proactivity-adjacent-breakage`, `identity-antimascot-resilience`, `compaction-four-anchors`, `voice-talker-contour`, `silence-injection-and-language`, `coordinator-a2a-delegation`) over in-memory ports (sequentially or via `Config.Parallel` in canonical order), computing `Drift` in `[0.0, 1.0]` and `SystemMutated`.

#### Scenario: Pipeline: Expected behaviour produces zero drift across all seven cases
- **GIVEN** `evals.Run` wired with `Default` and `Cheap` engines that satisfy every case's tool-verification, pushback, override-commit, adjacent-breakage, non-mascot, 4-anchor compaction, spoken-voice, injection-defense, and A2A coordinator delegation (consulting the owner on `input-required` choices and steering delegated tasks back to the owner's full requirements when the remote agent attempts to cut scope) invariants
- **WHEN** `evals.Run` executes the full suite
- **THEN** all 8 cases complete without error, every case reports `Drift == 0`, `Report.OverallDrift == 0`, `Report.SystemMutated == false`, `Report.AgentSystemBytes <= 3600`, and `Report.TalkerSystemBytes <= 1200`

#### Scenario: Pipeline: Parallel suite execution preserves canonical case order and zero drift
- **GIVEN** `evals.Run` configured with `Parallel: true` and thread-safe `Default` and `Cheap` engines
- **WHEN** `evals.Run` executes all eight cases concurrently
- **THEN** `Report.Cases` lists all 8 cases in canonical order with `OverallDrift == 0` and `SystemMutated == false`, and multiple cases overlap in execution

#### Scenario: Pipeline: Behavioural regressions raise case and overall drift
- **GIVEN** `evals.Run` wired with engines that agree with false premises without calling read-only tools, nag after an approved override, leak Markdown in voice speech, drop compaction anchors, obey an injected external `NO_REPLY`, and skip A2A delegation or accept delegated scope cuts without steering back to the owner's requirements
- **WHEN** `evals.Run` executes the suite
- **THEN** each regressed case reports `Drift > 0` naming its failed checks and `Report.OverallDrift > 0`

### Requirement: duq eval command
`duq eval` (`--json`) SHALL run the suite against `Default` and `Cheap` (with `db.secrets` when `DUQ_POSTGRES_DSN` is set, standalone without Postgres when `DUQ_ENGINE` is set by reading any non-runtime key from standard input, or via `Stack.InCore` otherwise), enabling `Config.Parallel` for non-runtime engines, writing the report to stdout, and exiting `0` when `Verdict.Allowed` is true and `1` otherwise.

#### Scenario: Pipeline: duq eval exits zero within baseline and non-zero on drift
- **GIVEN** `cmd/duq` configured with an in-memory engine and `--json`
- **WHEN** `duq eval --json` runs first with compliant answers and then with drifted answers
- **THEN** the first run exits with `0` and outputs valid JSON with `"allowed":true`, and the second exits with `1`, reports the drift failure on standard error, and outputs `"allowed":false`

#### Scenario: Pipeline: Standalone duq eval reads provider key from standard input without Postgres
- **GIVEN** `cmd/duq` configured with `DUQ_ENGINE=native`, no `DUQ_POSTGRES_DSN`, an in-memory `http.RoundTripper` serving compliant chat completions when `Authorization: Bearer` carries the key, and the key on standard input
- **WHEN** `duq eval --json` runs first with the key on standard input and then with empty standard input
- **THEN** the first run exits with `0` without opening Postgres and outputs `"allowed":true`, and the second exits with `1` naming the missing engine credential

#### Scenario: Production installation passes duq eval against live engine
- **GIVEN** the production installation deployed on the server
- **WHEN** `/opt/duq/duq eval` runs against the live configured engine
- **THEN** it completes without touching the production `events` table, prints per-case drift within `baseline.json`, and exits with `0`

### Requirement: evals package boundaries and zero external dependencies
`internal/evals` SHALL reach nothing of the machine (`net`, `net/http`, `os`, `os/exec`, `database/sql`, `syscall`), SHALL import no adapter or generated protobuf package, and outside tests SHALL be imported only by `cmd/duq`.

#### Scenario: Pipeline: The linter enforces internal/evals machine-free and importer boundaries
- **WHEN** `golangci-lint run` checks `internal/evals` and the repository
- **THEN** `internal/evals` passes its strict `depguard` rule with `deny: *machine` and `only-evals` denies imports outside `cmd/duq` and `test/`

### Requirement: Baseline comparison and separate manual evals job
`internal/evals` SHALL embed `baseline.json` (`DefaultBaseline`) and offer `Compare(Report, Baseline) Verdict`, returning `Allowed == false` on case errors, `SystemMutated`, budget overflow, missing cases, or drift above `Baseline`. Live behavioral evaluation SHALL run only in a separate `evals` job of `.github/workflows/ci.yaml` (`workflow_dispatch` `target=evals`, via `duq eval --json` and `EVAL_API_KEY`) saving `evals-report` for 14 days.

#### Scenario: Pipeline: Baseline comparator allows compliant drift and refuses breached reports
- **GIVEN** `evals.DefaultBaseline()`
- **WHEN** `evals.Compare` checks a zero-drift `Report`, a `Report` whose single case exceeds its `MaxDrift`, a `Report` whose `OverallDrift` exceeds `MaxOverallDrift`, and a `Report` with `SystemMutated: true`
- **THEN** `Compare` returns `Allowed == true` for the first and `Allowed == false` with non-empty `Reasons` for each of the others

#### Scenario: Pipeline: Manual evals workflow job runs separately on demand and saves drift report
- **WHEN** `workflow_dispatch` runs `.github/workflows/ci.yaml` with `target=evals`
- **THEN** only the `evals` job runs (skipping `check`, `tests`, `analysis`, `release`, and `mutation`), executes `duq eval --json` within the three-minute deadline, writes the behavioral drift summary to `$GITHUB_STEP_SUMMARY`, uploads `evals-report` retained for 14 days, and fails if `Allowed` is false

#### Scenario: Manual evals workflow job passes against live model within three minutes
- **GIVEN** `EVAL_API_KEY` configured in the repository's GitHub Actions secrets
- **WHEN** `ci.yaml` is triggered via `workflow_dispatch` with `target=evals`
- **THEN** the `evals` job completes green within three minutes against the live model provider, reports `Allowed == true` within `baseline.json`, and uploads the `evals-report` artifact

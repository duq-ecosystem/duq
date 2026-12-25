## ADDED Requirements

### Requirement: Mutation testing verifies test assertions on diffs and full scheduled sweeps
The pipeline SHALL run diff-scoped mutation testing (`mutation-diff`) in parallel on pull requests and unchecked merge groups across changed Go, Mini App, and speech service code, failing on tool errors, zero kills across two or more tested mutants, or efficacy below threshold across four or more. On `schedule` (`0 3 * * *`) and `workflow_dispatch` (`target=mutation`), sharded `mutation` and `mutation-report` SHALL finish within two minutes and save summary and 14-day artifact reports.

#### Scenario: Pipeline: Diff mutation checks changed Go, Mini App, and speech service code
- **WHEN** the `mutation-diff` job runs on a pull request or unchecked merge group
- **THEN** it mutates changed production Go packages, Mini App line ranges, and speech service functions against `$BASE`, writes efficacy and surviving mutants to `$GITHUB_STEP_SUMMARY`, and fails when assertion efficacy falls below threshold

#### Scenario: Pipeline: Scheduled and manual full mutation sweeps save aggregated reports
- **WHEN** the pipeline runs on `schedule` or `workflow_dispatch` with `target=mutation`
- **THEN** the sharded `mutation` matrix and `mutation-report` job complete within the two-minute limit, publish the unified summary table and surviving mutants to `$GITHUB_STEP_SUMMARY`, and upload the `mutation-report` artifact retained for 14 days

## Structure

- `.github/workflows/ci.yaml` gains the job `analysis`: a checkout with the whole history and the step of
  `SonarSource/sonarqube-scan-action` at the commit of v9.0.0, given `SONAR_TOKEN` in the environment of that step
  alone and the arguments `sonar.organization`, `sonar.projectKey` and `sonar.qualitygate.wait=true`. Read: the
  action's README and releases, and docs.sonarsource.com "GitHub Actions for SonarQube Cloud", "Automatic analysis",
  "Analysis parameters".
- The job runs on a pull request and on a push to `master`, in this repository only, and is skipped for a merge
  group; a skipped job satisfies a required check.
- The ruleset `master` (the repository's settings): the rule `merge_queue` with `merge_method` `REBASE`,
  `grouping_strategy` `ALLGREEN`, `min_entries_to_merge` 1, `min_entries_to_merge_wait_minutes` 0,
  `max_entries_to_build` 5, `max_entries_to_merge` 1, `check_response_timeout_minutes` 30. Read: docs.github.com,
  "Managing a merge queue" and the REST API of repository rules.

## Decisions

- **D-1** The analysis is a job of its own and not a step of `check`: `check` runs the repository's code beside the
  Docker socket and has two minutes on `master`, and the token of SonarQube Cloud belongs in neither.
- **D-2** `sonar.qualitygate.wait=true` makes the step wait for the quality gate (the scanner's own wait, 300
  seconds at most by its default) and fail with it.
- **D-3** A pull request is added to the queue by the GraphQL mutation `enqueuePullRequest`: `gh pr merge` asks for
  auto-merge, which the repository does not allow.
- **D-4** The job does not run outside `duq-ecosystem/duq`; a pull request from a fork has no secret, so its
  `analysis` is skipped. Not decided, not to be guessed: how a pull request from a fork is analysed.
- **D-5** The order: the automatic analysis is turned off and the job is merged in one sitting, through today's
  protection (a pull request without the job gets no analysis from then on, and is updated from `master`); then
  the required checks and the rule of the queue are changed together; then a pull request is passed through the
  queue. A failed pass turns the rule off and restores today's protection.
- **D-6** The analysis is given the coverage of the tests: `check` runs them with `-coverpkg=./... -coverprofile` and
  hands the profile to `analysis` as an artifact (`actions/upload-artifact`, `actions/download-artifact`). Without
  it the quality gate reads the coverage of new code as zero and fails. What is source, what is a test and where the
  profile is read are in `sonar-project.properties`.
- **D-7** `analysis` runs after `check` whatever its end, unless the run is cancelled: it needs the coverage, not the
  deployment. When the tests did not pass there is no coverage, and the step that fetches it fails the job.

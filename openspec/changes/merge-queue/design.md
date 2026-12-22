## Structure

- `.github/workflows/ci.yaml`, job `check`: its last step on the event `pull_request`, `Code analysis`, asks the
  GitHub API for the check runs of the head commit of the pull request named `SonarCloud Code Analysis`
  (`gh api repos/{repo}/commits/{sha}/check-runs`, the token of the job with `checks: read`), waits until one is
  completed, and fails unless its conclusion is `success`. It runs on no other event.
- The pipeline already runs on `merge_group` and takes `BASE` from the group (the change `pipeline-trust`); this
  change adds nothing to that.
- The ruleset `master` (the repository's settings): the rule `merge_queue` with `merge_method` `REBASE`,
  `grouping_strategy` `ALLGREEN`, `min_entries_to_merge` 1, `min_entries_to_merge_wait_minutes` 0,
  `max_entries_to_build` 5, `max_entries_to_merge` 1, `check_response_timeout_minutes` 30 (the limit of the job
  `check`). Read: docs.github.com, "Managing a merge queue" and the REST API of repository rules.

## Decisions

- **D-1** The wait for the analysis is a poll of the GitHub API every 5 seconds, bounded by the job's own timeout:
  the API offers no call that waits. On the pull requests of 22.12 the analysis reported within a minute of the
  push, before the job's other steps ended, so the step adds one request.
- **D-2** The step is the last of the job, so a pull request whose own checks fail says so first.
- **D-3** A pull request is added to the queue by the GraphQL mutation `enqueuePullRequest`: `gh pr merge` asks for
  auto-merge, which the repository does not allow.
- **D-4** Known and accepted: the step lives in the workflow a pull request can change, as every step of `check`
  does. The analysis of `master` after the merge stays the application's own and is not gated.
- **D-5** The order of the settings: the step and its permission are merged first, through today's protection; then
  the required checks and the rule of the queue are changed together; then a pull request is passed through the
  queue. A failed pass turns the rule off and restores today's protection.

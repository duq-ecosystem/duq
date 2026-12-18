## MODIFIED Requirements

### Requirement: Image is built before the tests
The pipeline SHALL build the image of the commit, tagged with the full commit hash, for its publication and
deployment. The tests SHALL use no image and no container.

#### Scenario: Pipeline: image is built before the tests
- **WHEN** the pipeline runs on a commit with hash `H`
- **THEN** its log shows the step `Build the image of the commit` building `ghcr.io/duq-ecosystem/duq:H`, and the
  step `Tests` starting no container

### Requirement: Every change is checked by one pipeline
On every push to `master` and every pull request the pipeline SHALL run on a clean GitHub-hosted runner: the linter;
the message contract checks; the vulnerability scan; all tests, which are unit tests, under the race detector; strict
OpenSpec validation; a secret scan of the git history. It SHALL fail when any of them fails and SHALL NOT call a
model provider or Telegram.

#### Scenario: Pipeline: passing push is green
- **WHEN** a commit that satisfies every check is pushed to `master`
- **THEN** the pipeline run is green and its log shows each check executed

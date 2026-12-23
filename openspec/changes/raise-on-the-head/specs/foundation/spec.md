## MODIFIED Requirements

### Requirement: The pipeline releases a commit by a pull request of its own
After a push to `master`, with no release pull request open, the pipeline SHALL take, on the head `master` has then,
the first commit of a released type after the one the last release named, and open, as the project's GitHub App, the pull request of the branch
`release`: one commit `chore(release): <version>` that writes `VERSION` and `internal/version/notes/<version>.md`,
the taken commit's note, and names that commit in the trailer `Released`. The pipeline SHALL put it into the merge
queue.

#### Scenario: Pipeline: A merged fix is released without anybody's action
- **GIVEN** `master` on the version `0.3.0.0`
- **WHEN** a pull request with the commit `fix(some-change): a sentence`, whose body is one line, is merged
- **THEN** the job `raise` of the push opens the pull request `chore(release): 0.3.0.1`, whose commit writes
  `0.3.0.1` into `VERSION`, that line into `notes/0.3.0.1.md`, and has the trailer `Released` with the hash of the fix
- **AND** the queue merges it, and the job `release` of that push creates the tag and the GitHub release `0.3.0.1`
  with that line as its notes

#### Scenario: Pipeline: A release merged beside another push is not released twice
- **GIVEN** a push to `master` whose job `raise` runs once the release pull request of an earlier commit was merged
  after that push
- **WHEN** the job looks for the commit that waits
- **THEN** it reads the version of that release, and opens no second pull request of it

### Requirement: A pull request reaches master through a merge queue

A pull request SHALL reach `master` only through the merge queue, merged by rebase once the required checks pass on
its merge group. The job `analysis` SHALL run the analysis of SonarQube Cloud of every pull request of a branch of
this repository and of every push to `master`, ended by the next push, and fail when the quality gate fails. The
analysis of a push SHALL read the coverage of the run of its merge group. A pull request of a fork SHALL NOT be analysed.

#### Scenario: Pipeline: A pull request is analysed by the pipeline

- **WHEN** a pull request of a branch of this repository is opened or pushed to
- **THEN** its job `analysis` runs the analysis and ends as the quality gate does, and the pull request shows the
  analysis of SonarQube Cloud

#### Scenario: Pipeline: A pull request reaches master through the queue

- **WHEN** a pull request whose checks passed is added to the merge queue while `master` has moved since its branch
  was cut
- **THEN** it is merged into `master` by rebase without its branch being updated by hand, after the required checks
  passed on its merge group

#### Scenario: Pipeline: Master is analysed with the coverage of its merge group

- **WHEN** the merge queue pushes a commit to `master`
- **THEN** the job `analysis` of that push downloads the artifact `coverage` of the run of the event `merge_group`
  of that commit, and ends as the quality gate does

#### Scenario: Pipeline: A pull request of a fork is not analysed

- **WHEN** a pull request whose branch is of another repository is opened
- **THEN** its job `analysis` is skipped and its job `check` runs

#### Scenario: Pipeline: The analysis of an older push is ended by the next

- **WHEN** a commit is pushed to `master` while the analysis of an earlier push runs
- **THEN** that analysis is cancelled, and the one of the new push ends as the quality gate does

## Context

Four facts of `master` decide the design.

- The published image is built by `docker build --build-arg BUILDER="$CI_IMAGE"` in the job that also runs every
  check inside that image with the Docker socket mounted. `$CI_IMAGE` is resolved from the tag
  `duq-ci:<hash of the inputs>`, which the workflow `environment` pushes again at every push to a branch.
- `compose.Host.Environ` is the whole environment of `duq install`. Docker Compose interpolates a variable from the
  shell environment before the `.env` of the project directory; `configuration.current` prefers the existing `.env`.
- `compose.answer` reads the exit status 1 as "no". `docker compose run` ends with the status of the container's
  command, and with 1 for an error of its own.
- `configure` replaces `compose.yaml` first and `.env` last, with every check between them; the step `Node` copies
  `duq-node` with `docker compose cp`, which writes in place.
- The job of `master` took 1:29, 1:33, 1:55, 1:58 and 1:59 in its five last runs (the jobs API of GitHub, 22.12.2026):
  14 to 19 s for the step `Environment`, 5 to 7 s for the build of the image, 31 to 47 s for the tests, 3 to 11 s for
  the publication, 11 to 13 s for the deployment. Its limit is two minutes.

## Goals / Non-Goals

**Goals:** a limit of the checks that cannot stop a deployment; a pipeline that checks a merge group; one source
of every variable of the
stack; a status that cannot be confused with a failure of Docker; files of an installation replaced whole and
together; one place of the shared names; less code.

**Non-Goals:** a mechanism of trust for the registry; a job that builds the environment image on `master`; a
parallel job; another limit than two minutes for the job `check` of a push; a new action, cache or artifact; a test of the deployment; a test that reads a file's text; any change of
what the owner is asked.

## Decisions

### D-1 The registry gets no mechanism of trust

Decided by the lead. That a workflow of a branch can write the packages `duq`, `duq-ci` and `duq-ci-cache` is no
defect of this repository: its packages are written only by those who may write the repository, the owner and his
agents, who merge and deploy anyway, and "The `GITHUB_TOKEN` has read-only permissions in pull requests from forked
repositories"
(<https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows>, `pull_request`).
So nothing is added: no secret, no token, no attestation, no setting of a package, no digest kept in a file. The
environment image is built as on `master`: the workflow `environment` of a branch builds and pushes it and copies
the upstream images; the run of `master` pulls it and fails at once, saying that the change goes to a branch first,
when it is not there. The action `.github/actions/environment` and the permissions of `ci.yaml` stay as `master`
has them.

### D-3 The limit of the checks stops no deployment

**The fact.** The run 50968560235 of `master` (22.12.2026) was stopped by the limit of its job 13 s into the step
`Deploy`: the checks were cold after a large change (`Environment` 15 s, the contract 12, the linter 20, the tests
45), the image was already published, and the run started again deployed. One limit over the checks and the
deployment lets slow checks end a deployment in its middle.

**The split.** The step `Deploy` moves, unchanged, to the job `release` and is its first step after the checkout;
the step `Release` follows it. `release` already runs only after a green `check` of a push to `master` of this
repository, takes the environment `production`, whose secrets the deployment reads, and runs one at a time in the
group `release`; so no job is added. Its limit is its own two minutes, which start when a runner took it: the
deployment took 11 to 13 s in the five last green runs and the release 4 to 6 s. The job `check` ends with
`Publish`, and its two minutes bound the checks and the publication. Its group `deploy-production` goes, for it
deploys nothing: two pushes are checked at once, the deployments wait for each other in the group `release`, and
the step `Deploy` already ends without deploying when `master` has moved past its commit, so an older commit is
never deployed over a newer one. The pipeline of a push to `master` is thus two jobs, one after the other.

**`Publish` stays in `check`.** The product is built before the tests and the tests of `test/compose` run on it; it
exists on the runner of `check` alone. To publish it from another job it would have to be built again there (the
environment image pulled, 13 to 19 s, and the build, 5 to 7 s), and the published image would no longer be the one
the tests ran on. A `docker push` that the limit stops leaves no tag `<commit>`, or the whole image: the registry
names a manifest only after every layer of it arrived. `check` is then cancelled, `release` skipped, nothing
deployed. So the limit can fall inside `Publish` and harm nothing; it can no longer fall inside `Deploy`.

**What the split costs, and the time of a usual push.** From the five last green runs of `master` (the jobs API,
22.12.2026). Today: a runner starts 8 to 20 s after the push, the job takes 1:29 to 1:59 with the deployment, and
production holds the commit 1:39 to 2:08 after the push. After the change: the job `check`, without the deployment
of 11 to 13 s, takes 1:16 to 1:48; the job `release` starts 7 to 15 s after it ended (measured between the two
jobs of those runs) and takes 15 to 21 s, its start and checkout about 2 s, the deployment 11 to 13 s and the
release; production holds the commit 9 to 17 s later than today, 1:48 to 2:25 after the push. GitHub enforces a
limit of a job and of a step
(<https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax>, `jobs.<job_id>.timeout-minutes`)
and none of a run, so what is enforced is two minutes of `check` and two of `release`; question 1 of the proposal
puts the time from the push to the owner.

**A deployment that is stopped, and the next one.** The limit of `release`, a lost connection or a cancelled run
can still stop a deployment. Read in `internal/install/deploy.go`, `internal/install/install.go` and
`internal/install/compose`: `Deploy` pulls the image of the commit, takes `duq` out of it into a file beside the
program and renames it over the path (D-7), runs that program's `install` with the image of the commit, and reads
the version off the core and the node. `install` replaces `compose.yaml` and `.env` whole, one right after the
other, after every check of the configuration (D-7), and runs `docker compose up -d --wait`. Each step brings the
installation to the commit whatever it finds, and none adds to what an earlier run left: a pull of a pulled image,
a rename over the same program, the same two files, an `up` of a stack that is up. So `duq deploy <commit>` is safe
to repeat. A stopped one leaves each of the four files whole, old or new, and the stack on the image the `.env` at
that moment names, or between the two while `up` runs, and no container of `CopyProgram`. The next deployment, of the same commit by the job `release` run again or of a later commit by its
push, runs every step from the first and ends with the version read off the core and the node.

### D-4 The reaper is not started

`TestMain` of `test/integration` sets `TESTCONTAINERS_RYUK_DISABLED=true` with `os.Setenv` before the first call of
the library, which reads its configuration once (`internal/config/config.go` of `testcontainers-go` v0.45.0, read in
the module's source; documented at <https://golang.testcontainers.org/features/configuration/> and
<https://golang.testcontainers.org/features/garbage_collector/>). The test already terminates its container in a
`defer`. The variable has one place, the test itself, so a laptop and the pipeline behave alike. The lines of
`environment.yaml` that read `ReaperDefaultImage` and copy it, and `TESTCONTAINERS_HUB_IMAGE_NAME_PREFIX` of
`in-environment`, served the reaper alone and go.

### D-5 The machine's variables

`cmd/duq/install.go` builds `compose.Host.Environ` by one function, `machineEnvironment(environ []string) []string`:
the lines of `environ` whose name has neither the prefix `DUQ_` nor `COMPOSE_`. `compose.Host.run` is unchanged: it
gives a program `Environ` and the lines it is called with (`DUQ_IMAGE=<image>` from `install.Deploy`, `HOME=<home>`
from the installer of a runtime). The installer itself still reads its own environment for its answers
(`Options.Env`), which is the requirement `Values of the environment are not asked`.

The two prefixes are the names Compose itself gives a meaning to. Read in
<https://docs.docker.com/compose/how-tos/environment-variables/variable-interpolation/>: a value of the shell takes
precedence over the `.env` of the project directory; and in
<https://docs.docker.com/compose/how-tos/environment-variables/envvars/>: the variables `COMPOSE_*` change the
behaviour of Compose from the shell or from `.env`.

`cmd/duq-node/switch.go` then starts `duq switch` with the node's own environment (`cmd.Env` unset): `duq switch`
reads the engine from its argument and everything else from `.env`, and its Compose gets no variable of Duq.
`switchEnvironment`, the lookup of the type `installation` and the integration test
`TestTheSwitchIsGivenOnlyTheHomeDirectoryAndThePath` go.

*Alternative rejected:* the list of names of `.env.example`. It would pass the channel's credential
(`DUQ_TELEGRAM_BOT_TOKEN`), which `.env.example` does not hold, to every program.

### D-6 The status 3

`programs.StatusNo = 3`. `cmd/duq/main.go` ends a `--status` that answers no with it (`errStatus`);
`compose.answer` returns false for it alone. 3 is what `systemctl is-active` answers for "not active" (LSB). It is
none of the statuses Docker gives a meaning to: `docker run` ends with 125, 126 or 127 for its own failures and else
with the status of the command (<https://docs.docker.com/engine/containers/run/>); `docker compose run` returns the
container's status and 1 for its own error, 130 for an interrupt (`cmd/compose/run.go`, `cmd/compose/compose.go` of
<https://github.com/docker/compose>, read in the source); a Go program that panics ends with 2
(<https://pkg.go.dev/runtime>).

`cmd/duq/pair.go` wraps the status in `interrupted(ctx, …)` as every other command that can wait does.

### D-7 The files replaced together, the programs by one function

`configure` computes the text of `.env` (the questions, `text`, every check) and only then calls `replace` for
`compose.yaml` and `replace` for `.env`, adjacent. `Machine.CopyProgram(ctx, stderr, image, name, path)` takes the
name of the program and the stream its commands' standard error goes to; `install.Deploy` calls it with `duq` and its
own standard error, the step `Node` with `duq-node`, the `DUQ_IMAGE` of the `.env` just written and the step's
standard error, in place of `Stack.Compose("cp", …)`. Its container is named for the copy, `duq-copy-` and
`rand.Text()` of `crypto/rand`, before `docker create --name` starts, and `docker rm --force` of that name runs on
every path with a context that is not cancelled (`context.WithoutCancel`): a Ctrl-C during `docker create`, whose
daemon may have created the container when the command is stopped, or during `docker cp` leaves no container;
`--force` ends with 0 when no container of the name was made. `scripts/install.sh` copies to `"$DUQ_DIR/duq.new"`
and runs `mv -f` over `"$DUQ_DIR/duq"`; POSIX `rename` replaces the path whole.

### D-8 The flag `--dir` goes

`duq install` takes the install directory from `program.installDir()`, as `duq switch` and `duq deploy` do.
`install.sh` runs `"$DUQ_DIR/duq" install`; `install.Deploy` runs `install` without the flag.

### D-9 The stack test, kept by its measured time

One test of `test/compose`, in the existing file's manner: a temporary directory with `deploy.Compose` and a `.env`
of `exampleEnvWith` (the built image, a unique project, free ports, the first engine adapter of the registry with a
runtime, the test's own executable file as `DUQ_ENGINE_RUNTIME`, and what of `.env` makes Compose start the
service `engine`), then `docker compose
up -d --wait postgres engine`, then `docker compose ps --format json`, then `docker compose down --volumes`, also in
`t.Cleanup`. Waiting is Compose's own `--wait`, which the boundaries allow. It runs no `duq deploy` and reads the text
of no file of the stack. The core is not started: it stops without a credential the platform accepts and without an
owner, and a test that answered for the platform would name an adapter.

The test starts these two services and no other. A service that publishes a port of the machine is not started on
a runner, which does not keep the machine's ports free; the production installation verifies the whole stack by
`Stack starts from the example configuration`.

**The measure.** On the runner of the pull request, five runs with the test: the test took 3.86 to
4.51 s, the job 1:26 to 1:52, where the slow runs built steps a run of `master` does not. The last green run of
`master` took 94 s of steps (Environment 13, contract 4, linter 6, scan 4, secrets 3, image 7, tests 41, publish 3,
deploy 13), the publication and the deployment included; the test's 4 to 5 s fit in it. The numbers are written in
the pull request.

### D-10 One place of the shared names

`internal/programs` is constants and one function, importing the standard library only:

- `Credential`, `Pair`, `Login`, `Node`, `Install`, `Switch`: the names of the commands the installer runs;
- `StatusFlag` (`status`), `NameFlag` (`name`), `EnvFileFlag` (`env-file`);
- `StatusNo` (3), `StatusInterrupted` (130, today `install.InterruptedStatus`);
- `HealthPath` (`/health`, today `api.HealthPath`) and `NodePath(name string) string` (`/nodes/<name>`).

Importers: `cmd/duq` (the table of commands, the flags, the statuses), `cmd/duq-node` (`install`, `env-file`),
`internal/install` (the commands it asks a stack and a machine for, the two paths of `Deploy`),
`internal/install/compose` (the two statuses, the flag of a status), `internal/api` (its two routes). A row of
`docs/architecture.md` `A-2`, of `AGENTS.md` and one strict rule of `.golangci.yaml` are added for it.

The names of variables stay where they are: `deploy/.env.example` is their one list, a program reads its own by the
`env` tags of its struct, and the installer's `key*` constants name the lines it computes.

### D-11 Code that goes

- `exitError`: `Host.run` wraps the `*exec.ExitError` as it is; `answer` and `ended` read `ExitCode()` through
  `errors.As`.
- `duq switch`: `cmd/duq/switch.go` builds `install.SwitchOptions` from `p.home()` and
  `compose.Stack{Host: p.host(dir)}`, without `installation`, which measures a terminal and builds a screen, a
  machine and the channels a switch does not use.
- `--external-id`: the flag, `pairByIdentifier` and `pairing.OwnerByIdentifier` with their tests. `withOwner` of
  `test/compose` and `TestCtrlCAtTheKeyQuestionOfTheInstallerPrintsOneLine`, its one user, go.
- `pairer`: `program.pair` builds the channel inside `withStore` and reads the adapter's `Texts` itself; the struct of
  five fields and `program.pairing` go.
- The store: one method `program.withStore(ctx, func(database) error) error` opens the store as the core does at its
  start (the migrations applied), calls and closes; the credential's status and its keeping, the node's key, the core
  and the pairing call it. Two places keep their own opening: `paired`, the status of `duq pair`, asks the database
  the core has prepared and applies no migration, which `withStore` would; and `configuredEngine` of
  `cmd/duq/login.go` opens the store only for an engine whose sign-in it keeps and returns its closing to two
  commands, in a file the change does not restructure.
- The plain screen: one method `(*Plain).until(ctx, prompt, accept)` asks again while `accept` refuses and prints
  the line `accept` returns when it returns one; `plainSignIn.Ask`, `Plain.Choose` and `Plain.Ask` call it.
  `For`, `ForPairing` and `ForSignIn` keep their own `if`: a shared choice needs an interface of both screens and
  two methods, more than the three `if`s it would replace.
- `.github/ci/in-environment`: `--env GITHUB_SHA`, which no step that uses the shell reads.

### D-11a The linter's rules stay one a package

Decided by the owner. Each of the eleven doubles keeps its rule `<port>-double` and each of the four adapters of
Postgres its rule `<port>-postgres`, allowing only what `AGENTS.md` names for that package. A rule shared by the
doubles would let every double import `internal/engine/adapter`, `internal/engine/process` and the terminal
emulator, which one double each needs; a rule shared by the adapters would give all four the sealing of
`internal/secrets/postgres` and the ports of the others. The rule `unnamed` keeps its list of paths, one line a
package another rule names, and no pattern such as `!**/internal/**/*test/*.go`: with the pattern a new directory
ending in `test` would be left out of `unnamed` and, having no rule, would import anything. The only new rule of
this change is `programs` (D-10).

### D-12 The merge queue

Read in "Managing a merge queue"
(<https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue>):
a workflow that reports a required check must also be triggered by `merge_group`, or the check is never reported and
the merge fails; the queue makes temporary branches with the prefix `gh-readonly-queue/{base_branch}`, whose commit
is another than the pull request's; the setting "Status check timeout" is how long the queue waits for the check
before it counts it as failed. Read in "Events that trigger workflows"
(<https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows>, `merge_group`):
the one activity type is `checks_requested`, and `GITHUB_SHA` and `GITHUB_REF` are the commit and the ref of the
merge group. The page of the webhook payloads
(<https://docs.github.com/en/webhooks/webhook-events-and-payloads>, `merge_group`) names the object `merge_group`
without its fields; they are listed in the schema of the payload that `octokit/webhooks` publishes
(`payload-schemas/api.github.com/merge_group/checks_requested.schema.json`): `head_sha`, `head_ref`, `base_ref`, and
`base_sha`, the commit the group is built on.

- `ci.yaml`: `on.merge_group.types: [checks_requested]` beside `pull_request`. Every expression that asks for a
  push stays as it is, so a merge group is treated as a pull request: no environment `production`, no secret,
  `PUBLISH` false, the step `Publish` and the job `release` skipped, the mode `load` of the environment image, the
  limit of 30 minutes. The owner sets the queue's "Status check timeout" no lower than that.
- `BASE`: `github.event.before` for a push, `github.event.merge_group.base_sha` for a merge group,
  `github.event.pull_request.base.sha` otherwise.
- `environment.yaml`: `gh-readonly-queue/**` joins `master` in `branches-ignore`. The copies of upstream images a
  group needs were made by the pushes of its pull requests' branches.

**The second run.** When the group's check is green the queue pushes to `master`, and that push starts the pipeline
of `master`, which runs every check again before it publishes and deploys. Neither page gives a way to carry the
result of a merge group over to that push, so none is added. The owner's two minutes are counted, as before, from
the push to `master` to production, and are unchanged; from the moment a pull request enters the queue to
production it is the time of the group's run, about a minute and a half without the publication and the deployment,
plus those two minutes.

## Structure

### Packages and files

| Path | Change |
|---|---|
| `.github/workflows/ci.yaml` | the step `Deploy` in the job `release`, and `check` without its group (D-3); `merge_group` and `BASE` (D-12) |
| `.github/workflows/environment.yaml` | the reaper's lines go; no run for `gh-readonly-queue/**` (D-4, D-12) |
| `.github/ci/in-environment` | two `--env` lines go (D-4, D-11) |
| `internal/programs` (new) | the shared names (D-10) |
| `internal/install` | `configure` replaces the two files together; the step `Node` calls `CopyProgram`; `Deploy` without `--dir`; names from `internal/programs`; `InterruptedStatus` goes |
| `internal/install/compose` | `CopyProgram` by name; `answer` for 3; `exitError` goes |
| `internal/install/screen` | one loop of the plain screen; `For`, `ForPairing` and `ForSignIn` keep their three separate `if`s |
| `internal/api` | the routes from `internal/programs`; `HealthPath` goes |
| `internal/pairing` | `OwnerByIdentifier` goes |
| `cmd/duq` | `machineEnvironment`; no `--dir`; `errStatus` with 3; `pair --status` interrupted; `withStore`; `pairer` and `--external-id` go; `switch` without `installation` |
| `cmd/duq-node` | the cause of `os.Stat`; `switchEnvironment` goes |
| `scripts/install.sh` | copy beside and `mv -f`; no `--dir` |
| `deploy/.env.example` | `DUQ_ENGINE_URL` empty; one comment that names `DUQ_DIR` and the credential's variable |
| `.golangci.yaml` | the rule `programs` and its line in `unnamed`; nothing else (D-11a) |
| `test/compose` | the stack test (D-9); the test of the key question and `withOwner` go; no `--dir` |
| `test/integration` | the reaper disabled in `TestMain`; the test of the switch's environment goes; `coreEnv` gives `DUQ_ENGINE_URL` itself |
| `AGENTS.md`, `docs/architecture.md`, `README.md` | the rows of the changed paths, `internal/programs` in `A-2`, the status 3 where the 1 is told |

### What depends on what

```
cmd/duq ──────────► internal/install ─────► internal/programs ◄──── internal/api
   │                      ▲                        ▲
   └─► internal/install/compose ───────────────────┤
cmd/duq-node ──────────────────────────────────────┘
```

`internal/programs` imports nothing of this module. Nothing new imports `internal/install`.

The pipeline of a push to `master` is two jobs, one after the other: `check`, then `release` when `check` is green.

### Estimated working lines

Tests and the files of this change are not counted.

| Task | Added | Removed |
|---|---|---|
| 1.7 the deployment in the job `release` | 1 | 4 |
| 1.6 the merge group | 4 | 1 |
| 1.5 the reaper | 0 | 11 |
| 2.1 `internal/programs` and its users | 30 | 6 |
| 2.2 to 2.4 the status 3 and the interrupted status | 3 | 3 |
| 2.5, 2.6 the machine's variables | 8 | 14 |
| 2.7 the two files together | 3 | 3 |
| 2.8 the programs by one function | 6 | 4 |
| 2.9 `--dir` | 1 | 9 |
| 2.10 `duq-node install` names the cause | 3 | 1 |
| 2.11 `.env.example` | 3 | 0 |
| 3.1 `exitError` | 3 | 8 |
| 3.2 `duq switch` | 3 | 5 |
| 3.3 `--external-id` | 0 | 38 |
| 3.4 `pairer` and `withStore` | 10 | 32 |
| 3.5 the one loop of the plain screen (the three `if`s of `For`, `ForPairing` and `ForSignIn` kept) | 6 | 25 |
| 3.6, 3.7 the linter's rules as they were, and `in-environment` | 0 | 1 |
| **Total** | **84** | **165** |

**Measured** on the pull request against `master`, the same lines counted, by the files they are in. The estimate
above was by task. `internal/programs` is larger than its share of 2.1 estimated; the linter keeps its rules per
package (D-11a), so 3.6 removes nothing there. The row of `.github` was counted with the jobs `image` and
`refresh`, which task 1.1 takes out again; it is counted anew for the description of the pull request.

| Part | Added | Removed |
|---|---|---|
| `internal/programs` (2.1) | 20 | 0 |
| `cmd/duq` (2.1 to 2.5, 2.9, 3.2 to 3.4) | 101 | 137 |
| `cmd/duq-node` (2.1, 2.6, 2.10) | 14 | 18 |
| `internal/install`, `internal/install/compose` (2.1, 2.7, 2.8, 3.1) | 31 | 34 |
| `internal/install/screen` (3.5) | 24 | 21 |
| `internal/api`, `internal/pairing` (2.1, 3.3) | 4 | 7 |
| `.golangci.yaml` (2.1) | 13 | 0 |
| `.github` (1.1 to 1.6, 3.7) | 91 | 47 |
| `scripts/install.sh`, `deploy/.env.example` (2.8, 2.9, 2.11) | 5 | 4 |
| **Total** | **303** | **268** |

The working Go lines of the touched packages go from 2852 to 2829.

## Risks / Trade-offs

- The deployment in the job `release` reaches production 9 to 17 s later → the price of a limit that stops no
  deployment (D-3); question 1.
- Slow checks still fail a push at two minutes → nothing is published or deployed by it; the job run again, or
  the next push, deploys.
- A pull request that changes an input builds its image in each run until its branch has pushed it → its limit is 30.

## Migration Plan

One pull request. The production installation needs no step: the deployed `duq` writes the same four files. A script that read the
exit status 1 of a `--status` reads 3; the repository has none besides the installer.

## Open Questions

The three questions of the proposal, each with its recommended answer, which this design follows.

## Why

The directory keeps its name; what the change is now: **the pipeline that cannot cut a deployment, and the
installer's one source of a variable.** It adds no mechanism of trust to the registry.

One limit of two minutes bounds the checks, the publication and the deployment of `master` together, so slow checks
end a deployment in its middle. The pipeline does not run for a merge group. No test starts the stack on the real
Docker Compose. The installer starts Docker Compose with its whole environment, and Compose prefers that
environment to `.env`, while the installer prefers `.env`: the two can disagree on a variable. A status command
that Docker could not run ends with 1, which the installer reads as "no". `compose.yaml` is replaced before the
configuration is checked, and the node's program is copied in place, so a deployment that is cut leaves an
installation of two versions. The names the installer and the programs it starts agree on are written twice.

## What Changes

- **The limit of the checks stops no deployment.** The step `Deploy` leaves the job `check` and becomes the first
  step of the job `release`, which follows a green `check` and has two minutes of its own; a deployment takes 11 to
  13 s of them. On 22.12.2026 the limit of `check` stopped a run of `master` 13 s into `Deploy`, after cold checks.
  The two minutes of `check` now bound the checks and the publication. The step `Publish` stays the last step of
  `check`: the image the tests ran on exists on that runner alone, and a push that is stopped leaves no tag, so
  nothing is deployed. A deployment is safe to repeat, and the next one repairs one that was stopped. The group
  `deploy-production` of `check` goes. **BREAKING** for the time: the second job costs a usual push 9 to 17 s.
- **The environment image stays as `master` has it.** The workflow `environment` of a branch builds and pushes it
  and copies the upstream images; the run of `master` pulls it and fails at once when it is not there.
- **The merge queue.** `ci.yaml` also runs for the event `merge_group`, as for a pull request, and reports the
  required check on the commit of the group; such a run publishes and deploys nothing. The workflow `environment`
  does not run for the queue's branches `gh-readonly-queue/**`. The push to `master` that the queue makes runs the
  pipeline of `master` whole, checks included.
- **The stack on the real Docker Compose.** `test/compose` runs `docker compose up -d --wait` for Postgres and the
  service `engine`, and sees them healthy; measured on the runner, the test takes 4 to 5 s. It starts no other
  service; the production installation verifies the whole stack.
- **The reaper.** The integration tests start their Postgres without the test library's reaper, whose image was the
  one image the repository did not name by digest; the lines of the workflow `environment` that copied it go.
- **The installer's programs.** Every program the installer starts is given the machine's variables only, never one
  that starts with `DUQ_` or `COMPOSE_`: Compose reads the stack's variables from `.env` alone. The node's switch
  therefore needs no environment of its own, and `switchEnvironment` goes with its test.
- **The status.** A `--status` that answers no ends with 3, a status Docker and Docker Compose do not end with;
  the installer reads 0 as yes, 3 as no, and every other end, the 1 of Docker included, as an error. A
  `duq pair --status` stopped by a signal ends as an interruption. **BREAKING** for a script that reads the 1.
- **The files of an installation.** `compose.yaml` and `.env` are replaced one right after the other, after every
  check of the configuration. `duq` and `duq-node` are both taken out of the image and renamed over their path, by
  one function of the installer and by the same two commands of `install.sh`. A deployment that the limit of the job
  cuts therefore leaves every file whole, the old one or the new one, and the next deployment completes it.
- **One place of the shared names.** The package `internal/programs` holds the names of the commands, the flags, the
  two exit statuses and the two HTTP paths that the installer, `duq`, `duq-node` and `internal/api` share.
- **Less code.** The flag `--dir` (the install directory is the directory of the program, as for `duq switch` and
  `duq deploy`); the type `exitError`; `duq switch` built without a screen and a machine; the flag
  `duq pair --external-id` with `pairing.OwnerByIdentifier`; the struct `pairer`; the repeated opening of the store
  in the commands; the three loops of the plain screen as one; `GITHUB_SHA` and the Docker Hub prefix of
  `.github/ci/in-environment`.
- **Small corrections.** `duq-node install` names the system's error for an `--env-file` it cannot examine.
  `.env.example` holds `DUQ_ENGINE_URL` empty, for the engine adapter is the one source of its address, and names in
  a comment `DUQ_DIR` and the variable of the channel's credential, which the install command reads and never
  writes.

## What is stored

Nothing new in the database, in an installation, in the configuration of Duq or in GitHub. An installation stays
the four files of the install directory; what changes is how they are replaced.

## What is deliberately absent

- No mechanism of trust for the registry: no secret, no token, no attestation, no setting of a package, no digest
  of the environment image kept in a file. Only those who may write the repository can write its packages, and they
  merge and deploy anyway; "The `GITHUB_TOKEN` has read-only permissions in pull requests from forked repositories"
  (<https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows>).
- No job that builds or refreshes the environment image in the pipeline of `master`: a branch builds it, as today.
- No parallel job: the jobs `check` and `release` run one after the other.
- No shared linter rule for the doubles or for the adapters of Postgres, and no pattern in the rule `unnamed`: each
  double and each adapter keeps a rule of its own with what `AGENTS.md` names for it, and `unnamed` names every
  package it leaves out by its path, so a new directory ending in `test` without a rule fails the linter.
- No timer made by hand, and no bound of the whole run: GitHub gives a limit to a job and to a step, and none to a
  run of several jobs.
- No enabling of the merge queue: it is a ruleset of the repository, set by the owner, and no file. The required
  check of SonarCloud is not part of this change either.
- No skipping of the checks at the queue's push to `master`: the documentation of the merge queue names no way to
  reuse the checks of a merge group, and none is made here.
- No cache, no artifact and no new GitHub Action.
- No test that answers for the channel's platform, no test of `duq deploy`, and none that reads the text of
  `compose.yaml`, `.env.example` or `install.sh`.
- No check that a constant of the installer names a variable of `.env.example`, and no Go constant for a variable's
  name: a struct tag is a literal, and `.env.example` stays the one list of the variables.

## Findings of the review and what became of them

| Finding | State on `master` | In this change |
|---|---|---|
| 14 `duq-node install` hides the cause; `pair --status` not interrupted; the switch inherits the environment | holds | corrected; the third by the installer's programs |
| 17 the product is built in an image a branch overwrites; `packages: write` on a pull request | holds | withdrawn by the lead as no defect here: the packages are written only by those who may write the repository; a pull request of a fork has a token that reads |
| 18 the reaper's image by tag | holds | the reaper is not started |
| 19 the 1 of Docker read as "no" | holds | the status 3 |
| 20 Compose and the installer prefer different sources | holds | the machine's variables only |
| 21 `compose.yaml` before the checks; the node copied in place; the limit ends a deployment | holds | the first two corrected; a cut deployment leaves whole files |
| 23 no test starts the stack | holds | the stack test of Postgres and the service `engine`; the whole stack on production |
| 26 names written twice | holds | `internal/programs` |
| 22 | refuted by the review itself | not taken |
| the step `Database and bus` in the spec | corrected by the open `structure-install` | not taken |
| the installer's `--external-id` by `DUQ_TELEGRAM_OWNER_ID` | the requirement is removed by the open `structure-install` and `install-app` | the flag and its function go |

Not taken, with the reason: `recorder.Unwrap` (no such method in the working code); the two phases of the core's
engine and the branch `does not serve` (`cmd/duq/engine.go`, the file of the change on the runtime's contract);
`notesSince` (changes a type of `internal/agent`); `environment.Parse` on a map (changes the signature every adapter
is built with); the four checks `Install == nil` (the open `structure-channel` requires `Install` to be nil for an
adapter the installer does not offer); the tests of `internal/provision`, of `cmd/duq/login_test.go`,
`engine_test.go` and `outside_test.go` (files of other changes).

## Open changes this one builds on

The MODIFIED requirements are written from the latest text, which for these is an open delta. This change is
archived after them.

- `structure-install`, `install`: `The installer signs the engine in`, `The package deploy and the install script`,
  `The port Stack of the installer`, `The ports Machine and Core of the installer`, `What install stores`. `The
  variables the installer reads and the flags of its commands` is removed for `The variables the installer reads and
  where its commands work`: its scenario `Pipeline: An install directory that is not absolute is refused` pinned the
  flag `--dir`.
- `structure-install`, `node-link`: `The node switches the engine at the core's request` is removed for `A node
  switches the engine when the core asks`: its scenario `Pipeline: The switch is given only the home directory and
  the path` pinned `switchEnvironment`; what it protected is now `A switch of the engine in the chat keeps the image
  of the installation`.
- `structure-core`, `foundation`: `The commands of duq are one table`.
- `structure-core`, `architecture`: `Every package has one strict import rule`.
- `structure-core`, `owner-identity`: `The pairing of the owner is three functions`, removed for `two functions`.
- `structure-engines`, `signin-terminal`: `The command duq login`.
- `claude-token-question`, `engine-claude`: `A token the CLI refuses in a step signs the Claude engine out`.
- `install-app` and `structure-install` both remove `The installer pairs the owner` and add a successor under
  different names; this change touches neither successor.

## Questions for the owner

1. **The two minutes are the job `check`, not the time from the push.** GitHub bounds a job and a step, never a
   run. In the five last green runs of `master` a runner started 8 to 20 s after the push and the job took 1:29 to
   1:59, the deployment included: 1:39 to 2:08 from the push to production. After this change the job `check`,
   without the deployment, takes 1:16 to 1:48 by the same runs; the job `release` starts 7 to 15 s after it and
   takes 15 to 21 s: 1:48 to 2:25 from the push to production, 9 to 17 s more than today. Two minutes from the
   push do not hold for the slow runs, today or after; what is enforced is two minutes of `check` and two of
   `release`. *To be confirmed by the owner in the pull request.*
2. **`duq pair --external-id`.** *Recommended:* the flag, its function and its requirement go. The test of
   `test/compose` that used the flag to make an owner, of Ctrl-C at the key question of the installer, goes with
   it: its scenario is verified on the production installation.
3. **`DUQ_DIR` and the credential's variable in `.env.example`.** *Recommended:* as comments, because `.env` holds
   exactly the variables of `.env.example` and no credential.

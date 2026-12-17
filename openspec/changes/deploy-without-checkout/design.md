# Design

## Context

Facts read in the code of `master`:

- `deploy/deploy.sh` checks its argument, changes to `$(dirname "$0")/..`, runs `git fetch origin master`,
  `git merge-base --is-ancestor`, `git merge --ff-only`, sources `.env`, and runs the checkout's `scripts/install.sh`
  with `DUQ_IMAGE=<repository>:<hash>`, `DUQ_DIR=$PWD` and standard input `/dev/null`; then `curl` checks `version` of
  `/health` and `/nodes/<DUQ_NODE_NAME>`. Its body is one function, read whole before `git merge` replaces the file, so
  the deployment logic that runs is that of the previous commit and the installer that runs is that of the new one.
- `scripts/install.sh` pulls the image, copies `/usr/local/bin/duq` out of it into the install directory and runs
  `duq install --dir <dir>`. `duq install` (`internal/install.Run`) writes `compose.yaml` from `deploy.Compose` and `.env`
  from `deploy.EnvExample`, pairs the owner, signs the engine in, runs `docker compose up -d --wait`, copies `duq-node`
  out of the core's container and runs `duq-node install`. `DUQ_IMAGE` of the environment wins over the existing
  `.env`, so a deployment writes the image of the deployed commit into `.env`.
- The install command of `README.md` therefore leaves in the install directory `compose.yaml`, `.env`, `duq` and
  `duq-node`, and no `deploy/deploy.sh`.
- The deployment account was prepared by hand once on the production server (archived change `foundation`, its
  Migration Plan): a system account `duq-deploy`; `/etc/sudoers.d/duq-deploy` with
  `duq-deploy ALL=(root) NOPASSWD: <checkout>/deploy/deploy.sh`; in `~duq-deploy/.ssh/authorized_keys` the deployment
  public key with `restrict,command="sudo -n <checkout>/deploy/deploy.sh \"$SSH_ORIGINAL_COMMAND\""`. Nothing in the
  repository makes or checks these; they lie outside the install directory, so a clean installation keeps them, and
  only the file they name disappears.
- The open change `release-versions` (PR 11) keeps the image of every green push to `master` under its commit hash,
  moves `latest` only on a release, and leaves the step `Deploy` and the deployment by commit hash as they are.

## Decisions

### D-1 The command `duq deploy`

`duq deploy <hash>` is a command of the program `duq`, in `cmd/duq/deploy.go`. It declares no flag, so it is not one of
the flag-parsed commands of `commands()`: `run` in `cmd/duq/main.go` hands the command `deploy` its arguments as they
are, without flag parsing, so that an argument starting with `-` is refused as a hash and not parsed as a flag; every
other command is parsed as now.

The arguments are refused unless there is exactly one and it is 40 characters of `0-9a-f`. A refusal writes
`duq: not a commit hash` to standard error and exits with 2 (`codedError`), before any file is read or any command
run.

### D-2 The install directory

The install directory is the directory of the running program: `os.Executable`, then `filepath.EvalSymlinks`, then
`filepath.Dir`. The forced command names the program by its absolute path in the install directory (D-6), and the
install command of `README.md` puts the program there, so no flag and no configuration names the directory.

### D-3 The deployment

`internal/install.Deploy(ctx, DeployOptions)` with the install directory, the hash, the environment, and the writers of
standard output and standard error; `cmd/duq` runs it inside `untilInterrupted`. In order; the first step that fails ends
it with the error `<command line>: <error>`, printed by `main` as `duq: …`, exit status 1:

1. Read `<dir>/.env` with `readEnv`. A missing file is an error (`open <dir>/.env: no such file or directory`): a
   directory without `.env` is not an installation.
2. The image is `DUQ_IMAGE` of `.env` up to its last `:`, then `:<hash>` — the rule `deploy/deploy.sh` applied with
   `${DUQ_IMAGE%:*}`.
3. `docker pull --quiet <image>`. An image of the hash exists only when a push of that commit to `master` passed its
   checks (requirement "Image is published from master"), so this is the check that the commit is of `master`; it
   changes nothing on the machine but Docker's image store.
4. Replace `<dir>/duq` with `/usr/local/bin/duq` of the image (D-4).
5. Run `<dir>/duq install --dir <dir>`, the new program, with the environment of `duq deploy` plus
   `DUQ_IMAGE=<image>`, standard input `/dev/null` (no terminal: an installation with a complete `.env` and an owner
   asks nothing, requirement "The installer writes the configuration"), and the standard output and standard error of
   `duq deploy`. A non-zero exit fails the deployment.
6. Read `<dir>/.env` again (the new installer may have changed it) and verify `GET http://127.0.0.1:<DUQ_HTTP_PORT>/health`
   and `GET http://127.0.0.1:<DUQ_HTTP_PORT>/nodes/<DUQ_NODE_NAME>`: each SHALL answer 200 with a JSON object whose
   `version` is the hash; otherwise the error is `GET <path>: status <code>` or `GET <path>: version <got>, want <hash>`.
   One request each, as the two `curl` calls did: `duq install` returned after `docker compose up -d --wait` and after
   `duq-node install`, which returns when the node is ready.

The deployment logic (steps 1–4 and 6) is that of the installed program, the previous commit; the installation (step 5)
is that of the deployed commit, with its `compose.yaml`, its `.env.example` and its upgrades of `.env`. That is the
split `deploy/deploy.sh` had.

### D-4 How the installed `duq` is updated

`docker create <image>`, `docker cp --quiet <container>:/usr/local/bin/duq <dir>/duq.<random>`, `docker rm <container>`,
mode `0755`, then `os.Rename` over `<dir>/duq`. The running `duq deploy` keeps executing its own file (the old inode);
writing into `<dir>/duq` in place would fail with "text file busy". The temporary file is created with
`os.CreateTemp` in `<dir>` so that the rename is atomic on one file system, and removed when a later command of this
step fails. These are the commands `scripts/install.sh` runs, with the rename added.

### D-5 The pipeline

The step `Deploy` of `.github/workflows/ci.yaml` is unchanged except the refusal probe:
`grep -Fx "duq: not a commit hash" "$RUNNER_TEMP/refusal"`. The comment above the step, if any, names `duq deploy`.

### D-6 The forced command and the sudoers rule

On the production server, once (Migration Plan):

- `/etc/sudoers.d/duq-deploy`, mode `0440`, checked with `visudo -c`:
  `duq-deploy ALL=(root) NOPASSWD: <dir>/duq deploy *`
- `~duq-deploy/.ssh/authorized_keys`, the deployment public key with
  `restrict,command="sudo -n <dir>/duq deploy \"$SSH_ORIGINAL_COMMAND\""`

`$SSH_ORIGINAL_COMMAND` reaches `duq deploy` as one argument, whatever it holds; `duq deploy` refuses anything but a
hash (D-1). `<dir>` and `<dir>/duq` are owned by root and written only by root (`scripts/install.sh`, `duq deploy`), so
the account cannot change the program it may run. These lines are not in the repository: they name the production
server's account and directory, and the pipeline that uses them deploys only the repository `duq-ecosystem/duq`.

### D-7 Tests

- `test/e2e/core_deploy_test.go`, black-box on the built `duq`: `duq deploy` with `id; reboot`, with no argument, with
  two hashes, with 39 characters, with 40 uppercase characters, and with `-h`: each exits with 2 and standard error
  `duq: not a commit hash`; the program's directory is unchanged. Scenario "Deployment refuses an argument that is not
  a hash".
- `test/compose/deploy_test.go`: the built `duq` copied into a temporary install directory with a `.env` whose
  `DUQ_IMAGE` is that of `deploy/.env.example`; `duq deploy` with 40 zeros, a hash no push of `master` has: exits with
  1, the last line of standard error is `duq: docker pull --quiet <repository>:000…0: exit status 1`, and `.env` and
  `duq` are unchanged byte for byte. Scenario "Deployment refuses a commit that is not on master". It pulls from
  the real registry, as the stack's tests already do.
- `test/e2e/deploy_test.go` and its helpers `git`, `deployCheckout`, `runDeploy` are removed with `deploy/deploy.sh`.
- The whole path is verified by the pipeline on the production server (scenarios "Pipeline: green push is deployed",
  "Pipeline: deployment key runs nothing but a deployment") and by the scenarios "Deployment leaves the install
  directory on the commit" and "An installation by the install command is deployed" there: an image of an unpublished pull request cannot be pulled, so no test of a pull request
  runs it.

### D-8 Documents

- `docs/architecture.md`, A-9: "production is deployed by the fixed commands of `deploy/deploy.sh`" becomes
  "production is deployed by `duq deploy <commit>`, a command of the program the installation already holds; the
  deployment key can run nothing else".
- `AGENTS.md`: the row of `cmd/duq` lists `duq deploy`; the row of `test/e2e` no longer names `deploy/deploy.sh`; the
  row of `deploy/deploy.sh` is removed; the row of `internal/install` names the deployment.

### D-9 Interplay with `release-versions`

The install command of `README.md` installs `latest`. Under `release-versions`, `latest` is the latest release, so a
clean installation is deployable only when the latest release holds `duq deploy`. If `release-versions` is merged
before this change, this change writes the next fix version into `internal/version/VERSION` (`0.0.0.0` → `0.0.0.1`),
and its merge releases it; if after, the first release `0.0.0.0` already holds `duq deploy` and this change writes no
version. Until then, the scenario of `release-versions` "The install command installs release 0.0.0.0" and this change
do not contradict: both deploy production by commit hash.

## Risks / Trade-offs

- A push to `master` still decides what runs as root on the server: it supplies the image, `compose.yaml`, the node
  and now the next deployment program. As before, the change guards against a stolen key, not stolen push rights.
- The holder of the key can deploy an older commit of `master` whose image is published, as before. A commit of
  `master` built before this change has no `duq deploy`; deploying it replaces `<dir>/duq` with a program without
  the command, and the next deployment fails with `duq: unknown command: deploy` until an installation of a newer
  image (the install command of `README.md`). The pipeline deploys only the head of `master`, so it never does this.
- The check of the commit moves from git to the registry: a commit of `master` whose image was deleted from the
  registry cannot be deployed.

## Migration Plan

Production may be a checkout (restored by hand) or an installation by the install command of `README.md`; the plan
holds for both. Let `M` be the merge commit of this change on `master`.

1. The pipeline of `M` publishes its image; its step `Deploy` fails at the refusal probe (the server still answers
   `deploy: not a commit hash`, or nothing). Expected, once.
2. On the server, as root: `curl -fsSL https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh |
   DUQ_IMAGE=ghcr.io/duq-ecosystem/duq:M sh`. It lays `duq` of `M` into the install directory and upgrades the
   installation; it asks nothing on a complete `.env` with an owner.
3. Replace the sudoers rule and the forced command by those of D-6; `visudo -c`.
4. When the install directory was a checkout: print the list of what is in it besides `compose.yaml`, `.env`, `duq`
   and `duq-node`, check it is the checkout (`.git` and the files of the repository), and remove it.
5. Re-run the failed job of the pipeline of `M`: the probe sees `duq: not a commit hash`, `duq deploy M` succeeds.

## Open Questions

For the project owner; the recommendation is written into the change.

1. The deployment account, its sudoers rule and the forced command stay a one-time setup of the production server by
   hand (recommended: they belong to the project's own production, the pipeline deploys only
   `duq-ecosystem/duq`, and a clean installation keeps them). The alternative is that `duq install` makes them when a
   new variable of `.env`, e.g. `DUQ_DEPLOY_KEY` (empty by default), holds a public key: no new question, but a new
   variable and an installer that creates a system account and a sudoers file on every machine where it is set.
2. A commit counts as a commit of `master` when its image is published (recommended); the alternative keeps an
   ancestry check by asking the GitHub API, which adds an access to GitHub and a second source of truth.
3. The release that carries `duq deploy` to the install command of `README.md` (D-9): `0.0.0.1` if `release-versions`
   is merged first.

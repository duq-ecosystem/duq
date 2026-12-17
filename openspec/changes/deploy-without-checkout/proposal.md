## Why

There are two ways of installing Duq, and they leave two different install directories:

- The install command of `README.md` runs `scripts/install.sh`, which takes the program `duq` out of the image and runs
  `duq install`. The install directory then holds `compose.yaml`, `.env`, `duq` and `duq-node`, and nothing else
  (`internal/install`, `deploy/embed.go`).
- The pipeline deploys with `deploy/deploy.sh <hash>`, which changes to the directory above its own, runs
  `git fetch origin master` and `git merge --ff-only <hash>` and then the checkout's `scripts/install.sh`. The
  requirement "Deployment takes a commit of master only" says it deploys "to the checkout it is in". The deployment key's
  forced command is `sudo -n <dir>/deploy/deploy.sh "$SSH_ORIGINAL_COMMAND"`.

So after a clean installation by the install command of `README.md` there is no `deploy/deploy.sh` and no checkout: the
step `Deploy` of every push to `master` fails at its refusal probe, which expects `deploy: not a commit hash`, until
someone restores a git clone on the server by hand. This happened on the production server: the deployments of two
commits of `master` failed after a clean installation.

The cause is that the deployment needs a file the installation does not make. This change gives the install directory
one shape: what the install command of `README.md` makes is what the pipeline deploys to, with no checkout and no step
by hand.

## What Changes

- **`duq deploy <hash>`.** The deployment becomes a command of the program `duq` that every installation already holds
  in its install directory. It refuses anything but one argument of 40 lowercase hexadecimal characters with
  `duq: not a commit hash` and the exit status 2. Otherwise it pulls the image of that commit, the image of
  `DUQ_IMAGE` of the install directory's `.env` with the commit hash as its tag; replaces the install directory's `duq`
  with the one of that image; runs that new `duq install` without a terminal and with that image, which rewrites
  `compose.yaml` and `.env`, starts the stack and installs the node; and verifies that `GET /health` and
  `GET /nodes/<DUQ_NODE_NAME>` report the commit hash as `version`. The install directory is the directory of the
  running program.
- **A commit of `master` is a commit with a published image.** The pipeline publishes an image under a commit hash only
  for a push to `master` whose checks pass (requirement "Image is published from master"; the open change
  `release-versions` keeps that). So the deployment refuses a commit that is not of `master` by failing to pull its
  image, before it changes anything; it needs no git and no network access to GitHub.
- **The deployment key's forced command** becomes `sudo -n <dir>/duq deploy "$SSH_ORIGINAL_COMMAND"`, and the sudoers
  rule of the deployment account allows `<dir>/duq deploy *`. Both are set once on the production server; a later
  installation by the install command of `README.md` keeps `<dir>/duq`, so the deployment keeps working.
- **The refusal probe** of the step `Deploy` expects `duq: not a commit hash`.
- **Removed:** `deploy/deploy.sh` and its tests `test/e2e/deploy_test.go`. `scripts/install.sh` stays the install command
  of `README.md` and is no longer run by the deployment.
- **Documents.** `docs/architecture.md` A-9, `AGENTS.md` (the rows of `cmd/duq`, `test/e2e` and `deploy/deploy.sh`).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `foundation`: "Master is deployed and verified" deploys by `duq deploy`; the refusal of the deployment key is
  `duq: not a commit hash`; "Deployment takes a commit of master only" becomes a requirement of `duq deploy` in an
  install directory; a new requirement states that an installation by the install command of `README.md` is deployable.
- `install`: the scenario of the owner identifier names the pipeline's deployment instead of `deploy/deploy.sh`.

## What is stored

Nothing new. No table, no column, no variable. The install directory holds what the install command of `README.md`
already makes: `compose.yaml`, `.env`, `duq`, `duq-node`. A deployment rewrites `duq`, `compose.yaml` and `.env` (whose
`DUQ_IMAGE` then names the image of the deployed commit, as today).

## What is deliberately absent

- A git checkout, `git`, and an access to GitHub on the server.
- A file `deploy.sh` laid down by the installer: the program `duq` is already there, already holds `compose.yaml` and
  `.env.example`, and is Go (A-15); a script would be a second copy of the deployment logic in another language.
- A check that the commit is on `master` other than the existence of its image.
- A flag of `duq deploy`, and a path of the install directory given to it: the directory is that of the program.
- A retry, a wait or a poll: `duq install` already waits for the stack (`docker compose up -d --wait`) and for the node
  (`duq-node install`), as the deployment did before; each verification is one request.
- A rollback of a failed deployment: as before, a failed deployment fails the run and leaves what it has done.
- The setup of the deployment account, its sudoers rule and the key's forced command by the installer: they belong to
  the project's own production server, which the pipeline deploys, not to every installation (see the design, Open
  Questions).

## Impact

- `cmd/duq`: the command `deploy`; `main.go` hands it its arguments unparsed.
- `internal/install`: the deployment (`Deploy`), next to the installation it runs.
- `.github/workflows/ci.yaml`: the refusal probe of the step `Deploy`.
- `deploy/deploy.sh`, `test/e2e/deploy_test.go`: removed. `test/e2e/core_deploy_test.go`, `test/compose/deploy_test.go`:
  new.
- `docs/architecture.md`, `AGENTS.md`.
- The production server: once, the forced command and the sudoers rule (design, Migration Plan).

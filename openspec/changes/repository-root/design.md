## Context

Six files move out of the repository root. Three tools find their files by location: Go's `go:embed` (only the
package's directory and below), Docker Compose (the working directory and its parents, or `--file`) and Buf (the
input directory, or `--template`). The production server deploys by `deploy/deploy.sh` from a checkout that is also
its install directory.

## Decisions

### D-1 The embedding package is `deploy`

`go:embed` cannot name `../compose.yaml`, so the Go file moves with the files it embeds. Go names a package by the
last element of its import path: `github.com/duq-ecosystem/duq/deploy` is `package deploy`. Callers read
`deploy.Compose` and `deploy.EnvExample`. The depguard rule `root` becomes `deploy` (files `**/deploy/**`, standard
library only). The e2e package had a helper named `deploy`; it becomes `runDeploy`.

### D-2 Buf is run on the input `proto` from the root

`proto/buf.yaml` has no `modules` key: the directory that holds it is the module, and file paths stay relative to
`proto/`, as they were with the root `buf.yaml` naming `path: proto`. Every command runs from the root, so the `out`
of `proto/buf.gen.yaml`, `internal/gen`, keeps its meaning: `buf lint proto`,
`buf generate proto --template proto/buf.gen.yaml`, `buf breaking proto --against ".git#ref=$BASE,subdir=proto"`.
The `subdir` input compares the same file paths against a base that still has the root `buf.yaml`: a deleted field
against such a base is reported.

### D-3 The breaking check's skip condition names `proto`

The pipeline skipped the breaking check when the base commit had no root `buf.yaml`, the state before any message
existed. After the move no base has a root `buf.yaml`, so the condition becomes "the base commit has no directory
`proto`", the same state named by what it is.

### D-4 Compose from a checkout

The tests run `docker compose` with the working directory `deploy/`. A developer runs
`docker compose --file deploy/compose.yaml --env-file .env up -d --wait` from the root; `COMPOSE_PROJECT_NAME` of the
`.env` names the project, so it is `duq` as before.

### D-5 The production checkout

`deploy/deploy.sh` fast-forwards the checkout, then runs `./scripts/install.sh` of the new commit. The first such
merge removes the tracked root `compose.yaml`, which equals the one `duq install` wrote, and `duq install` writes it
again. `.gitignore` names `/compose.yaml`, so the checkout stays clean.

## Risks

- The old install URL answers 404 once this is on `master`. Anyone holding the old command takes the new one from
  `README.md`.

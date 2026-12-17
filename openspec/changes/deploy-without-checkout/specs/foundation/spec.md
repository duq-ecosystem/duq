## MODIFIED Requirements

### Requirement: Master is deployed and verified
After the image of commit `H` is published, and only while `H` is the head of `master`, the pipeline SHALL deploy it
to the production server by running `duq deploy H` there, and SHALL verify there that `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` return 200 with `version` equal to `H`. The
deployment SHALL be the last step of the job that checks and publishes `H`. The run SHALL fail when a step or a
verification fails. Deployments SHALL NOT overlap.

#### Scenario: Pipeline: green push is deployed
- **WHEN** a commit with hash `H` is pushed to `master`, its checks pass, and it is still the head of `master`
- **THEN** the run's deployment step is green
- **AND** on the production server `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` both report `"version":"H"`

#### Scenario: Pipeline: deployment key runs nothing but a deployment
- **WHEN** the deployment step connects to the production server with the deployment key and asks for the command `id`
- **THEN** the connection ends with a non-zero exit code and standard error equal to `duq: not a commit hash`

### Requirement: Deployment takes a commit of master only
`duq deploy <hash>` SHALL write `duq: not a commit hash` to standard error and exit with code 2, changing nothing,
unless its only argument is 40 lowercase hexadecimal characters. It SHALL exit with a non-zero code, changing nothing
in the install directory, when the image of that commit cannot be pulled: an image is published under a commit hash
only for a commit of `master`.

#### Scenario: Deployment refuses an argument that is not a hash
- **WHEN** `duq deploy 'id; reboot'` is run, and so are `duq deploy` without an argument, with two hashes, with 39
  hexadecimal characters, with 40 uppercase hexadecimal characters, and with `-h`
- **THEN** each exits with 2 and standard error is `duq: not a commit hash`
- **AND** the program's directory is unchanged

#### Scenario: Deployment refuses a commit that is not on master
- **GIVEN** an install directory with `duq` and a `.env` whose `DUQ_IMAGE` is that of `.env.example`
- **WHEN** its `duq deploy` is run with 40 zeros, a hash that is not a commit of `master` and has no published image
- **THEN** it exits with 1, and the last line of standard error is
  `duq: docker pull --quiet ghcr.io/duq-ecosystem/duq:0000000000000000000000000000000000000000: exit status 1`
- **AND** `.env` and `duq` of the install directory are unchanged

## ADDED Requirements

### Requirement: Deployment installs the commit with its own installer
`duq deploy <hash>` SHALL deploy the commit to the install directory, the directory of the program it runs: it SHALL
pull the image named by `DUQ_IMAGE` of that directory's `.env` with `<hash>` as its tag, replace the directory's `duq`
with the `duq` of that image, run that program's `duq install` for the directory without a terminal and with that
image, and verify that `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` report `version` equal to `<hash>`.

#### Scenario: Deployment leaves the install directory on the commit
- **GIVEN** the production installation
- **WHEN** the pipeline deploys a commit `H`
- **THEN** `compose.yaml` of the install directory equals `deploy/compose.yaml` of `H`, `.env` holds
  `DUQ_IMAGE=ghcr.io/duq-ecosystem/duq:H`, and `duq` of the install directory equals `/usr/local/bin/duq` of that image

### Requirement: An installation by the install command is deployable
An installation made by the install command of `README.md`, with no checkout of the repository and no other file in
the install directory, SHALL be deployable by the pipeline. The deployment SHALL need no git, no access to GitHub and
no step by hand on the server after the installation.

#### Scenario: An installation by the install command is deployed
- **GIVEN** the production server's install directory holds only what the install command of `README.md` made:
  `compose.yaml`, `.env`, `duq` and `duq-node`
- **WHEN** a commit `H` is pushed to `master` and its checks pass
- **THEN** the run's deployment step is green, and `GET /health` and `GET /nodes/<DUQ_NODE_NAME>` report
  `"version":"H"`
- **AND** the install directory holds `compose.yaml`, `.env`, `duq` and `duq-node` and nothing else, and `duq` is the
  program of `H`

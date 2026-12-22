## ADDED Requirements

### Requirement: A deployment takes an image that is a repository and a tag

`duq deploy <hash>` SHALL take the image of the commit to be the repository that `DUQ_IMAGE` names under the tag
`<hash>`, the reference written as the owner wrote it: a registry with a port stays, and no registry is added. It
SHALL refuse a `DUQ_IMAGE` that is not a repository and a tag and nothing more — one without a tag, and one with a
digest, with or without a tag — with `DUQ_IMAGE: does not end in :<tag>: "<value>"`, before it pulls anything.

#### Scenario: Pipeline: The image of a commit is the repository of DUQ_IMAGE under the tag of the commit
- **WHEN** `install.CommitImage` is asked for the commit `abc123` of `registry.example/owner/duq:latest`, of
  `localhost:5000/duq:v1` and of `duq:1`
- **THEN** it returns `registry.example/owner/duq:abc123`, `localhost:5000/duq:abc123` and `duq:abc123`

#### Scenario: Pipeline: An image that is not a repository and a tag is refused
- **WHEN** `install.CommitImage` is asked for a commit of `registry.example/owner/duq`, of `localhost:5000/duq`, of
  `registry.example/owner/duq@sha256:<digest>` and of `registry.example/owner/duq:1@sha256:<digest>`
- **THEN** each is refused with `DUQ_IMAGE: does not end in :<tag>: "<value>"`

### Requirement: The pipeline reads the repository of the product image in one place

Every job of the pipeline that names an image of the product SHALL take its repository from the script
`.github/ci/product`, which prints `DUQ_IMAGE` of `deploy/.env.example` without its tag.

#### Scenario: Pipeline: The image of a commit is built, published and released under one repository
- **WHEN** the merge queue pushes a commit `H` whose version has no tag yet to `master`
- **THEN** the job `check` of its merge group published `ghcr.io/duq-ecosystem/duq:H`, and the job `release` gave
  that image the tags of the version and `latest`

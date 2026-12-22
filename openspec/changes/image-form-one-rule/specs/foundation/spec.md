## ADDED Requirements

### Requirement: A deployment takes an image that is a repository and a tag

`duq deploy <hash>` SHALL take the image of the commit to be the repository that `DUQ_IMAGE` names under the tag
`<hash>`, written as the owner wrote it. Before it pulls anything it SHALL refuse a `DUQ_IMAGE` without a tag or with
a digest with `DUQ_IMAGE: does not end in :<tag>: "<value>"`, one that is no image reference with
`DUQ_IMAGE: "<value>": <reason>`, and a `<hash>` that is no tag with `the commit "<hash>": <reason>`.

#### Scenario: Pipeline: The image of a commit is the repository of DUQ_IMAGE under the tag of the commit
- **WHEN** `install.CommitImage` is asked for the commit `abc123` of `registry.example/owner/duq:latest`, of
  `localhost:5000/duq:v1` and of `duq:1`
- **THEN** it returns `registry.example/owner/duq:abc123`, `localhost:5000/duq:abc123` and `duq:abc123`

#### Scenario: Pipeline: An image that is not a repository and a tag is refused
- **WHEN** `install.CommitImage` is asked for a commit of `registry.example/owner/duq`, of `localhost:5000/duq`, of
  `registry.example/owner/duq@sha256:<digest>` and of `registry.example/owner/duq:1@sha256:<digest>`
- **THEN** each is refused with `DUQ_IMAGE: does not end in :<tag>: "<value>"`

#### Scenario: Pipeline: An image or a commit that is no reference is refused by name
- **WHEN** `install.CommitImage` is asked for a commit of `registry.example/Duq:1`, and for the commit `no tag` of
  `duq:1`
- **THEN** the first is refused with an error that starts with `DUQ_IMAGE: "registry.example/Duq:1": ` and the
  second with one that starts with `the commit "no tag": `

### Requirement: The pipeline names the product image by a repository it holds

The pipeline SHALL name every image of the product by the variable `PRODUCT` of the workflow `ci`,
`ghcr.io/duq-ecosystem/duq`, and a tag it holds: the commit, the version, `latest`. No step of the pipeline SHALL
read the form of an image.

#### Scenario: Pipeline: The image of a commit is built, published and released under one repository
- **WHEN** the merge queue pushes a commit `H` whose version has no tag yet to `master`
- **THEN** the job `check` of its merge group published `ghcr.io/duq-ecosystem/duq:H`, the step `Deploy` of the push
  is green, and the job `release` gave that image the tags of the version and `latest`

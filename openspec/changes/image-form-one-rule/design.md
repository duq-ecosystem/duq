## Context

`install.Deploy` reads `DUQ_IMAGE` of the installed `.env`, replaces its tag by the commit's hash and pulls that
image. The pipeline builds, publishes and tags images of the repository that `DUQ_IMAGE` of `deploy/.env.example`
names. `test/compose` runs the stack on the image of the checkout's commit in that same repository.

## The library

`github.com/distribution/reference` v0.6.0 is the reference grammar of the Docker and OCI tools, read at
<https://pkg.go.dev/github.com/distribution/reference@v0.6.0>:

- `Parse(s)` reads a reference without normalising it and returns the most specific of its types: a name alone, a
  name with a tag (`NamedTagged`), a name with a digest, or a name with both, which is `Tagged` and `Digested`.
- `TrimNamed(named)` returns the name without tag and digest.
- `WithTag(named, tag)` returns the name under the tag, and an error when the tag is not one.

## Structure

No package, port, table or variable is added. `internal/install` imports `github.com/distribution/reference`, which
`.golangci.yaml` allows it.

| Name | What changes | Decision |
|---|---|---|
| `install.CommitImage` | New, exported, in `deploy.go`: the image of a commit in the repository an image names | D-1, D-2 |
| `install.Deploy` | Calls `CommitImage` with `DUQ_IMAGE` of `.env` and the hash; its own cut is deleted | D-1 |
| `builtImage` of `test/compose` | Calls `CommitImage` with `DUQ_IMAGE` of the example and the commit; its own cut is deleted | D-1 |
| `.github/ci/product` | New: prints `DUQ_IMAGE` of `deploy/.env.example` without its tag | D-3 |
| `ci.yaml`, steps `Names` and `Release` | Each takes the repository from `.github/ci/product` | D-3 |

## Decisions

- **D-1 One function.** `CommitImage(image, hash)` parses `image` by `reference.Parse`. An image that does not parse
  is refused with `DUQ_IMAGE: "<image>": <the library's error>`. An image that is not `NamedTagged`, or is
  `Digested`, is refused with `DUQ_IMAGE: does not end in :<tag>: "<image>"`, the words the deployment had. Otherwise
  it returns `WithTag(TrimNamed(parsed), hash)` as a string; a hash that is no tag is refused with
  `the commit "<hash>": <the library's error>`.

  *Rejected:* a check for `@` beside the hand-written cut: a special case over the place that parses wrongly.

- **D-2 No normalisation.** `Parse`, not `ParseNormalizedNamed`: the deployment writes the image it pulled into
  `.env`, and an owner who wrote `duq:1` reads `duq:<hash>` there, not `docker.io/library/duq:<hash>`.

- **D-3 The pipeline's one place is a script.** The job `check` runs in a merge group and the job `release` in the
  push that follows, so a step output or a variable of one cannot reach the other; both check the repository out.
  `.github/ci/product` is a POSIX shell script beside `in-environment`: `sed` takes the value of `DUQ_IMAGE` from
  `$GITHUB_WORKSPACE/deploy/.env.example` and `${image%:*}` drops the tag. The value there is the project's own, a
  repository and a tag; the script is not the check of an owner's value, which is `CommitImage`.

- **D-4 Tests.** `CommitImage` is a pure function and has unit tests in `internal/install`. `Deploy` itself has no
  test (`test-pyramid`: `The deployment has no test`), and the script has none: both are verified by the pipeline
  run.

## Risks

- The job `release` runs only on a push to `master`: its call of the script is first run by the push that merges
  this change.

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
| `ci.yaml`, `env` of the workflow | New: `PRODUCT`, the repository of the product image | D-3 |
| `ci.yaml`, step `Names` of `check` | No longer reads `.env.example`; it only adds `.github/ci` to the path | D-3 |
| `ci.yaml`, step `Release` of `release` | Tags `$PRODUCT:<version>` and `$PRODUCT:latest` from `$PRODUCT:$GITHUB_SHA`; its cut is deleted | D-3 |

## Decisions

- **D-1 One function.** `CommitImage(image, hash)` parses `image` by `reference.Parse`. An image that does not parse
  is refused with `DUQ_IMAGE: "<image>": <the library's error>`. An image that is not `NamedTagged`, or is
  `Digested`, is refused with `DUQ_IMAGE: does not end in :<tag>: "<image>"`, the words the deployment had. Otherwise
  it returns `WithTag(TrimNamed(parsed), hash)` as a string; a hash that is no tag is refused with
  `the commit "<hash>": <the library's error>`.

  *Rejected:* a check for `@` beside the hand-written cut: a special case over the place that parses wrongly.

- **D-2 No normalisation.** `Parse`, not `ParseNormalizedNamed`: the deployment writes the image it pulled into
  `.env`, and an owner who wrote `duq:1` reads `duq:<hash>` there, not `docker.io/library/duq:<hash>`.

- **D-3 The pipeline is given the repository; it cuts nothing.** `PRODUCT: ghcr.io/duq-ecosystem/duq` is a variable
  of the workflow `ci`, so every step of both jobs reads it. The steps `Build the image of the commit` and `Publish`
  of `check` read `$PRODUCT` as before, from the workflow now and not from the step `Names`. The step `Deploy` is
  not changed and names no image: it hands the server the commit, and the server's `duq deploy` names the image by
  `CommitImage` from its own `.env`. The value is the one the cut gave, character for character, so the image the
  merge group publishes and the image the server pulls are named as they were.

  *Rejected:* a script shared by the two jobs that cuts the tag off: the rule of the form written a second time, in
  shell. *Rejected:* a command of `duq` asked by the pipeline: the pipeline has no question about the form.

- **D-4 Tests.** `CommitImage` is a pure function and has unit tests in `internal/install`. `Deploy` itself has no
  test (`test-pyramid`: `The deployment has no test`): it is verified by the pipeline run that deploys.

## Risks

- The step `Release` runs only on a push to `master`, and tags only a version that has no tag yet: its use of
  `$PRODUCT` is first run by the push that merges this change, and its `imagetools` line by the next new version.
  The step `Deploy` runs before it and is not touched.

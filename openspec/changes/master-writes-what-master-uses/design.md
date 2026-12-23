## Context

Three things in the registry are read by the runs that make and deploy the product:

| What | Read by | Written today by |
|---|---|---|
| `duq-ci:<hash of the inputs>`, the environment image | `check` of a pull request and of a merge group; the merge group builds the product from it | the workflow `environment` of every push to a branch |
| `duq-ci-cache`, the layers of that image's build | every build of the image | the same |
| `duq:<commit>`, the product | the deployment | the step `Publish` of `check` of a merge group; `check` holds `packages: write` for a pull request too |

The copies `mirror/<name>@sha256:<digest>` are written by a branch and read everywhere, by the digest of the
original: a copy that is not the original is not found under that name.

## Structure

No package, port, table, variable or dependency is added. The files of the pipeline change:

| File | What changes | Decision |
|---|---|---|
| `.github/actions/environment/action.yaml` | The tag and the cache are those of `master` when `GITHUB_REF` is `refs/heads/master` or a merge group of it, and those of the branches otherwise | D-1 |
| `.github/workflows/environment.yaml` | Runs for a push to `master` too; the step that copies the upstream images runs for a branch only | D-1, D-2 |
| `.github/workflows/ci.yaml`, job `check` | `packages: read`; the step `Publish` and `PUBLISH` go; a merge group saves the image and uploads it as the artifact `image` | D-3 |
| `ci.yaml`, job `release` | `actions: read`; the step `Publish` before `Deploy`; the step `Release` no longer logs in | D-3 |

Read for it:

- <https://docs.github.com/en/actions/reference/security/secure-use>: the `GITHUB_TOKEN` reads by default, and its
  permissions are raised for the one job that needs more.
- <https://docs.github.com/en/actions/reference/workflows-and-actions/contexts>, the table of the availability of
  contexts: `jobs.<job_id>.permissions` is not in it, so a job's permissions cannot depend on its event.
- <https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency>:
  a run that waits in a group is cancelled and replaced by a later one.
- <https://docs.docker.com/build/ci/github-actions/share-image-jobs/>: an image goes from one job to another as a
  tar file in an artifact, loaded by `docker load`; for an image of one platform, as the product is.

## Decisions

### D-1 Two names in the registry, told by the ref

The action `environment` is the one place of the image's name, so it is the one place that tells the two apart, by
`GITHUB_REF`:

| `GITHUB_REF` | Run | Image | Cache written | Cache read |
|---|---|---|---|---|
| `refs/heads/master` | a push to `master` | `duq-ci:<hash>` | `duq-ci-cache` | `duq-ci-cache` |
| `refs/heads/gh-readonly-queue/master/*` | a merge group | `duq-ci:<hash>` | none | `duq-ci-cache` |
| any other | a push to a branch, a pull request | `duq-ci:branch-<hash>` | `duq-ci-cache:branch`, by a push only | both |

A ref `gh-readonly-queue/master/*` is the ref of a run only for the event `merge_group`: the workflow `environment`
ignores a push to it, and `ci.yaml` runs for a push to `master` alone. The mode stays what it is: `push` in the
workflow `environment`, `load` in `check`. A branch reads the cache of `master` as well as its own, so its first
build reuses what `master` built. A cache that does not exist yet is not an error of a build: BuildKit goes on
without it.

The branches share one tag, as they share one today. What a branch pushes there is what another branch's pull
request runs in, and no more: the merge group of that pull request runs in the image of `master`.

### D-2 Master builds its own image

The workflow `environment` runs for a push to `master` and pushes `duq-ci:<hash>` from the files of `master`, with
their caches. It is beside the job `release`, in another workflow, and no job waits for it: the two minutes of a
push are unchanged.

A merge group whose image the registry lacks, the first after a change of an input, builds its own and loads it, by
the mode `load` as a pull request does today. It reads the cache of `master` only, so it builds anew the stages the
change touches; the limit of `check` is thirty minutes, and so is the queue's wait for a check. The push of that
commit then pushes the image.

`master` copies no upstream image. A merge group already pulled the copies it uses; a copy the registry lacks would
be made from Docker Hub, which a run of `master` never asks.

### D-3 The job that checks publishes nothing

`jobs.<job_id>.permissions` takes no context, so one job cannot hold `packages: write` for a merge group and
`packages: read` for a pull request. And the image must be in the registry before the deployment, which starts when
the queue pushes, the moment the required checks of the group are green; a job after `check` in the group's run
would race it.

So the image moves between the two runs as an artifact:

- `check` of a merge group, after its tests: `docker save` of `duq:<commit>` into the runner's temporary
  directory, uploaded as the artifact `image` by `actions/upload-artifact`, pinned as the artifact `coverage` is.
- `release` of the push, before `Deploy`: the run of the merge group of the commit is found as the job `analysis`
  finds it (`gh run list --workflow ci --event merge_group --commit`), its artifact downloaded by
  `gh run download`, loaded by `docker load` and pushed. A commit no merge group checked fails the step with
  `no run of a merge group checked this commit`.

It is the image the tests ran on, not one built again: the objection of `pipeline-trust` (D-3) to a publication
outside `check` was the second build. `release` already takes the environment `production` and holds
`packages: write` for the tags of a version; it runs no code of the repository but its own steps.

The artifact has no retention of its own: it is kept as the repository keeps artifacts, so the job `release` can be
run again as long.

## Risks / Trade-offs

- **The push publishes, so it takes longer.** The artifact is about 85 MB before compression; its download, the
  load and the push are counted in the two minutes of `release`, which took 19 s in the last run of `master`.
- **A commit passed over has no image.** `release` runs one at a time; of the runs that wait, GitHub keeps the
  latest. A commit whose run was cancelled so is not published. It is not deployed either, and the next release
  names the commit of its own run.
- **A change of an input is built three times**: by its branch, by its merge group and by `master`. Before, the
  branch built it once for all three. This is what keeping the two apart costs.
- **A branch cut before this change** still pushes `duq-ci:<hash>` until it is rebased: its workflow is its own.
- **The first runs after the merge**: the tag `branch-<hash>` and the cache `branch` are made by the push of this
  change's branch; the tag `<hash>` exists already and is written anew by the first push to `master`.

# Design

## Mechanism

BuildKit's registry cache backend (https://docs.docker.com/build/cache/backends/registry/), on the `docker-container`
builder both workflows already create with the pinned `moby/buildkit` image.

The step `Build and push` of the workflow `environment` adds to its `docker buildx build`:

```
--cache-from type=registry,ref=ghcr.io/duq-ecosystem/duq-ci-cache
--cache-to type=registry,ref=ghcr.io/duq-ecosystem/duq-ci-cache,mode=max,image-manifest=true,oci-mediatypes=true
```

- `mode=max` exports the layers of every stage, intermediate stages included, not only those of the final image
  (https://docs.docker.com/build/cache/backends/: "all layers are cached, even those of intermediate steps"). The
  stages `dist`, `go`, `tools`, `openspec` and `base` are not part of the final image's own layers, so `mode=min` would
  not let a later build skip them.
- `image-manifest=true` and `oci-mediatypes=true` store the cache as an OCI image manifest, a form every OCI registry,
  `ghcr.io` included, accepts. They are stated rather than left to the defaults of the BuildKit version.
- `ignore-error` keeps its default, `false`: a cache that cannot be written fails the build.
- The cache reference is a repository of its own, `ghcr.io/duq-ecosystem/duq-ci-cache`, since the registry cache must
  not be the image the build pushes, and `ghcr.io/duq-ecosystem/duq-ci` holds only tags that are hashes of inputs.
- The workflow already logs in to `ghcr.io` with `packages: write`; the builder uses that login for both the import
  and the export.

The step `Environment` of `ci.yaml`, on a pull request whose image does not exist, adds only the `--cache-from` above
to its `docker buildx build --output type=docker`.

When the cache does not exist yet, BuildKit reports that the cache manifest is not found and builds every stage; that
is its own behaviour, not a path of this change.

## Stage order

`build/ci/Dockerfile` already confines `go.mod` and `go.sum` to `warm`: `dist`, `go`, `openspec` and `base` copy no
file of the repository, `tools` copies only `tools/`, and `warm` runs `COPY . .` as its first file instruction. A
change of `go.mod` or `go.sum` therefore changes the cache key of `warm` and of the final stage only; a change of
`tools/*/go.mod` also rebuilds `tools`. The cache key of `warm` includes the build argument `WORKSPACE`, which is the
same on every runner.

## Observation

BuildKit's plain log, which a run of GitHub Actions shows, names `importing cache manifest from
ghcr.io/duq-ecosystem/duq-ci-cache`, marks a reused step `CACHED`, and ends with `exporting cache to registry`.

## Measurements

Before this change a build of the workflow `environment` took 6 min 39 s to 6 min 41 s per run. The first build with
the cache, which found no cache to import, took 6 min 15 s for the job, of which 1 min 33 s was the export of the cache
(`#38 exporting cache to registry ... DONE 92.7s`), partly overlapping the push of the image. The step `Environment` of
the pull request's run imported nothing, since the cache was not yet written (`failed to configure registry cache
importer: ghcr.io/duq-ecosystem/duq-ci-cache:latest: not found`), built every stage and exported no cache.

The branch was then rebased onto a `master` that had changed `go.mod` and `go.sum`. That build of the workflow
`environment` imported the cache, showed every step of `dist`, `go`, `tools`, `openspec` and `base` as `CACHED`,
rebuilt only `warm` and the final stage, and exported the cache in 34.5 s; the job took 3 min 22 s. The step
`Environment` of the pull request's run imported the same cache, showed the same steps as `CACHED`, and built its
image in 3 min 2 s.

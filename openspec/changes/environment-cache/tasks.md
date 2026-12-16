## 1. Pipeline

- [x] 1.1 `.github/workflows/environment.yaml`, step `Build and push`: `--cache-from` and `--cache-to` of the registry
      cache `ghcr.io/duq-ecosystem/duq-ci-cache` with `mode=max,image-manifest=true,oci-mediatypes=true`
- [x] 1.2 `.github/workflows/ci.yaml`, step `Environment`: `--cache-from` of the same cache on the build of a pull
      request
- [x] 1.3 `build/ci/Dockerfile`: the header comment names the workflow that builds the image and its cache

## 2. Verification

- [x] 2.1 `npx --yes @fission-ai/openspec@2.4.1 validate --all --strict` passes
- [x] 2.2 The push of this branch builds the image in the workflow `environment` and its log shows the cache exported;
      the run's duration is recorded
- [x] 2.3 The pull request's step `Environment` builds with the cache imported and exports none
- [ ] 2.4 The next build of a dependency change shows the stages before `warm` as `CACHED`; its duration is compared
      with the cold build

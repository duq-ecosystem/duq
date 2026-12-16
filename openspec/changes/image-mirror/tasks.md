## 1. Copies

- [x] 1.1 Name every upstream image as its copy in `Dockerfile`, `build/ci/Dockerfile`, `deploy/compose.yaml` and the
      workflows
- [x] 1.2 The step `Copy the upstream images` of the workflow `environment`, and its triggers
- [x] 1.3 `TESTCONTAINERS_HUB_IMAGE_NAME_PREFIX` in `.github/ci/in-environment`
- [x] 1.4 `AGENTS.md`

## 2. Verification

- [ ] 2.1 A branch run copies the seven images; each copy has the digest of its original and is public
- [ ] 2.2 A run of `master` passes and its log names no image of Docker Hub
- [ ] 2.3 Production runs Postgres and NATS from the copies after the deployment

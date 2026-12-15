# Tasks

Each task is done test-first: the failing test of every scenario it names, seen failing for the right reason, then
the minimum code. Scenario names refer to the spec delta of this change.

## 1. Log

- [x] 1.1 "Healthy health request is not logged", "Failed health request is logged", and the moved "Request
  identifier is returned and logged" (D-1).

## 2. Health checks

- [x] 2.1 "Health check timing is applied" (D-2).

## 3. Deployment

- [x] 3.1 `deploy/deploy.sh` with "Deployment refuses an argument that is not a hash" and "Deployment refuses a
  commit that is not on master" (D-3).
- [x] 3.2 The deployment job (D-4) and the documents (D-5).

## 4. Production

- [x] 4.1 Server and repository secrets, once (design, Migration Plan).
- [x] 4.2 Push; "Pipeline: green push is deployed" and "Pipeline: deployment key runs nothing but a deployment" are
  green.

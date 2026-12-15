# Proposal

## Why

Three defects of the delivered `foundation` showed up on the production server:

- The deployment key logs in as `root` and may run any command. Whoever obtains the key owns the server.
- Every container health check runs every two seconds for the whole life of the container. That pace is needed only
  while the stack starts.
- The core writes one log line for every health check, so real events are buried under thousands of identical lines.

## What Changes

- The deployment key belongs to an account that can run one thing: the deployment of a commit of `master`, given by
  its hash. Any other command is refused. The list of deployment commands moves, unchanged, from the pipeline file
  into `deploy/deploy.sh`, which the server runs from its own checkout.
- Container health checks run every second during the first minute after a container starts and every thirty seconds
  after that.
- The core no longer logs a `GET /health` request answered with 200. Every other request, and every failed health
  request, is logged as before.

## What is stored

Nothing new. No table, file, or variable is added to the product. The repository's deployment secrets change:
`DEPLOY_USER` is added and `DEPLOY_PATH` is removed (the script finds the checkout from its own path).

## Deliberately absent

- No change of the node's rights: the node still runs as root (A-12). A push to `master` still decides what runs on
  the server; only the key alone stops being enough.
- No deployment command for other installations: `README.md` keeps its manual upgrade commands.
- No log level setting and no sampling: one fixed rule for one path.

## Impact

`internal/core/http.go`, `compose.yaml`, `.github/workflows/ci.yaml`, new `deploy/deploy.sh`, `docs/architecture.md`
(A-9, A-15), `AGENTS.md` (repository table), tests in `test/e2e` and `test/compose`. One-time work on the production
server and in the repository's secrets (design, Migration Plan).

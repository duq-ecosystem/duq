# Design

## Context

`foundation` is archived; this change corrects three of its decisions. Requirement and scenario names refer to the
spec delta of this change.

## Decisions

### D-1 Health requests in the log

`recorder.WriteHeader` in `internal/core/http.go` skips the `http request` line when the method is `GET`, the path is
`/health`, and the status is 200. Nothing else changes: the identifier is still generated and returned.

`TestRequestIdentifierIsReturnedAndLogged` moves to `GET /nodes/ghost`. `TestHealthyHealthRequestIsNotLogged` requests
`/health`, then `/nodes/ghost`, then reads the first `http request` line with the existing `waitFor` helper: the line
of a request is written before its response is sent, so a line for `/health` would have come first. No wait is
needed.

### D-2 Health check timing

All three services in `compose.yaml`: `interval: 30s`, `timeout: 5s`, `retries: 3`, `start_period: 60s`,
`start_interval: 1s`. During the start period Docker checks every second and ignores failures, so
`docker compose up -d --wait` returns as fast as before. `start_interval` needs Docker Engine 25 or later; the
production server and the pipeline's runner have later versions.

`TestHealthCheckTimingIsApplied` in `test/compose` reads `docker inspect --format '{{json .Config.Healthcheck}}'` of
each container, next to the existing check of the log limits.

These values replace the row "container healthchecks (`interval: 2s`, `timeout: 5s`, `retries: 30`)" of the
archived design's table of timers.

### D-3 The deployment script

`deploy/deploy.sh`, POSIX `sh`, mode 0755, the whole body inside a function called on the last line, so that the
shell has read the file completely before `git merge` replaces it:

```sh
#!/bin/sh
set -eu

main() {
	case "${1-}" in
	*[!0-9a-f]* | "") echo "deploy: not a commit hash" >&2; exit 2 ;;
	esac
	if [ "$#" -ne 1 ] || [ "${#1}" -ne 40 ]; then
		echo "deploy: not a commit hash" >&2
		exit 2
	fi
	H=$1
	cd "$(dirname "$0")/.."
	git fetch origin master
	if ! git merge-base --is-ancestor "$H" origin/master; then
		echo "deploy: not a commit of master" >&2
		exit 2
	fi
	git merge --ff-only "$H"
	set -a; . ./.env; set +a
	export DUQ_IMAGE="${DUQ_IMAGE%:*}:$H"
	docker compose pull
	docker compose up -d --wait
	docker compose cp duq:/usr/local/bin/duq-node /usr/local/bin/duq-node
	/usr/local/bin/duq-node install --env-file "$PWD/.env"
	curl -fsS "http://127.0.0.1:${DUQ_HTTP_PORT}/health" | grep -F "\"version\":\"$H\""
	curl -fsS "http://127.0.0.1:${DUQ_HTTP_PORT}/nodes/${DUQ_NODE_NAME}" | grep -F "\"version\":\"$H\""
}

main "$@"
```

The commands after the two refusals are the ones the pipeline file held before, with two differences: only `master`
is fetched, and the checkout's path comes from the script's own location instead of an argument. A commit unknown to the
checkout makes `git merge-base` fail, which is reported as `not a commit of master`.

A-15 allows a process in another language when the change names the reason: this list of commands must run on the
host before any program of the new revision is there, and it was shell already, inside the pipeline file. A-9 is
reworded (D-5).

Tests, in `test/e2e/deploy_test.go`, run the script from a temporary clone made by `git` in the test:
`TestDeploymentRefusesAnArgumentThatIsNotAHash` and `TestDeploymentRefusesACommitThatIsNotOnMaster`. Both end before
the first Docker command.

### D-4 The deployment job

The `Deploy` step of `.github/workflows/ci.yaml` keeps the "superseded" check and the key and known-hosts files, and
replaces the `ssh ... bash -s` call and its script with two calls:

```sh
S="ssh -o StrictHostKeyChecking=yes -o UserKnownHostsFile=$RUNNER_TEMP/known_hosts -i $RUNNER_TEMP/key $DEPLOY_USER@$DEPLOY_HOST"
if $S id 2> "$RUNNER_TEMP/refusal"; then
  echo "the deployment key ran a command"
  exit 1
fi
grep -Fx "deploy: not a commit hash" "$RUNNER_TEMP/refusal"
$S "$GITHUB_SHA"
```

The first call executes the scenario "Pipeline: deployment key runs nothing but a deployment". Secrets of the
`production` environment: `DEPLOY_USER` is added; `DEPLOY_PATH` is removed from the step and from the environment.

### D-5 Documents

- `docs/architecture.md`, A-9: "No deploy scripts and no generated manifests: the only deployment logic is the fixed
  list of commands in the pipeline's deployment job, which every green push to `master` runs" becomes "No generated
  manifests: the only deployment logic is the fixed list of commands in `deploy/deploy.sh`, which the pipeline's
  deployment job runs on the server for every green push to `master`; the deployment key can run nothing else".
- `AGENTS.md`, repository table: a row `deploy/deploy.sh` — "The deployment commands the production server runs" —
  "Changing how a push reaches production".

## Risks / Trade-offs

- A push to `master` still decides what runs as root on the server: it supplies the image, `compose.yaml`, the node,
  and the script itself. The change closes the theft of the key, not the theft of push rights; those are guarded by
  the repository's rules.
- The holder of the key can deploy an older commit of `master`. It runs code that was already in production.

## Migration Plan

Once, on the production server, after the commit with `deploy/deploy.sh` is in the server's checkout:

1. Create the account: `useradd --system --create-home --shell /bin/sh duq-deploy`.
2. `/etc/sudoers.d/duq-deploy`, mode 0440, checked with `visudo -c`:
   `duq-deploy ALL=(root) NOPASSWD: <checkout>/deploy/deploy.sh`.
3. `~duq-deploy/.ssh/authorized_keys`, mode 0600, one line: the deployment public key prefixed with
   `restrict,command="sudo -n <checkout>/deploy/deploy.sh \"$SSH_ORIGINAL_COMMAND\""`.
4. Remove the deployment key from root's `authorized_keys`.
5. In the repository: add the secret `DEPLOY_USER`, delete `DEPLOY_PATH`.

The checkout stays owned by root, so the account cannot change the script it is allowed to run.

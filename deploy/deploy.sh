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

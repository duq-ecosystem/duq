#!/bin/sh
# Installs Duq on this machine, or upgrades it:
#   curl -fsSL https://raw.githubusercontent.com/duq-ecosystem/duq/master/scripts/install.sh | sudo sh
# DUQ_IMAGE names the image and DUQ_DIR the install directory. The script is one brace group, closed on its last
# line: sh reads a compound command whole before it runs any of it, so a partly downloaded script does nothing.
{
	set -eu
	DUQ_IMAGE=${DUQ_IMAGE:-ghcr.io/duq-ecosystem/duq:latest}
	DUQ_DIR=${DUQ_DIR:-/opt/duq}
	if [ "$(id -u)" != 0 ]; then
		echo "install: run as root" >&2
		exit 1
	fi
	if ! docker compose version >/dev/null 2>&1; then
		echo "install: Docker with the Compose plugin is required" >&2
		exit 1
	fi
	docker pull --quiet "$DUQ_IMAGE" >/dev/null
	mkdir -p "$DUQ_DIR"
	container=$(docker create "$DUQ_IMAGE")
	copied=0
	docker cp --quiet "$container:/usr/local/bin/duq" "$DUQ_DIR/duq.new" || copied=$?
	docker rm "$container" >/dev/null
	[ "$copied" = 0 ] || exit "$copied"
	# A rename replaces the program whole: a running duq keeps its own file.
	mv -f "$DUQ_DIR/duq.new" "$DUQ_DIR/duq"
	export DUQ_IMAGE
	# Piped into sh, the script's standard input is the script itself: the questions are asked on the terminal.
	if [ ! -t 0 ] && (exec </dev/tty) 2>/dev/null; then
		exec "$DUQ_DIR/duq" install </dev/tty
	fi
	exec "$DUQ_DIR/duq" install
}

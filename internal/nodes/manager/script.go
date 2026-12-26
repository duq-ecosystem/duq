package manager

import (
	"context"
	"fmt"
	"strings"
)

const installScriptTemplate = `#!/bin/sh
{
	set -eu
	ORIGIN=%q
	TOKEN=%q
	EXPECTED_ARCH=%q
	OS=$(uname -s)
	ARCH=$(uname -m)
	case "$ARCH" in
		x86_64|amd64) ARCH=amd64 ;;
		aarch64|arm64) ARCH=arm64 ;;
	esac
	if [ "$OS" != "Linux" ]; then
		echo "duq-node install: unsupported OS: $OS (Linux required)" >&2
		exit 1
	fi
	if [ "$ARCH" != "$EXPECTED_ARCH" ]; then
		echo "duq-node install: architecture mismatch ($ARCH != server $EXPECTED_ARCH)" >&2
		exit 1
	fi
	IS_ROOT=0
	if [ "$(id -u)" = "0" ]; then
		IS_ROOT=1
		BIN_DIR="/usr/local/bin"
		CFG_DIR="/etc/duq"
		DATA_DIR="/usr/local/share/duq-node"
	else
		BIN_DIR="${HOME}/.local/bin"
		CFG_DIR="${HOME}/.config/duq"
		DATA_DIR="${HOME}/.local/share/duq-node"
	fi
	mkdir -p "$BIN_DIR" "$CFG_DIR"
	TMP_BIN="${BIN_DIR}/duq-node.new"
	curl --noproxy '*' -fsSL "${ORIGIN}/node-install/${TOKEN}/duq-node" -o "$TMP_BIN"
	chmod 0755 "$TMP_BIN"
	mv -f "$TMP_BIN" "${BIN_DIR}/duq-node"

	VOICE_READY=0
	if [ "$IS_ROOT" = "0" ] && command -v pw-cli >/dev/null 2>&1 && ldconfig -p 2>/dev/null | grep -q 'libopus\.so\.0'; then
		mkdir -p "$DATA_DIR" "${HOME}/.config/pipewire/pipewire.conf.d"
		curl --noproxy '*' -fsSL "${ORIGIN}/node-install/${TOKEN}/voice-assets.tar.gz" | tar -xzf - -C "$DATA_DIR"
		rm -f "${HOME}/.config/pipewire/pipewire.conf.d/duq-echo-cancel.conf"
		cat > "${HOME}/.config/pipewire/pipewire.conf.d/duq-echo-cancel.conf" <<'PWEOF'
context.modules = [
    {   name = libpipewire-module-echo-cancel
        args = {
            library.name = aec/libspa-aec-webrtc
            monitor.mode = true
            capture.props = {
                node.name = "duq-echo-cancel-capture"
            }
            source.props = {
                node.name = "duq-echo-cancel-source"
                node.description = "Duq Microphone (AEC)"
            }
        }
    }
]
PWEOF
		systemctl --user restart pipewire.service >/dev/null 2>&1 || true
		VOICE_READY=1
	fi

	CLAIM=$(curl --noproxy '*' -fsSL -X POST "${ORIGIN}/node-install/${TOKEN}/claim")
	NODE_NAME=$(printf '%%s\n' "$CLAIM" | sed -n '1p')
	CORE_ADDR=$(printf '%%s\n' "$CLAIM" | sed -n '2p')
	NODE_KEY=$(printf '%%s\n' "$CLAIM" | sed -n '3p')
	TLS_PIN=$(printf '%%s\n' "$CLAIM" | sed -n '4p')
	NODE_TITLE=$(printf '%%s\n' "$CLAIM" | sed -n '5p')
	CLIENT_ORIGIN=$(printf '%%s\n' "$CLAIM" | sed -n '6p')
	NODE_ID=$(printf '%%s\n' "$CLAIM" | sed -n '7p')

	ENV_FILE="${CFG_DIR}/${NODE_NAME}.env"
	TMP_ENV="${ENV_FILE}.tmp.$$"
	umask 077
	{
		printf 'DUQ_NODE_NAME=%%s\n' "$NODE_NAME"
		printf 'DUQ_NODE_CORE_ADDR=%%s\n' "$CORE_ADDR"
		printf 'DUQ_NODE_KEY=%%s\n' "$NODE_KEY"
		printf 'DUQ_NODE_TLS_PIN=%%s\n' "$TLS_PIN"
		if [ -n "$NODE_TITLE" ]; then
			printf 'DUQ_NODE_TITLE=%%s\n' "$NODE_TITLE"
		fi
		if [ -n "$CLIENT_ORIGIN" ]; then
			printf 'DUQ_CLIENT_ORIGIN=%%s\n' "$CLIENT_ORIGIN"
		fi
		if [ -n "$NODE_ID" ]; then
			printf 'DUQ_NODE_ID=%%s\n' "$NODE_ID"
		fi
		if [ "$VOICE_READY" = "1" ]; then
			printf 'DUQ_NODE_WAKE_DIR=%%s/wake\n' "$DATA_DIR"
			printf 'DUQ_NODE_WAKE_THRESHOLD=0.5\n'
			printf 'DUQ_NODE_ONNX_LIB=%%s/lib/libonnxruntime.so\n' "$DATA_DIR"
		fi
	} > "$TMP_ENV"
	chmod 0600 "$TMP_ENV"
	mv -f "$TMP_ENV" "$ENV_FILE"

	if [ "$IS_ROOT" = "1" ]; then
		"${BIN_DIR}/duq-node" install --env-file "$ENV_FILE"
	else
		"${BIN_DIR}/duq-node" install --user --env-file "$ENV_FILE"
	fi
	echo "duq-node installed: ${NODE_NAME} (voice=${VOICE_READY})"
}
`

// Script renders the one-command POSIX sh installer for an unexpired invite token without consuming it.
func (m *Manager) Script(ctx context.Context, rawToken string) (string, bool, error) {
	ok, err := m.ValidInvite(ctx, rawToken)
	if err != nil || !ok {
		return "", false, err
	}
	origin := strings.TrimRight(m.deps.ClientOrigin, "/")
	return fmt.Sprintf(installScriptTemplate, origin, rawToken, m.deps.Arch), true, nil
}

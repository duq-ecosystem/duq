# The image that builds the programs.
ARG BUILDER=ghcr.io/duq-ecosystem/mirror/golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb

FROM ghcr.io/duq-ecosystem/mirror/node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS image-cache
RUN mkdir -p /python /voice-venv /uv /debs

FROM ghcr.io/duq-ecosystem/mirror/node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS web-build
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --ignore-scripts
COPY web/ ./
RUN npm run build

FROM ${BUILDER} AS build
ARG REVISION
WORKDIR /src
COPY . .
COPY --from=web-build /src/internal/webapp/dist ./internal/webapp/dist
RUN : "${REVISION:?build argument REVISION is required}" \
 && CGO_ENABLED=0 go build -trimpath \
      -ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=${REVISION}" \
      -o /out/bin/ ./cmd/duq \
 && CGO_ENABLED=1 go build -trimpath \
      -ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=${REVISION}" \
      -o /out/bin/ ./cmd/duq-node \
 && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
      -ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=${REVISION}" \
      -o /out/bin/duq-node-linux-arm64 ./cmd/duq-node \
 && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
      -ldflags "-H=windowsgui -X github.com/duq-ecosystem/duq/internal/version.Revision=${REVISION}" \
      -o /out/bin/duq-node-windows-amd64.exe ./cmd/duq-node \
 && mkdir -p /out/duq/engine /out/duq/packages /out/duq/certs /out/duq/voice

FROM ghcr.io/duq-ecosystem/mirror/astral/uv:0.14.0@sha256:63f073253f2826c7776cfd6072c08003422c4ada0ed87c7edc734ad2358f2c7f AS uv

FROM ghcr.io/duq-ecosystem/mirror/node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS voice-build
COPY --from=uv /uv /usr/local/bin/uv
ENV UV_PYTHON_INSTALL_DIR=/opt/python UV_LINK_MODE=copy UV_COMPILE_BYTECODE=0
WORKDIR /opt/duq-voice
COPY voice/pyproject.toml voice/uv.lock ./
RUN --mount=from=image-cache,source=/,target=/tmp/cache,ro \
    lockhash=$(sha256sum pyproject.toml uv.lock | sha256sum | cut -d' ' -f1) \
 && if [ -f /tmp/cache/voice-venv/.lockhash ] && [ "$(cat /tmp/cache/voice-venv/.lockhash)" = "$lockhash" ] && [ -n "$(ls -A /tmp/cache/python 2>/dev/null)" ] && [ -d /tmp/cache/voice-venv/.venv ]; then \
      mkdir -p /opt/python \
   && cp -a /tmp/cache/python/. /opt/python/ \
   && cp -a /tmp/cache/voice-venv/.venv /opt/duq-voice/.venv; \
    else \
      mkdir -p /opt/python /root/.cache/uv \
   && (cp -a /tmp/cache/python/. /opt/python/ 2>/dev/null || true) \
   && (cp -a /tmp/cache/uv/. /root/.cache/uv/ 2>/dev/null || true) \
   && uv python install 3.12 \
   && uv sync --frozen --no-dev --no-install-project --no-build --python 3.12 \
   && rm -rf /opt/python/*/lib/python3.12/test /opt/python/*/lib/python3.12/tkinter /opt/python/*/lib/python3.12/idlelib /opt/python/*/lib/python3.12/ensurepip; \
    fi

# The MCP servers published as packages are run by npx, which this image has, and uvx; the engine runtime mounted into
# it needs the C library, which it has too. The voice service uses libopus0 and the bundled Python runtime.
FROM ghcr.io/duq-ecosystem/mirror/node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214
RUN --mount=from=image-cache,source=/,target=/tmp/cache,ro \
    if ls /tmp/cache/debs/*.deb >/dev/null 2>&1; then \
      dpkg -i /tmp/cache/debs/*.deb; \
    else \
      apt-get update && apt-get install -y --no-install-recommends libopus0 && rm -rf /var/lib/apt/lists/*; \
    fi \
 && useradd --uid 65532 --user-group --create-home nonroot
COPY --from=uv /uv /uvx /usr/local/bin/
COPY --from=voice-build /opt/python /opt/python
COPY --from=voice-build /opt/duq-voice/.venv /opt/duq-voice/.venv
COPY voice/pyproject.toml voice/uv.lock /opt/duq-voice/
COPY voice/src /opt/duq-voice/src
COPY voice/wake /opt/duq-voice/wake
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
# The volumes mounted in these directories are created from them, so they are writable by the user nonroot.
COPY --from=build --chown=65532:65532 /out/duq /var/lib/duq
COPY --from=build /out/bin/ /usr/local/bin/
ENV PYTHONPATH=/opt/duq-voice/src
USER 65532:65532
WORKDIR /home/nonroot
ENTRYPOINT ["/usr/local/bin/duq"]

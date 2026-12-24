# The image that builds the programs.
ARG BUILDER=ghcr.io/duq-ecosystem/mirror/golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb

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
 && mkdir -p /out/duq/engine /out/duq/packages /out/duq/certs

FROM ghcr.io/duq-ecosystem/mirror/astral/uv:0.14.0@sha256:63f073253f2826c7776cfd6072c08003422c4ada0ed87c7edc734ad2358f2c7f AS uv

# The MCP servers published as packages are run by npx, which this image has, and uvx; the engine runtime mounted into
# it needs the C library, which it has too.
FROM ghcr.io/duq-ecosystem/mirror/node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214
RUN useradd --uid 65532 --user-group --create-home nonroot
COPY --from=uv /uv /uvx /usr/local/bin/
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
# The volumes mounted in these directories are created from them, so they are writable by the user nonroot.
COPY --from=build --chown=65532:65532 /out/duq /var/lib/duq
COPY --from=build /out/bin/ /usr/local/bin/
USER 65532:65532
WORKDIR /home/nonroot
ENTRYPOINT ["/usr/local/bin/duq"]

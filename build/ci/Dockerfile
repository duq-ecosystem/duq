# The environment of the pipeline: the Go toolchain of the product image, the development tools of tools/*/go.mod as
# binaries, the OpenSpec CLI, the Docker CLI with Compose, and the module and build caches of this module. The pipeline
# rebuilds it when this file, go.mod, go.sum, tools/*/go.mod or tools/*/go.sum change; see .github/workflows/ci.yaml.

# The builder image of the product Dockerfile; the pipeline passes its ARG BUILDER default.
ARG GO_IMAGE

FROM ${GO_IMAGE} AS go
ENV GOTOOLCHAIN=local

FROM go AS tools
WORKDIR /src/tools
COPY tools/ ./
RUN cd deps \
 && go build -o /out/ \
      github.com/bufbuild/buf/cmd/buf \
      github.com/golangci/golangci-lint/v2/cmd/golangci-lint \
      golang.org/x/vuln/cmd/govulncheck \
 && cd ../gitleaks \
 && go build -o /out/ github.com/zricethezav/gitleaks/v8

FROM node:24.24.0-trixie-slim@sha256:dba4ec110a0d6a2f5c030319586a231e634325e344b80577e25f9cbf303aa6f7 AS openspec
RUN npm install --global @fission-ai/openspec@2.4.1

FROM go AS base
COPY --from=docker:29.10.2-cli@sha256:cc8dfc3346c62e18fef4a763004e6a4a09edbe23c2796b5a531bc416fea27439 \
     /usr/local/bin/docker /usr/local/bin/
COPY --from=docker:29.10.2-cli@sha256:cc8dfc3346c62e18fef4a763004e6a4a09edbe23c2796b5a531bc416fea27439 \
     /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/
COPY --from=openspec /usr/local/bin/node /usr/local/bin/
COPY --from=openspec /usr/local/lib/node_modules/@fission-ai/openspec /usr/local/lib/node_modules/@fission-ai/openspec
RUN ln -s ../lib/node_modules/@fission-ai/openspec/bin/openspec.js /usr/local/bin/openspec \
 && git config --system safe.directory '*'
COPY --from=tools /out/ /usr/local/bin/

# The caches are filled by compiling the commit the image is built from: its tests under the race detector, its
# programs as the product image and the tests build them, the linter's analysis and the code generator. A later commit
# reuses every entry whose inputs it has not changed.
FROM base AS warm
WORKDIR /src
COPY . .
RUN go mod download \
 && go test -race -count=1 -exec /bin/true ./... \
 && CGO_ENABLED=0 go build -o /tmp/programs/ ./cmd/duq ./cmd/duq-node \
 && go build -race -o /tmp/programs-race/ ./cmd/duq ./cmd/duq-node \
 && go tool protoc-gen-go --version \
 && golangci-lint run \
 && find /go/pkg/mod/cache/download -name '*.zip' -delete

FROM base
COPY --from=warm /go/pkg/mod /go/pkg/mod
COPY --from=warm /root/.cache /root/.cache

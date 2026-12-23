# The environment of the pipeline: the Go toolchain of the product image, the development tools of tools/*/go.mod as
# binaries, the OpenSpec CLI, the Docker CLI with Compose, and the module and build caches of this module. The workflow
# .github/workflows/environment.yaml builds it at every push to a branch, reusing the layers of the previous build
# from the registry cache ghcr.io/duq-ecosystem/duq-ci-cache: only the stage warm copies the files of the branch.

# The builder image of the product Dockerfile; the pipeline passes its ARG BUILDER default.
ARG GO_IMAGE

FROM ${GO_IMAGE} AS dist
# The toolchain's own test suite and the test data of the standard library are never read by the pipeline.
RUN rm -r /usr/local/go/test \
 && find /usr/local/go/src -type d -name testdata -prune -exec rm -r {} +

# The Go distribution of the builder image on a slim Debian of the same release, with what the race detector (cgo) and
# the checks need from the system; curl for the Claude CLI's installer command, which the adapter's contract test runs.
FROM ghcr.io/duq-ecosystem/mirror/debian:13.8-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS go
RUN apt-get update \
 && apt-get install --yes --no-install-recommends ca-certificates curl gcc git libc6-dev libstdc++6 \
 && rm -rf /var/lib/apt/lists/*
COPY --from=dist /usr/local/go /usr/local/go
ENV GOPATH=/go PATH=/go/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    GOTOOLCHAIN=local

FROM go AS tools
WORKDIR /src/tools
COPY tools/ ./
# The tools are built without the symbol table and debug information, which only a debugger of the tools reads.
RUN cd deps \
 && go build -ldflags='-s -w' -o /out/ \
      github.com/bufbuild/buf/cmd/buf \
      github.com/golangci/golangci-lint/v2/cmd/golangci-lint \
      golang.org/x/vuln/cmd/govulncheck \
 && cd ../gitleaks \
 && go build -ldflags='-s -w' -o /out/ github.com/zricethezav/gitleaks/v8

FROM ghcr.io/duq-ecosystem/mirror/docker:29.10.2-cli@sha256:cc8dfc3346c62e18fef4a763004e6a4a09edbe23c2796b5a531bc416fea27439 AS docker-cli

FROM ghcr.io/duq-ecosystem/mirror/node:24.24.0-trixie-slim@sha256:dba4ec110a0d6a2f5c030319586a231e634325e344b80577e25f9cbf303aa6f7 AS openspec
RUN npm install --global --ignore-scripts @fission-ai/openspec@2.4.1 @commitlint/cli@21.3.0

FROM go AS base
COPY --from=docker-cli /usr/local/bin/docker /usr/local/bin/
COPY --from=docker-cli /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/
COPY --from=openspec /usr/local/bin/node /usr/local/bin/
COPY --from=openspec /usr/local/lib/node_modules/@fission-ai/openspec /usr/local/lib/node_modules/@fission-ai/openspec
COPY --from=openspec /usr/local/lib/node_modules/@commitlint /usr/local/lib/node_modules/@commitlint
RUN ln -s ../lib/node_modules/@fission-ai/openspec/bin/openspec.js /usr/local/bin/openspec \
 && ln -s ../lib/node_modules/@commitlint/cli/cli.js /usr/local/bin/commitlint \
 && git config --system safe.directory '*' \
 && openspec --version \
 && commitlint --version
COPY --from=tools /out/ /usr/local/bin/

# The caches are filled by compiling the commit the image is built from: its tests under the race detector and with
# the coverage the step Tests counts, its programs as the product image and the tests build them, the linter's
# analysis and the code generator. A later commit
# reuses every entry whose inputs it has not changed. The source is compiled in the directory the pipeline's steps
# compile it in, since the build cache keys the packages of this module by their directory. The test data of the
# downloaded modules is removed before anything is compiled: no build reads it, and a build that did would fail here.
FROM base AS warm
ARG WORKSPACE
WORKDIR ${WORKSPACE}
COPY . .
RUN : "${WORKSPACE:?build argument WORKSPACE is required}" \
 && go mod download \
 && chmod -R u+w /go/pkg/mod \
 && find /go/pkg/mod -path /go/pkg/mod/cache -prune -o -type d -name testdata -prune -exec rm -r {} + \
 && go test -race -count=1 -coverpkg=./... -exec /bin/true ./... \
 && CGO_ENABLED=0 go build -trimpath -o /tmp/programs/ ./cmd/duq ./cmd/duq-node \
 && go build -race -buildvcs=false -o /tmp/programs-race/ ./cmd/duq ./cmd/duq-node \
 && go tool protoc-gen-go --version \
 && golangci-lint run \
 && find /go/pkg/mod/cache/download -name '*.zip' -delete \
 && find /root/.cache -type f -exec touch --date=@4102444800 {} +

# Every cache entry is dated 2100-01-01. The go command rewrites the time of an entry it uses that is older than an
# hour, which in a container copies the whole file out of the image layer, and it deletes entries older than five
# days; an entry dated in the future is neither rewritten nor deleted.
FROM base
COPY --from=warm /go/pkg/mod /go/pkg/mod
COPY --from=warm /root/.cache /root/.cache

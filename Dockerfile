FROM golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build
ARG REVISION
WORKDIR /src
COPY . .
RUN : "${REVISION:?build argument REVISION is required}" \
 && CGO_ENABLED=0 go build \
      -ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=${REVISION}" \
      -o /out/ ./cmd/duq ./cmd/duq-node

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/duq /out/duq-node /usr/local/bin/
ENTRYPOINT ["/usr/local/bin/duq"]

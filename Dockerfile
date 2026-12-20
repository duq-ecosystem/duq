# The image that builds the programs. The pipeline passes its CI environment image, which is built from this one and
# holds warm module and build caches.
ARG BUILDER=ghcr.io/duq-ecosystem/mirror/golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb

FROM ${BUILDER} AS build
ARG REVISION
WORKDIR /src
COPY . .
RUN : "${REVISION:?build argument REVISION is required}" \
 && CGO_ENABLED=0 go build -trimpath \
      -ldflags "-X github.com/duq-ecosystem/duq/internal/version.Revision=${REVISION}" \
      -o /out/ ./cmd/duq ./cmd/duq-node \
 && mkdir /out/engine

# The engine runtime mounted into this image needs the C library, so the base image has one.
FROM gcr.io/distroless/base-debian12:nonroot@sha256:7f0c72cd138b442ae0deeb69c08b1acf5525439ba251a49ad93c320a061567e5
COPY --from=build /out/duq /out/duq-node /usr/local/bin/
# The volume mounted here is created from this directory, so it is writable by the user nonroot.
COPY --from=build --chown=nonroot:nonroot /out/engine /var/lib/duq/engine
ENTRYPOINT ["/usr/local/bin/duq"]

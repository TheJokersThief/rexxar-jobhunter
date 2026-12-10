# syntax=docker/dockerfile:1

# Bazel runs on the build machine and cross-compiles, so no step is emulated.
FROM --platform=$BUILDPLATFORM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e AS source
ARG BUILDARCH
# Nothing is compiled with C, but Bazel stops if it finds no C compiler.
RUN apt-get update \
    && apt-get install --yes --no-install-recommends ca-certificates curl gcc libc6-dev \
    && rm -rf /var/lib/apt/lists/*
# The version of mise.toml. .bazelversion selects the version of Bazel.
RUN case "$BUILDARCH" in \
      amd64) sum=37c6c243a5a0d2cb6a16a74012c108c47ae9eb5c0455251881e66e7f393a4ce1 ;; \
      arm64) sum=202bd85dfd6b427187ffa0cf4892dbae7796ddd37a66f69c75519260492c4aaf ;; \
      *) echo "no bazelisk for $BUILDARCH" >&2; exit 1 ;; \
    esac \
    && curl -fsSL -o /usr/local/bin/bazelisk \
      "https://github.com/bazelbuild/bazelisk/releases/download/v1.31.0/bazelisk-linux-$BUILDARCH" \
    && echo "$sum  /usr/local/bin/bazelisk" | sha256sum --check \
    && chmod +x /usr/local/bin/bazelisk
WORKDIR /src
COPY . .
# build-server <os>_<arch> <output file>
RUN printf '%s\n' '#!/bin/sh' 'set -eu' \
      'bazelisk build --platforms="@io_bazel_rules_go//go/toolchain:$1" //backend/cmd/server' \
      'install -D bazel-bin/backend/cmd/server/server_/server "$2"' \
    > /usr/local/bin/build-server && chmod +x /usr/local/bin/build-server

# The plain binaries of a release: docker build --target binaries --output dist .
# Two Bazel servers cannot use one cache at the same time, so the cache is locked.
FROM source AS cross
RUN --mount=type=cache,target=/root/.cache,sharing=locked \
    for platform in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do \
      build-server "$platform" "/out/$platform/rexxar-server" || exit 1; \
    done

FROM scratch AS binaries
COPY --from=cross /out/ /

FROM source AS build
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/root/.cache,sharing=locked \
    build-server "${TARGETOS}_${TARGETARCH}" /out/rexxar-server && mkdir /out/data

# No RUN here: it would need emulation for the other architecture.
FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
LABEL org.opencontainers.image.source=https://github.com/TheJokersThief/rexxar-jobhunter
COPY --from=build /out/rexxar-server /usr/local/bin/rexxar-server
# A new named volume takes the owner of this directory.
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/ || exit 1
# A container is reached from outside its own loopback. Publish the port on the
# loopback of the host, and set an access token.
ENTRYPOINT ["rexxar-server"]
CMD ["-addr", "0.0.0.0:8080", "-db", "/data/rexxar.db"]

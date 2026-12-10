# syntax=docker/dockerfile:1.7
# The NEXIQ cloud image: one binary (api, gateway, worker, migrate) with the
# admin web app embedded, plus nexiqctl; and the media worker's image (the
# media-worker target, with ffmpeg). Author: Arshad Aiyoob
# https://github.com/arshadaiyoob
# Build from the repository root:
#
#   docker build -f cloud/Dockerfile --build-arg VERSION=v1.2.3 -t nexiq-cloud .
#
# Multi-arch builds need no emulation: the Node and Go stages run on the build
# platform and cross-compile, and the final stage only copies files.
#   docker buildx build --platform linux/amd64,linux/arm64 -f cloud/Dockerfile .
ARG GO_VERSION=1.26.11
ARG NODE_VERSION=22.22

FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-bookworm-slim AS admin
WORKDIR /src/apps/admin
COPY apps/admin/package.json apps/admin/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY apps/admin/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src/cloud
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
# The device protocol module is a sibling the cloud's go.mod replaces in.
COPY protocol/devicewire/ /src/protocol/devicewire/
COPY cloud/go.mod cloud/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download && go mod verify
COPY cloud/ ./
COPY --from=admin /src/apps/admin/dist/ ./internal/web/dist/
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    export GOOS="$TARGETOS" GOARCH="${TARGETARCH:-$(go env GOARCH)}" && \
    go build -trimpath -ldflags "-s -w -X github.com/nexiq/signage/cloud/internal/obs.Version=${VERSION}" \
      -o /out/nexiq-cloud ./cmd/nexiq-cloud && \
    go build -trimpath -ldflags "-s -w" -o /out/nexiqctl ./cmd/nexiqctl

# The media worker (`--target media-worker`, image nexiq-media-worker): the
# same binary with ffmpeg, which converts uploads. Its own image so the API
# image stays distroless, and its own Deployment so ffmpeg never competes
# with the API for a CPU.
FROM debian:bookworm-slim AS media-worker
# hadolint ignore=DL3008
RUN apt-get update \
    && apt-get install -y --no-install-recommends ffmpeg ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/* \
    && useradd --uid 65532 --user-group --no-create-home --shell /usr/sbin/nologin nonroot
COPY --from=build /out/nexiq-cloud /usr/local/bin/
USER 65532:65532
EXPOSE 9090
ENTRYPOINT ["/usr/local/bin/nexiq-cloud"]
CMD ["media-worker"]

# The cloud image (the default target). distroless/static: no shell or
# package manager; ships CA certificates and tzdata; runs as an unprivileged
# user.
FROM gcr.io/distroless/static-debian12:nonroot AS cloud
COPY --from=build /out/nexiq-cloud /out/nexiqctl /usr/local/bin/
USER nonroot:nonroot
# 8787: API, web app and device gateway. 9090: probes and metrics (internal).
EXPOSE 8787 9090
ENTRYPOINT ["/usr/local/bin/nexiq-cloud"]
CMD ["all"]

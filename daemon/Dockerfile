# syntax=docker/dockerfile:1.7
# Cross-compile nexiqd for the appliance (linux/arm64) without a local Go
# toolchain:  docker build --target export -o type=local,dest=../build .
# The OS image does not use this: Buildroot builds nexiqd from the same sources.
ARG GO_VERSION=1.26.11

FROM golang:${GO_VERSION}-bookworm AS build
WORKDIR /src
# Dependencies are vendored: the build needs no network.
ENV CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOFLAGS=-mod=vendor GOTOOLCHAIN=local
COPY . .
ARG VERSION=dev
RUN go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/nexiqd ./cmd/nexiqd

# nexiq-sim: simulated screens (real agents on fake hardware) for compose,
# end-to-end and load tests. Built for the machine it runs on.
#   docker build --target sim -t nexiq-sim .
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm AS sim-build
ARG TARGETOS TARGETARCH
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-mod=vendor GOTOOLCHAIN=local
COPY . .
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w" -o /out/nexiq-sim ./cmd/nexiq-sim

FROM gcr.io/distroless/static-debian12:nonroot AS sim
COPY --from=sim-build /out/nexiq-sim /usr/local/bin/nexiq-sim
ENV NEXIQ_SIM_DATA=/tmp/nexiq-sim NEXIQ_SIM_STATUS=0.0.0.0:7070
EXPOSE 7070
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/nexiq-sim"]

# The default target (last): the appliance binary.
FROM scratch AS export
COPY --from=build /out/nexiqd /nexiqd
USER 65534:65534

# Build environment for the NEXIQ appliance OS image.
# Author: Arshad Aiyoob · https://github.com/arshadaiyoob
#
# Buildroot requires Linux; this container is how the image is built from
# Windows or macOS hosts. The Buildroot tree itself MUST live on a Linux-native
# filesystem (a Docker named volume) — never a bind mount from the host, which
# on Windows is case-insensitive and slow and breaks Buildroot hours into a
# build. os/docker/build.sh enforces that.
FROM debian:bookworm-slim

ENV DEBIAN_FRONTEND=noninteractive

# Buildroot's mandatory and recommended host packages, plus what our
# post-image steps need: dosfstools/mtools (boot.vfat and mdir assertions),
# squashfs-tools (unsquashfs assertions), imagemagick (splash BMP conversion),
# libconfuse-dev (genimage).
# Package versions float with Debian bookworm's stable updates on purpose:
# the build is reproducible through the pinned Buildroot tree, not the host.
# hadolint ignore=DL3008
RUN apt-get update && apt-get install -y --no-install-recommends \
      build-essential \
      bc \
      bison \
      flex \
      bzip2 \
      cpio \
      cryptsetup-bin \
      device-tree-compiler \
      file \
      git \
      gzip \
      libncurses-dev \
      libssl-dev \
      patch \
      perl \
      python3 \
      python3-setuptools \
      rsync \
      sed \
      tar \
      unzip \
      u-boot-tools \
      wget \
      xz-utils \
      ca-certificates \
      dosfstools \
      mtools \
      squashfs-tools \
      e2fsprogs \
      parted \
      fdisk \
      imagemagick \
      netpbm \
      libconfuse-dev \
      pkg-config \
    && rm -rf /var/lib/apt/lists/*

# Buildroot refuses to run as root.
RUN useradd -m -u 1000 -s /bin/bash br \
    && mkdir -p /work /dl \
    && chown br:br /work /dl

USER br
WORKDIR /work

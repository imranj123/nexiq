# Builds and tests the shell on Linux: headless goldens render through Mesa's
# llvmpipe (EGL surfaceless), and the DRM backend compiles against libdrm/gbm.
FROM debian:trixie-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
      build-essential cmake ninja-build pkgconf git ca-certificates \
      libdrm-dev libgbm-dev libegl-dev libgles-dev libegl-mesa0 libgl1-mesa-dri \
      libfreetype-dev libharfbuzz-dev libturbojpeg0-dev libpng-dev libwebp-dev liblcms2-dev \
      nlohmann-json3-dev libcurl4-openssl-dev libxkbcommon-dev \
      libgstreamer1.0-dev libgstreamer-plugins-base1.0-dev gstreamer1.0-plugins-base gstreamer1.0-plugins-good \
      gstreamer1.0-libav gstreamer1.0-tools \
      libgtest-dev clang-format clang-tidy \
    && rm -rf /var/lib/apt/lists/*

ENV EGL_PLATFORM=surfaceless LIBGL_ALWAYS_SOFTWARE=1

# Build as a normal user by default. The content-identity test checks that the
# shell drops root before it opens content, so it needs root: CI's test step
# asks for it with `--user 0`, and the test skips without it.
RUN useradd -m -u 1000 -s /bin/sh builder
USER builder
WORKDIR /shell

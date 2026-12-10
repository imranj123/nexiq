# 0029 — Host Rhea system UI inside the NEXIQ shell

Status: Accepted design by owner on 2026-10-31; opt-in implementation, hardware gate open.

## Context

The owner approved Rhea for the system interface while preserving Pi support,
content-first startup and the existing shell compositor. ADR 0025 gives the shell
DRM ownership and keeps media in an isolated content process. Rhea 0.1 supplies a
null window platform, custom rendering and injected input, but its native Linux
window backend requires X11 and its GPU renderer uses Vulkan.

## Decision

Keep ADR 0025's display, input, process, controller and protocol boundaries. Add a
hosted Rhea UI path using its null platform and a custom GLES2 drawing adapter on
the shell render thread. No second window system, Vulkan requirement or present
loop is introduced. Retain the approved TV kit and text shaping rather than
substituting desktop themes. Pin source and record local patches with provenance.

Prove a Settings page behind an explicit development build option before migrating
the interface. Desktop/headless tests must pass first; enabling the default UI
requires the Pi 3 over-video checkpoint in the approved implementation plan.

## Consequences

Rhea is a UI dependency, not a replacement for the kernel, daemon, compositor or
media isolation. Existing screen ids/controllers/preview fixtures remain stable.
Pre-1.0 API changes are adopted deliberately through a new pin. Runtime packages
exclude web, examples, Vulkan and host XML compilation. Unsupported rendering
primitives must be diagnosed rather than silently omitted.

The broader protected-management and multi-output work has its own contract and
hardware gates; this decision does not qualify either custom board or authorize
production fuse programming.

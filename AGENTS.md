# NEXIQ — agent guide

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The whole repository works to [agent-skills](https://github.com/addyosmani/agent-skills): a set of
engineering workflows, from spec to ship. In Claude Code the plugin is enabled in
`.claude/settings.json` (`agent-skills@addy-agent-skills`), so opening the repo offers to install it.
Other agents can install it with `npx skills add addyosmani/agent-skills`.

**Start every task with `using-agent-skills`**, and follow the skill for the phase you're in. Its
operating behaviours apply throughout: surface assumptions, stop on confusion, push back when
warranted, keep changes small, and verify before saying something works.

## Where the skills meet this repository

| Phase | Skill (command) | Here |
|---|---|---|
| Define | `spec-driven-development` (`/spec`) | Specs live in `docs/superpowers/specs/`. The platform design is `2026-09-25-production-platform-design.md`; mark phases there as they land |
| Decide | `documentation-and-adrs` | An irreversible or cross-cutting decision is an ADR in `docs/adr/`, listed in its README |
| Plan | `planning-and-task-breakdown` (`/plan`) | Plans live in `docs/superpowers/plans/<date>-<phase>.md`, with tasks as checkboxes. Mark each one done with a short status, and record any deviation from the plan there |
| Build | `incremental-implementation` (`/build`) | One commit per task: a Conventional Commit subject (`feat(cloud): …`), explicit paths staged, never someone's unrelated work |
| Test | `test-driven-development` (`/test`) | Each area's own suite (below). A protocol change passes its shared fixtures and vectors in `protocol/` on every side |
| Review | `code-review-and-quality` (`/review`), `security-and-hardening` | Threat model: `docs/security/threat-model.md`. Update it when a change adds a boundary or an asset |
| Ship | `shipping-and-launch` (`/ship`), `ci-cd-and-automation` | Runbooks live in `docs/runbooks/`, and the launch checklist is `docs/launch/go-no-go.md` |
| UI | `frontend-ui-engineering`, `browser-testing-with-devtools` | Admin web: shadcn/ui on Tailwind v4, under a strict CSP (inline styles only with the page's nonce, no inline scripts). Mobile: `apps/mobile/AGENTS.md` |

Area guides are more specific, and win where they differ:
- `apps/mobile/AGENTS.md`: platform-native UI, the kit, Expo SDK 58, lessons from device testing;
- `player/AGENTS.md`: drawing on a Pi 3, video, the TV's words;
- `shell/AGENTS.md`: NEXIQ OS 1's system interface in C++ (building, writing code, shader precision),
  and `shell/PREVIEW.md` for seeing a screen without a TV;
- `os/AGENTS.md`: builds and updates, reading a Pi's log, what the hardware taught us;
- `apps/admin/AGENTS.md`: CSP, generated clients, telemetry;
- `apps/flasher/AGENTS.md`: the desktop flasher (Tauri, Lime), disk safety rules.

Claude Code reads each folder's `CLAUDE.md`, which points at its `AGENTS.md`; Cursor and other agents
read the `AGENTS.md` files directly. Keep them the one place these rules live.

## Checks by area

| Area | Before calling it done |
|---|---|
| `cloud/` | `go test ./...` and golangci-lint. After schema or API changes, regenerate sqlc, the OpenAPI spec and the clients |
| `daemon/` | `go test ./...` and `GOOS=linux golangci-lint run ./...`, with `go mod vendor` after dependency changes (`internal/sdnotify` fails on macOS only) |
| `apps/admin/` | `npx tsc -b`, `npx eslint`, `npx vitest run`, `npx prettier --check` |
| `apps/flasher/` | `npx tsc -b`, `npx vitest run`, the Lime lint, and in `src-tauri/`: `cargo fmt --check`, `cargo clippy --all-targets -- -D warnings`, `cargo test` |
| `apps/mobile/` | `npx tsc --noEmit`, `npm test -- --ci`, `node scripts/check-palette-scope.mjs`, and a device run for Compose or SwiftUI changes |
| `player/` | `flutter analyze` and `flutter test` (goldens are rendered on amd64) |
| `shell/` | `cmake --workflow dev` (Mac) and `cmake --workflow test` in `shell/docker` (Linux, headless, ASan/UBSan); `clang-format` |
| `os/` | `os/tests/run-all.sh`. Regenerate defconfigs with `NEXIQ_PLATFORM=linux/amd64 os/docker/gen-defconfigs.sh` |
| `protocol/` | Additive changes only, each with a fixture and schema (`protocol/README.md`); `shell-preview/` is checked by the shell's tests |

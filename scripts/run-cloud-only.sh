#!/usr/bin/env bash
set -euo pipefail
export PATH="$HOME/.local/bin:$PATH"
if command -v mise >/dev/null 2>&1; then eval "$(mise activate bash)"; fi
cd "/mnt/c/Users/D E L L/brother-nexiq"
mise exec -- task test:cloud

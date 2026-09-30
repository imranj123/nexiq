#!/usr/bin/env bash
#
# NEXIQ Android build manager — mac / linux.
#
# A menu rather than a one-shot script, because the things that go wrong here
# are stateful: a stale Metro holding 8081, a squatter on 8787 that outranks the
# cloud server, an `adb reverse` Expo overwrote during its own build. Those are
# easier to see and end than to guess at.
#
# The ordering rule the "Run on device" option exists to enforce:
# `expo run:android` adds its own `tcp:8787 -> tcp:8787` forward, which sends
# the app to whatever is listening on 8787 on this machine rather than to the
# cloud dev server. So the build runs with its bundler off, the forwards are
# applied after it, and Metro is started last — on a port that has been checked
# to be free, since Metro silently moves to 8082 otherwise and the forward then
# points at nothing.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

METRO_PORT="${METRO_PORT:-8081}"
CLOUD_PORT="${CLOUD_PORT:-8788}"
APP_PORT=8787            # what the app asks for; forwarded to CLOUD_PORT
REPO_ROOT="$(cd ../.. && pwd)"

bold=$'\033[1m'; dim=$'\033[2m'; red=$'\033[31m'; green=$'\033[32m'
yellow=$'\033[33m'; reset=$'\033[0m'

# --- facts -------------------------------------------------------------------

pids_on() {  # pids_on <port>
  if command -v lsof >/dev/null 2>&1; then
    lsof -ti "tcp:$1" -sTCP:LISTEN 2>/dev/null
  elif command -v ss >/dev/null 2>&1; then
    ss -lptnH "sport = :$1" 2>/dev/null | grep -oE 'pid=[0-9]+' | cut -d= -f2 | sort -u
  fi
}

describe_pid() {  # describe_pid <pid>
  ps -p "$1" -o command= 2>/dev/null | cut -c1-60
}

device_line() {
  local list count
  list=$(adb devices -l 2>/dev/null | awk 'NR>1 && $2=="device"')
  count=$(printf '%s\n' "$list" | grep -c . )
  if [ "$count" -eq 0 ]; then
    printf '%snone%s' "$red" "$reset"
  else
    printf '%s%s%s' "$green" "$(printf '%s' "$list" | head -1 | grep -oE 'model:[^ ]+' | cut -d: -f2)" "$reset"
    [ "$count" -gt 1 ] && printf ' %s(+%d more)%s' "$dim" "$((count - 1))" "$reset"
  fi
}

port_line() {  # port_line <port> <what-should-be-there>
  local pids; pids=$(pids_on "$1")
  if [ -z "$pids" ]; then
    printf '%sfree%s' "$dim" "$reset"
  else
    printf '%sin use%s %spid %s%s' "$yellow" "$reset" "$dim" "$(printf '%s' "$pids" | tr '\n' ' ')" "$reset"
  fi
}

status() {
  printf '\n  %sDevice%s    %s\n' "$bold" "$reset" "$(device_line)"
  printf '  %sMetro%s     port %-5s %s\n' "$bold" "$reset" "$METRO_PORT" "$(port_line "$METRO_PORT")"
  printf '  %sCloud%s     port %-5s %s\n' "$bold" "$reset" "$CLOUD_PORT" "$(port_line "$CLOUD_PORT")"
  printf '  %sForwards%s  ' "$bold" "$reset"
  local fw; fw=$(adb reverse --list 2>/dev/null | awk '{print $2" -> "$3}' | paste -sd', ' -)
  printf '%s\n' "${fw:-${dim}none${reset}}"
}

banner() {
  clear 2>/dev/null
  printf '%s' "$bold"
  cat <<'ART'
   _  _  ___ __  __ ___   ___
  | \| || __|\ \/ /|_ _| / _ \
  | .` || _|  >  <  | | | (_) |
  |_|\_||___|/_/\_\|___| \__\_\
            Android build manager
ART
  printf '%s' "$reset"
}

# --- actions -----------------------------------------------------------------

require_device() {
  if [ -z "$(adb devices | awk 'NR>1 && $2=="device"')" ]; then
    printf '\n  %sNo device.%s Plug one in, or pair over wireless debugging.\n' "$red" "$reset"
    return 1
  fi
}

forwards() {
  adb reverse "tcp:${METRO_PORT}" "tcp:${METRO_PORT}" >/dev/null &&
    printf '  %s->%s metro   %s -> %s\n' "$green" "$reset" "$METRO_PORT" "$METRO_PORT"
  adb reverse "tcp:${APP_PORT}" "tcp:${CLOUD_PORT}" >/dev/null &&
    printf '  %s->%s cloud   %s -> %s\n' "$green" "$reset" "$APP_PORT" "$CLOUD_PORT"
}

free_metro_port() {
  local pids; pids=$(pids_on "$METRO_PORT")
  [ -z "$pids" ] && return 0
  printf '\n  Port %s is held by:\n' "$METRO_PORT"
  for pid in $pids; do printf '    %s  %s\n' "$pid" "$(describe_pid "$pid")"; done
  printf '  Metro would move to another port and the forward would point at nothing.\n'
  read -r -p "  End it? [y/N] " yn
  case "$yn" in [yY]*) for pid in $pids; do kill "$pid" 2>/dev/null; done; sleep 1 ;; *) return 1 ;; esac
}

run_on_device() {
  require_device || return
  printf '\n%s==> Building and installing%s (bundler off; started last)\n' "$bold" "$reset"
  npx expo run:android --no-bundler "$@" || return
  printf '\n%s==> Port forwards%s\n' "$bold" "$reset"
  forwards
  free_metro_port || printf '  %sContinuing; Metro will pick another port.%s\n' "$yellow" "$reset"
  printf '\n%s==> Metro%s\n' "$bold" "$reset"
  npx expo start --dev-client --port "$METRO_PORT"
}

start_metro() {
  free_metro_port || printf '  %sContinuing; Metro will pick another port.%s\n' "$yellow" "$reset"
  npx expo start --dev-client --port "$METRO_PORT"
}

start_cloud() {
  printf '\n  Starting the cloud dev server on %s (Ctrl+C to stop)\n\n' "$CLOUD_PORT"
  (cd "$REPO_ROOT" && NEXIQ_API_ADDR=":${CLOUD_PORT}" node cloud/dev-server.mjs)
}

stop_menu() {
  printf '\n  %sWhat is listening%s\n' "$bold" "$reset"
  local any=0
  for port in "$METRO_PORT" 8082 "$APP_PORT" "$CLOUD_PORT"; do
    for pid in $(pids_on "$port"); do
      any=1
      printf '    %-6s %-7s %s\n' "$port" "$pid" "$(describe_pid "$pid")"
    done
  done
  [ "$any" -eq 0 ] && { printf '    %snothing on %s, 8082, %s, %s%s\n' "$dim" "$METRO_PORT" "$APP_PORT" "$CLOUD_PORT" "$reset"; return; }
  read -r -p $'\n  PID to end (or "all", blank to cancel): ' answer
  case "$answer" in
    "") ;;
    all) for port in "$METRO_PORT" 8082 "$APP_PORT" "$CLOUD_PORT"; do
           for pid in $(pids_on "$port"); do kill "$pid" 2>/dev/null && printf '  ended %s\n' "$pid"; done
         done ;;
    *) kill "$answer" 2>/dev/null && printf '  ended %s\n' "$answer" || printf '  %scould not end %s%s\n' "$red" "$answer" "$reset" ;;
  esac
}

# --- menu --------------------------------------------------------------------

while true; do
  banner
  status
  cat <<MENU

  ${bold}1${reset}  Run on device        build, install, forward, then Metro
  ${bold}2${reset}  Metro only
  ${bold}3${reset}  Cloud dev server     on ${CLOUD_PORT}
  ${bold}4${reset}  Re-apply forwards    ${APP_PORT} -> ${CLOUD_PORT}, ${METRO_PORT} -> ${METRO_PORT}
  ${bold}5${reset}  Stop a process       free a held port
  ${bold}6${reset}  Refresh
  ${bold}q${reset}  Quit
MENU
  read -r -p $'\n  > ' choice
  case "$choice" in
    1) run_on_device "$@" ;;
    2) start_metro ;;
    3) start_cloud ;;
    4) require_device && { printf '\n'; forwards; } ;;
    5) stop_menu ;;
    6) continue ;;
    q|Q) exit 0 ;;
    *) continue ;;
  esac
  read -r -p $'\n  Enter to return to the menu '
done

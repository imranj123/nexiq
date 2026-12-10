#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh
P=os/buildroot/package/nexiq-shell
D=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiqd.service
assert_grep "$P/nexiq-shell.mk" 'nexiq-content -1 nexiq-content -1.*nexiq,video,render' 'content has a distinct account and read-only device/cache groups'
assert_grep "$P/nexiq-shell.service" '^Environment=NEXIQ_CONTENT_USER=nexiq-content$' 'the content child must drop privilege before decoding'
assert_grep "$P/nexiq-shell.service" '^Environment=NEXIQ_MANAGEMENT_SOCKET=/run/nexiq/management.sock$' 'the shell uses the private management socket'
assert_grep "$D" '^RuntimeDirectoryMode=0700$' 'content cannot traverse the management runtime directory'
assert_grep "$D" 'EnvironmentFile=-/usr/lib/nexiq/shell-policy.env' 'daemon protection is selected per image'
T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/usr/bin"
touch "$T/usr/bin/nexiq-shell"
chmod +x "$T/usr/bin/nexiq-shell"
block="$(sed -n '/^# --- OS 1 protected management policy/,/^# --- end OS 1 protected management policy/p' os/buildroot/board/nexiq/common/post-build.sh)"
enable_unit() { :; }
export -f enable_unit
TARGET_DIR="$T" NEXIQ_BOARD=rpi3_64_os1 bash -c "$block"
assert_grep "$T/usr/lib/nexiq/shell-policy.env" '^NEXIQ_MANAGEMENT_DIR=/run/nexiq$' 'OS 1 enables daemon enforcement'
assert_grep "$T/usr/lib/nexiq/shell-policy.env" '^NEXIQ_FLAT_BACKDROP=1$' 'Pi 3 uses an inexpensive backdrop'
TARGET_DIR="$T" NEXIQ_BOARD=rpi5_os1 bash -c "$block"
assert_no_grep "$T/usr/lib/nexiq/shell-policy.env" '^NEXIQ_FLAT_BACKDROP=' 'the faster boards use live backdrop blur'
rm "$T/usr/bin/nexiq-shell"
TARGET_DIR="$T" bash -c "$block"
[ ! -e "$T/usr/lib/nexiq/shell-policy.env" ] && pass 'reused OS 0 target removes the OS 1 policy' || fail 'OS 1 policy survived on OS 0'
check="$PWD/os/ble/check-grant-keys.py"
python3 "$check" os/ble/dev-grant-keys && pass 'development approval keys validate' || fail 'development keyring invalid'
for kind in missing empty malformed duplicate; do
  key="$T/$kind"
  case "$kind" in
    missing) ;;
    empty) : >"$key" ;;
    malformed) printf 'kid invalid-base64\n' >"$key" ;;
    duplicate) cat os/ble/dev-grant-keys os/ble/dev-grant-keys >"$key" ;;
  esac
  if python3 "$check" "$key" >"$T/log" 2>&1; then fail "$kind approval trust accepted"; else pass "$kind approval trust refused"; fi
done
finish

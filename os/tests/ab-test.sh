#!/usr/bin/env bash
# The emulated A/B update test (os/qemu/ab-*.{sh,py}). QEMU and a Pi image only
# exist on the runner, where os-image.yml runs it nightly; here the parts are
# checked: the harness's serial-console handling against a local shell, and
# the bundle/USB-stick preparation against a fake Buildroot output.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

Q=os/qemu
W=.github/workflows/os-image.yml
for f in ab-prepare.sh ab-bundles.sh ab-test.py; do
  assert_file "$Q/$f"
  [ -x "$Q/$f" ] && pass "$f is executable" || fail "$f is not executable"
done
assert_grep "$Q/ab-test.py" '"-no-reboot"'                 'every reboot ends QEMU, so the harness sees it'
assert_grep "$Q/ab-test.py" '"-nic", "none"'               'the emulated unit reaches no real cloud'
for s in 'first boot' 'update' 'power cut during an install' 'broken update rolls back' 'recovery installs what it finds'; do
  assert_grep "$Q/ab-test.py" "^    \\(\"$s\", " "scenario: $s"
done
assert_grep "$Q/ab-bundles.sh" 'usr/bin/nexiqd'            'the broken bundle breaks nexiqd itself'
assert_grep "$W" 'os/qemu/ab-prepare\.sh'                  'os-image.yml prepares the A/B test'
assert_grep "$W" 'os/qemu/ab-test\.py'                     'and runs it'
assert_grep "$W" 'rpi3_64_prebuilt'                        'on the Pi 3 image'

if ! command -v python3 >/dev/null; then
  printf 'skip: harness self-test (needs python3)\n'; finish
fi

# --- the console against a local shell ----------------------------------------------
out=$(python3 - "$Q/ab-test.py" <<'PY' 2>&1
import importlib.util, subprocess, sys
sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("abtest", sys.argv[1])
ab = importlib.util.module_from_spec(spec); spec.loader.exec_module(ab)

# A getty stand-in: a prompt, then a shell that echoes what it reads (as a tty
# does before stty -echo) and interleaves noise, as a console with kernel
# messages would.
fake = r'''
printf 'Welcome\nnexiq login: '
read -r user
echo "logged in as $user"
while IFS= read -r line; do
  printf '%s\n' "$line"
  printf '[   12.345] some kernel message\n'
  eval "$line"
done
'''
p = subprocess.Popen(["sh", "-c", fake], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
c = ab.Console(p)
c.login(10)
print("login ok")
rc, o = c.sh("echo hello; echo world", timeout=10)
print("sh", rc, "hello" in o and "world" in o)
rc, o = c.sh("false", timeout=10, check=False)
print("status", rc)
try:
    c.sh("exit_code() { return 3; }; exit_code", timeout=10)
    print("no failure raised")
except ab.Failure as e:
    print("failure raised", "exited 3" in str(e))
print("value", repr(c.value("echo 'B'")))
print("value2", repr(c.value("printf '%s' 3")))
try:
    c.expect("never printed", 1)
except ab.Timeout:
    print("timeout raised")
p.stdin.close(); p.wait()
PY
)
grep -qx 'login ok' <<<"$out" && pass 'harness: logs in at the login prompt' || fail "harness login: $out"
grep -qx 'sh 0 True' <<<"$out" && pass 'harness: command output and status, echo and noise ignored' || fail "harness sh: $out"
grep -qx 'status 1' <<<"$out" && pass 'harness: a failing command reports its status' || fail "harness status: $out"
grep -qx 'failure raised True' <<<"$out" && pass 'harness: a failing checked command fails the scenario' || fail "harness check: $out"
grep -qx "value 'B'" <<<"$out" && grep -qx "value2 '3'" <<<"$out" && pass 'harness: reads single values' || fail "harness value: $out"
grep -qx 'timeout raised' <<<"$out" && pass 'harness: waiting has a limit' || fail "harness timeout: $out"

# --- bundles and sticks from a fake build -------------------------------------------
for t in rauc mksquashfs unsquashfs mkfs.vfat mcopy mdir sfdisk partx mkfs.ext4 debugfs; do
  command -v "$t" >/dev/null || { printf 'skip: bundle preparation (needs %s)\n' "$t"; finish; }
done
w="$(mktemp -d)"
trap 'rm -rf "$w"' EXIT
O="$w/output"; I="$O/images"
mkdir -p "$I/rpi-firmware/overlays" "$O/target/etc/rauc" "$O/target/usr/lib" "$w/root/usr/bin" "$w/root/usr/lib" "$w/root/boot" "$w/out"
printf 'VERSION_ID="0.0.0-nightly.20260927"\nVARIANT_ID=development\n' | tee "$O/target/usr/lib/os-release" > "$w/root/usr/lib/os-release"
printf '#!/bin/sh\nexec real-nexiqd "$@"\n' > "$w/root/usr/bin/nexiqd"; chmod 755 "$w/root/usr/bin/nexiqd"
head -c 65536 /dev/urandom > "$w/root/boot/Image"
mksquashfs "$w/root" "$I/rootfs.squashfs" -quiet -noappend >/dev/null
truncate -s 4M "$I/boot.vfat"; mkfs.vfat "$I/boot.vfat" >/dev/null
# The real layout's table (genimage.cfg.in): the image file ends with DATA.
truncate -s 2628M "$I/sdcard.img"
printf 'label-id: 0x0e5f1c2a\nstart=8192,size=524288,type=c\nstart=1056768,size=2097152,type=83\nstart=3153920,size=2097152,type=83\nstart=5251072,size=131072,type=83\n' |
  sfdisk -q "$I/sdcard.img"
for f in u-boot.bin bcm2710-rpi-3-b.dtb rpi-firmware/overlays/miniuart-bt.dtbo; do echo x > "$I/$f"; done
printf '[system]\ncompatible=nexiq-signage-rpi3_64\nbootloader=uboot\n' > "$O/target/etc/rauc/system.conf"

if NEXIQ_BR_OUTPUT="$O" NEXIQ_AB_OUT="$w/out" NEXIQ_REPO="$PWD" GOOD=99.0.1 BROKEN=99.0.2 BOARD=rpi3_64_prebuilt \
    bash "$Q/ab-bundles.sh" >"$w/log" 2>&1; then
  pass 'ab-bundles prepares from a finished build'
else
  fail "ab-bundles failed: $(cat "$w/log")"; finish
fi
[ "$(stat -c %s "$w/out/sd.img")" = $((4 << 30)) ] && pass 'the SD copy is 4 GiB (a power of two, for QEMU)' || fail 'sd.img is not 4 GiB'
p4=$(partx -g -o START,SECTORS -n 4 "$w/out/sd.img" | tr -s ' ')
[ "$p4" = " 5251072 2097152" ] || [ "$p4" = "5251072 2097152" ] && pass 'DATA is 1 GiB where it was (the first boot grows it)' || fail "p4 is: $p4"
[ "$(sfdisk --disk-id "$w/out/sd.img")" = 0x0e5f1c2a ] && pass 'the disk signature (PARTUUIDs) is unchanged' || fail 'disk signature changed'
ls=$(debugfs -R 'ls -l /ab' "$w/out/sd.img?offset=$((5251072 * 512))" 2>/dev/null)
grep -q 'good.raucb' <<<"$ls" && grep -q 'broken.raucb' <<<"$ls" && pass 'both bundles are on DATA, in /ab' || fail "DATA /ab: $ls"
printf '[system]\ncompatible=nexiq-signage-rpi3_64\nbootloader=noop\n[keyring]\npath=%s\ncheck-crl=true\ncheck-purpose=codesign\n' \
  "$PWD/os/rauc/dev-keys/keyring.pem" > "$w/sys.conf"
for b in good:99.0.1 broken:99.0.2; do
  info=$(rauc --conf="$w/sys.conf" info "$w/out/${b%%:*}.raucb" 2>&1)
  grep -qE "Version:[[:space:]]+'?${b#*:}'?" <<<"$info" && pass "${b%%:*}.raucb is version ${b#*:}, signed for development units" \
    || fail "${b%%:*}.raucb: $info"
done
nexiqd_in() { unsquashfs -cat "$w/out/$1.raucb" rootfs.squashfs > "$w/$1.sq" 2>/dev/null && unsquashfs -cat "$w/$1.sq" usr/bin/nexiqd 2>/dev/null; }
grep -q 'broken on purpose' <<<"$(nexiqd_in broken)" && pass 'the broken bundle carries a nexiqd that cannot start' || fail 'broken bundle nexiqd is intact'
grep -q 'real-nexiqd' <<<"$(nexiqd_in good)" && pass 'the good bundle keeps the real one' || fail 'good bundle nexiqd was changed'
grep -q 'VERSION_ID=99.0.1' <<<"$(unsquashfs -cat "$w/good.sq" usr/lib/os-release 2>/dev/null)" && pass 'and reports its new version' || fail 'good bundle os-release not updated'
sticks=$(mdir -b -i "$w/out/updates.img" ::/ 2>/dev/null)
grep -q 'good.raucb' <<<"$sticks" && grep -q 'broken.raucb' <<<"$sticks" && pass 'the updates stick has both bundles' || fail "updates stick: $sticks"
sticks=$(mdir -b -i "$w/out/rescue.img" ::/ 2>/dev/null)
grep -q 'good.raucb' <<<"$sticks" && ! grep -q 'broken' <<<"$sticks" && pass 'the rescue stick only the good one' || fail "rescue stick: $sticks"
python3 -c 'import json,sys; v=json.load(open(sys.argv[1])); assert v["image_version"]=="0.0.0-nightly.20260927" and v["good"]=="99.0.1"' "$w/out/ab.json" \
  && pass 'ab.json tells the harness the versions' || fail "ab.json: $(cat "$w/out/ab.json")"

finish

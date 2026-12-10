#!/usr/bin/env bash
# A/B updates with RAUC (docs/adr/0007-0009): the generated system.conf, the
# keyrings, the handlers and the image options; and, where rauc is installed
# (CI installs it), real bundles built, signed and verified with the
# development PKI, and refused when they should be.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

B=os/buildroot/board/nexiq/common
F=os/buildroot/configs/nexiq_common.fragment
K=os/rauc/dev-keys
POST="$B/post-build.sh"

# --- image options ------------------------------------------------------------
assert_grep "$F" '^BR2_PACKAGE_RAUC=y$'         'rauc on the target'
assert_no_grep "$F" '^BR2_PACKAGE_RAUC_DBUS=y$' 'standalone rauc (the recovery initramfs has no bus)'
assert_grep "$F" '^BR2_PACKAGE_HOST_RAUC=y$'    'rauc on the build host signs bundles'
assert_grep "$F" '^BR2_PACKAGE_HOST_LIBP11=y$'  'PKCS#11 engine for release signing'
assert_grep "$F" '^BR2_ROOTFS_POST_FAKEROOT_SCRIPT=.*board/nexiq/common/post-fakeroot\.sh"$' 'post-fakeroot script wired'
L="$B/linux.fragment"
for sym in BLK_DEV_LOOP MD BLK_DEV_DM DM_VERITY CRYPTO_SHA256; do
  assert_grep "$L" "^CONFIG_${sym}=y$" "kernel: ${sym} built in (verity bundles, also in recovery)"
done
assert_grep "$B/post-fakeroot.sh" 'chmod u-s,g-s .*usr/bin/pkexec' 'pkexec loses its setuid bit'
assert_grep "$B/rootfs-overlay/usr/lib/nexiq/rauc-post-install" '^exec /usr/bin/nexiqd rauc post-install$' 'post-install handler runs nexiqd'
if [ -x "$B/rootfs-overlay/usr/lib/nexiq/rauc-post-install" ]; then pass 'handler is executable'; else fail 'handler is not executable'; fi
assert_grep "$B/rootfs-overlay/usr/lib/tmpfiles.d/nexiq-data.conf" '^d +/data/nexiq/rauc +0700 root' 'RAUC data directory, root only'
assert_grep "$B/rootfs-overlay/usr/lib/tmpfiles.d/nexiq-data.conf" '^d +/data/nexiq/ota +0755 root' 'update state, readable by nexiqd'

# --- the development PKI --------------------------------------------------------
for f in root-ca.cert.pem signing.cert.pem signing.key.pem crl.pem keyring.pem gen.sh; do assert_file "$K/$f"; done
if command -v openssl >/dev/null; then
  openssl verify -CAfile "$K/root-ca.cert.pem" "$K/signing.cert.pem" >/dev/null 2>&1 \
    && pass 'signer chains to the development root' || fail 'signer does not chain to the development root'
  openssl x509 -in "$K/signing.cert.pem" -noout -ext extendedKeyUsage 2>/dev/null | grep -q 'Code Signing' \
    && pass 'signer is issued for code signing only' || fail 'signer lacks the codeSigning usage'
  # Backdated, so a unit whose clock hasn't synced still accepts it.
  nb=$(openssl x509 -in "$K/signing.cert.pem" -noout -startdate | cut -d= -f2)
  lu=$(openssl crl -in "$K/crl.pem" -noout -lastupdate | cut -d= -f2)
  case "$nb|$lu" in *2020*"|"*2020*) pass 'certificate and CRL valid from 2020 (no-RTC clocks)' ;; *) fail "not backdated: $nb / $lu" ;; esac
  [ "$(grep -c 'BEGIN CERTIFICATE' "$K/keyring.pem")" = 1 ] && grep -q 'BEGIN X509 CRL' "$K/keyring.pem" \
    && pass 'keyring is the root and its CRL' || fail 'keyring is not exactly the root plus the CRL'
fi
assert_absent os/rauc/release/keyring.pem
assert_file os/rauc/README.md
assert_file os/rauc/release/README.md
assert_grep .gitleaks.toml 'os/rauc/dev-keys/' 'secret scanning knows the dev keys are public on purpose'

# --- system.conf, from the real post-build ---------------------------------------
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
post() { # board flavour version [env...]
  local board="$1" flavor="$2" version="$3"; shift 3
  rm -rf "$scratch/t" "$scratch/i"; mkdir -p "$scratch/t/etc" "$scratch/i"
  cp -r "$B/rootfs-overlay/." "$scratch/t/"
  : > "$scratch/t/usr/lib/systemd/system/NetworkManager.service"
  printf 'root:x:0:0:99999:7:::\n' > "$scratch/t/etc/shadow"
  : > "$scratch/i/Image"
  env "$@" BINARIES_DIR="$scratch/i" NEXIQ_BOARD="$board" NEXIQ_FLAVOR="$flavor" NEXIQ_OS_VERSION="$version" \
    bash "$POST" "$scratch/t" >/dev/null 2>"$scratch/err"
}
S="$scratch/t/etc/rauc/system.conf"
if post rpi4_64_prebuilt development 1.4.0; then
  pass 'post-build writes the update config'
  assert_grep "$S" '^compatible=nexiq-signage-rpi4_64$'  'compatible names the board (prebuilt drops its suffix)'
  assert_grep "$S" '^bootloader=uboot$'                  'U-Boot slot switching'
  assert_grep "$S" '^boot-attempts=3$'                   'mark-good restores 3 attempts, as boot.cmd counts'
  assert_grep "$S" '^bundle-formats=-plain$'             'verity bundles only'
  assert_grep "$S" '^data-directory=/data/nexiq/rauc$'   'slot status on DATA'
  # The root is read-only squashfs: RAUC's default /mnt/rauc can't be made,
  # and every install on a Pi 3 failed "Failed creating mount path".
  assert_grep "$S" '^mountprefix=/run/rauc$'             'bundles mount on /run, not the read-only root'
  assert_grep "$S" '^min-bundle-version=1\.4\.0$'        'anti-rollback: nothing older than the running system'
  assert_grep "$S" '^path=/etc/rauc/keyring\.pem$'       'keyring installed in the image'
  assert_grep "$S" '^check-crl=true$'                    'revocation checked'
  assert_grep "$S" '^check-purpose=codesign$'            'only code-signing certificates sign bundles'
  assert_grep "$S" '^post-install=/usr/lib/nexiq/rauc-post-install$' 'new slot goes on trial'
  assert_grep "$S" '^type=boot-mbr-switch$'              'boot region updated atomically'
  assert_grep "$S" '^region-start=4M$'                   'boot region at 4 MiB (ADR 0007)'
  assert_grep "$S" '^region-size=512M$'                  'boot region is 2 x 256 MiB'
  assert_grep "$S" '^device=/dev/disk/by-partuuid/0e5f1c2a-02$' 'slot A is p2'
  assert_grep "$S" '^device=/dev/disk/by-partuuid/0e5f1c2a-03$' 'slot B is p3'
  assert_grep "$S" '^bootname=A$'                        'slot A named as boot.cmd names it'
  assert_grep "$S" '^bootname=B$'                        'slot B named as boot.cmd names it'
  cmp -s "$scratch/t/etc/rauc/keyring.pem" "$K/keyring.pem" && pass 'development image trusts the development root' \
    || fail 'development image does not carry the development keyring'
  [ -f "$scratch/t/usr/lib/clock-epoch" ] && pass 'clock floor for units without an RTC' || fail 'no usr/lib/clock-epoch'
else
  fail "post-build failed: $(cat "$scratch/err")"
fi
# The region and the slots must match the image layout.
G="$B/genimage.cfg.in"
awk '$1=="partition"{n=$2} n=="boot" && $1=="offset"{print $3}' "$G" | grep -qx 4M \
  && pass 'boot region starts where p1 does' || fail 'boot region and p1 disagree'
if post rpi5 development 0.0.0-nightly.20260927; then
  assert_grep "$S" '^compatible=nexiq-signage-rpi5$' 'each board has its own compatible'
  # RAUC validates with "0 <= version"; a 0.0.0 pre-release is below 0 and
  # makes it reject system.conf, so these set no floor.
  assert_no_grep "$S" '^min-bundle-version=' 'a 0.0.0 pre-release sets no floor (RAUC rejects one)'
fi
if post rpi4_64 development 0.0.0-dev; then
  assert_no_grep "$S" '^min-bundle-version=' 'the dev default sets no floor'
fi
if post rpi4_64 development 1.4.0-rc.1; then
  assert_grep "$S" '^min-bundle-version=1\.4\.0-rc\.1$' 'a real pre-release is still a floor'
fi
if post rpi4_64 development dev; then
  assert_no_grep "$S" '^min-bundle-version=' 'a non-semantic version sets no floor'
fi
printf 'test production root\n' > "$scratch/prod.pem"
if post rpi4_64 release 2.0.0 NEXIQ_RELEASE_KEYRING="$scratch/prod.pem"; then
  cmp -s "$scratch/t/etc/rauc/keyring.pem" "$scratch/prod.pem" && pass 'release image trusts only the production keyring' \
    || fail 'release image keyring is not the production one'
fi

# --- real bundles (where rauc is installed) --------------------------------------
if command -v rauc >/dev/null && command -v mksquashfs >/dev/null && command -v mkfs.vfat >/dev/null; then
  w="$scratch/b"; mkdir -p "$w/images" "$w/target/etc/rauc" "$w/target/usr/lib" "$w/sq/boot"
  head -c 1048576 /dev/urandom > "$w/sq/boot/Image"
  mksquashfs "$w/sq" "$w/images/rootfs.squashfs" -quiet -noappend >/dev/null
  truncate -s 4M "$w/images/boot.vfat"; mkfs.vfat "$w/images/boot.vfat" >/dev/null
  printf '[system]\ncompatible=nexiq-signage-rpi3_64\n' > "$w/target/etc/rauc/system.conf"
  printf 'VERSION_ID="1.4.0"\n' > "$w/target/usr/lib/os-release"
  # How a development unit checks bundles.
  printf '[system]\ncompatible=nexiq-signage-rpi3_64\nbootloader=noop\n[keyring]\npath=%s\ncheck-crl=true\ncheck-purpose=codesign\n' "$PWD/$K/keyring.pem" > "$w/sys.conf"
  if os/rauc/mkbundle.sh --images "$w/images" --target "$w/target" --out-dir "$w/out" >"$scratch/mk" 2>&1; then
    pass 'a development bundle builds, signs and verifies'
    b="$w/out/nexiq-signage-rpi3_64-1.4.0.raucb"
    [ -f "$b" ] && pass 'named <compatible>-<version>.raucb' || fail "no $b"
    info=$(rauc --conf="$w/sys.conf" info "$b" 2>/dev/null)
    grep -qE 'Bundle Format:[[:space:]]+verity' <<<"$info" && pass 'verity format' || fail "not a verity bundle: $info"
    grep -qE "\[bootloader\]|bootloader" <<<"$info" && pass 'carries the boot region' || fail "no boot region image: $info"
  else
    fail "mkbundle failed: $(cat "$scratch/mk")"
  fi
  # OS 0 and OS 1 have distinct compatibility IDs for the same board.
  printf '[system]\ncompatible=nexiq-signage-rpi3_64_os1\n' > "$w/target/etc/rauc/system.conf"
  printf 'VERSION_ID="1.4.0"\nNEXIQ_OS_MAJOR=1\n' > "$w/target/usr/lib/os-release"
  if os/rauc/mkbundle.sh --images "$w/images" --target "$w/target" --out-dir "$w/bridge" --from-os0 >"$scratch/mk" 2>&1; then
    info=$(rauc --conf="$w/sys.conf" info "$w/bridge/nexiq-signage-rpi3_64-1.4.0.raucb" 2>/dev/null)
    grep -qE "^Compatible:[[:space:]]+'nexiq-signage-rpi3_64'$" <<<"$info" &&
      grep -q bootloader <<<"$info" &&
      grep -qx 'compatible=nexiq-signage-rpi3_64_os1' "$w/target/etc/rauc/system.conf" &&
      pass 'signed migration uses the OS 0 installer ID and includes the OS 1 boot region' ||
      fail "invalid migration bundle: $info"
  else
    fail "migration bundle failed: $(cat "$scratch/mk")"
  fi
  if os/rauc/mkbundle.sh --images "$w/images" --target "$w/target" --out-dir "$w/bridge" --from-os0 --no-boot >/dev/null 2>&1; then
    fail 'migration accepted a root-only bundle'
  else
    pass 'migration requires the matching boot image'
  fi
  mkdir -p "$w/target/usr/lib/nexiq"
  touch "$w/target/usr/lib/nexiq/developer.enabled"
  if os/rauc/mkbundle.sh --images "$w/images" --target "$w/target" --out-dir "$w/bridge" --from-os0 >/dev/null 2>&1; then
    fail 'migration accepted an image waiting for developer sign-in'
  else
    pass 'migration rejects an OS that cannot boot unattended'
  fi
  # A signer the keyring doesn't trust is refused.
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 1 -subj /CN=stranger \
    -addext extendedKeyUsage=codeSigning -keyout "$w/s.key" -out "$w/s.pem" >/dev/null 2>&1
  mkdir -p "$w/x"; cp "$w/images/rootfs.squashfs" "$w/x/"
  printf '[update]\ncompatible=nexiq-signage-rpi3_64\nversion=9.0.0\n[bundle]\nformat=verity\n[image.rootfs]\nfilename=rootfs.squashfs\n' > "$w/x/manifest.raucm"
  rauc bundle --cert="$w/s.pem" --key="$w/s.key" "$w/x" "$w/stranger.raucb" >/dev/null 2>&1
  if rauc --conf="$w/sys.conf" info "$w/stranger.raucb" >/dev/null 2>&1; then
    fail 'a bundle from an untrusted signer verified'
  else
    pass 'a bundle from an untrusted signer is refused'
  fi
else
  printf 'skip: bundle build (install rauc, squashfs-tools and dosfstools)\n'
fi

# --- CI: every image gets its bundle ---------------------------------------------
W=.github/workflows/os-image.yml
assert_grep "$W" 'os/rauc/build-bundle\.sh "\$BOARD" out'    'os-image.yml builds a bundle next to each image'
assert_grep "$W" 'signing=pkcs11; else signing=dev'             'release tags sign through PKCS#11, everything else with the dev key'
assert_grep "$W" 'release images trust only the release signer' 'no dev-signed bundle for a release image'
assert_no_grep "$W" 'secrets\.[A-Z_]*PKCS11'                   'the release key is never a GitHub secret'
assert_grep os/rauc/build-bundle.sh 'NEXIQ_PKCS11_MOUNTS'       'the KMS module config reaches the signing container'
assert_grep os/rauc/build-bundle.sh '\$\{MOUNTS\[@\]\+"\$\{MOUNTS\[@\]\}"\}' 'no mounts is fine on macOS bash 3.2 too'

finish

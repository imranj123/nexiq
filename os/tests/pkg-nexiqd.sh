#!/usr/bin/env bash
# Task 6: nexiqd is a well-formed Buildroot package with a systemd unit.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

C=os/buildroot/package/nexiqd/Config.in
M=os/buildroot/package/nexiqd/nexiqd.mk
S=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiqd.service
PB=os/buildroot/board/nexiq/common/post-build.sh

assert_file "$C"
assert_file "$M"
assert_file "$S"
assert_file "$PB"

assert_grep "$C" 'config BR2_PACKAGE_NEXIQD'      'package symbol declared'
assert_grep "$C" 'BR2_PACKAGE_HOST_GO_TARGET_ARCH_SUPPORTS' 'gated on Go arch support'
# nmcli is a hard runtime dependency: every wifi/ap call in the daemon uses it.
assert_grep "$C" 'select BR2_PACKAGE_NETWORK_MANAGER$'     'selects NetworkManager'
assert_grep "$C" 'select BR2_PACKAGE_NETWORK_MANAGER_CLI'   'selects nmcli'
assert_no_grep "$C" 'select BR2_PACKAGE_HOSTAPD'            'does not select hostapd (NM uses wpa_supplicant for AP)'
# nexiqd is unprivileged: polkit lets its user drive NetworkManager.
assert_grep "$C" 'select BR2_PACKAGE_POLKIT'                'selects polkit'
assert_grep "$C" 'depends on !BR2_STATIC_LIBS'              "carries polkit's toolchain dependencies"

assert_grep "$M" 'NEXIQD_SITE_METHOD = local'     'builds from the in-repo source'
assert_grep "$M" 'NEXIQ_REPO_ROOT'                'resolves the repo root from external.mk'
assert_grep "$M" 'golang-package'                 'uses Buildroot Go package infra'
assert_grep "$M" 'NEXIQD_BUILD_TARGETS = cmd/nexiqd' 'builds the cmd/nexiqd target'
# A local site gives the golang infra no usable module path, so _GOMOD must be set
# and must agree with daemon/go.mod.
GOMOD_PATH=$(sed -n 's/^module //p' daemon/go.mod)
assert_grep "$M" "^NEXIQD_GOMOD = ${GOMOD_PATH}\$" 'NEXIQD_GOMOD matches daemon/go.mod'
assert_grep "$M" 'mod=vendor'                     'builds against the vendored deps'
assert_grep "$M" '^define NEXIQD_USERS'           'creates the nexiq user'
assert_grep "$M" '^	nexiq -1 nexiq -1 \* - - - '  'nexiq is a system user with no login, home or shell'

# Buildroot's golang infra raises an explicit $(error) if a package sets
# _INSTALL_BINS; the binary name is derived from _BUILD_TARGETS instead.
assert_no_grep "$M" '^NEXIQD_INSTALL_BINS *=' 'does not ASSIGN the removed _INSTALL_BINS variable'

# The daemon must be vendored: the build step has no module proxy access.
if [ -d daemon/vendor ]; then pass 'daemon/vendor exists'; else fail 'daemon/vendor missing (run go mod vendor)'; fi
assert_file daemon/vendor/modules.txt
assert_file daemon/go.sum

# Sources must be tracked, or a clean clone cannot build the image.
for f in daemon/go.mod daemon/cmd/nexiqd/main.go daemon/vendor/modules.txt; do
  if git ls-files --error-unmatch "$f" >/dev/null 2>&1; then pass "$f is tracked"; else fail "$f is NOT tracked"; fi
done

# Unit contract.
assert_grep "$S" 'ExecStart=/usr/bin/nexiqd'      'unit starts /usr/bin/nexiqd'
assert_grep "$S" 'NEXIQ_DATA=/data/nexiq/daemon'  'state lives on the persistent partition, not tmpfs /var'
assert_grep "$S" 'Restart=always'                 'daemon restarts on failure'
assert_grep "$S" '^User=nexiq$'                   'runs as the unprivileged nexiq user'
assert_grep "$S" '^NoNewPrivileges=yes$'          'can never gain privileges'
assert_grep "$S" '^Type=notify$'                  'tells systemd when it is ready'
assert_grep "$S" '^WatchdogSec='                  'a wedged daemon is restarted by the watchdog'
assert_grep "$S" 'ReadWritePaths=/data/nexiq/daemon$' 'writes only its own data directory'
assert_grep "$S" 'NEXIQ_SETUP_API=192.168.4.1:8080' 'the setup API is bound to the setup network'
assert_no_grep "$S" '0\.0\.0\.0'                  'nothing listens on every interface'
assert_no_grep "$S" 'NEXIQ_LOCAL_API'             'no always-on local API'
assert_grep "$S" 'After=.*polkit.service'         'starts after polkit'
T=os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/tmpfiles.d/nexiq-data.conf
assert_grep "$T" '^d +/data/nexiq/daemon +0750 +nexiq +nexiq' 'tmpfiles gives nexiqd its own data directory'
assert_grep "$T" '^Z +/data/nexiq/daemon +- +nexiq +nexiq' 'and takes over files a root-owned daemon left'
assert_grep "$T" '^d +/data/nexiq/network-connections +0700 +root +root' 'NM keyfiles stay root-owned'
P=os/buildroot/board/nexiq/common/rootfs-overlay/usr/share/polkit-1/rules.d/50-nexiq-networkmanager.rules
assert_file "$P"
assert_grep "$P" 'org\.freedesktop\.NetworkManager\.' 'polkit rule covers NetworkManager actions'
assert_grep "$P" 'subject\.user === "nexiq"'      'only for the nexiq user'
assert_no_grep "$S" '/var/lib/nexiq'              'no reference to the old tmpfs path'
# nmcli needs the NM daemon running; network.target alone is not enough.
assert_grep "$S" 'After=NetworkManager.service'  'starts after NetworkManager'
# ProtectSystem=strict makes everything read-only but /dev,/proc,/sys; the
# reboot/poweroff flags go in a runtime directory only nexiqd can write, never
# world-writable /tmp (anyone who could write there could reboot the box).
assert_grep "$S" 'RuntimeDirectory=nexiq'         'nexiqd gets a private /run/nexiq'
assert_grep "$S" 'RuntimeDirectoryMode=0700'      "/run/nexiq is nexiqd's alone"
assert_grep "$S" 'NEXIQ_RUN_DIR=/run/nexiq'       'nexiqd writes its power flags to /run/nexiq'
assert_no_grep "$S" 'ReadWritePaths=.*/tmp'       'nexiqd no longer needs /tmp writable'

# NetworkManager cannot persist profiles to the read-only /etc, so its keyfile
# store is relocated to the data partition.
NM=os/buildroot/board/nexiq/common/rootfs-overlay/etc/NetworkManager/conf.d/10-nexiq.conf
assert_file "$NM"
assert_grep "$NM" 'path=/data/nexiq/network-connections' 'NM keyfile store on the persistent partition'
assert_grep "$PB" 'network-connections'           'post-build creates the NM keyfile directory'
assert_grep "$PB" 'enable_unit NetworkManager.service' 'post-build enables NetworkManager'
assert_grep "$PB" 'ERROR unit'                    'enable_unit fails loudly on a missing unit'

# Units are enabled by post-build.sh, not by symlinks in the repo: git on
# Windows has core.symlinks=false and ln -sf silently produces a file copy.
assert_grep "$PB" 'enable_unit nexiqd\.service'   'post-build enables nexiqd.service'
assert_grep "$PB" 'enable_unit nexiq-reboot\.path' 'post-build enables the reboot path unit'
assert_grep "$PB" 'enable_unit nexiq-poweroff\.path' 'post-build enables the poweroff path unit'
assert_file os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-reboot.path
assert_file os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-reboot.service
assert_file os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-poweroff.path
assert_file os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-poweroff.service
assert_grep os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-reboot.service 'ExecStart=/sbin/reboot' 'reboot unit calls reboot'
assert_grep os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-poweroff.service 'ExecStart=/sbin/poweroff' 'poweroff unit calls poweroff'
assert_grep os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-reboot.path 'PathExists=/run/nexiq/reboot' 'reboot path unit watches /run/nexiq'
assert_grep os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-poweroff.path 'PathExists=/run/nexiq/poweroff' 'poweroff path unit watches /run/nexiq'
assert_grep daemon/cmd/nexiqd/main.go '"/run/nexiq"' 'daemon writes power flags under /run/nexiq'
assert_grep daemon/internal/hal/power/power.go 'flag[(]"reboot"[)]' 'daemon names the reboot flag as the path unit expects'
assert_grep daemon/internal/hal/power/power.go 'flag[(]"poweroff"[)]' 'daemon names the poweroff flag as the path unit expects'
assert_grep "$PB" 'multi-user\.target'            'enabled into multi-user.target'
if [ -e os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/multi-user.target.wants ]; then
  fail 'overlay still ships a .wants directory (must be created in post-build.sh)'
else
  pass 'no .wants directory shipped in the overlay'
fi

finish

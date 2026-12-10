#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh
assert_grep os/tests/verify-image.sh 'audit-release.py' 'built squashfs runs lockdown audit'
assert_grep os/buildroot/board/nexiq/common/recovery/init 'watchdog -t 10 -T 30' 'recovery activates hardware watchdog'
if python3 - <<'PY'
import importlib.util, pathlib, tempfile
spec = importlib.util.spec_from_file_location('audit', 'os/security/audit-release.py')
m = importlib.util.module_from_spec(spec); spec.loader.exec_module(m)
with tempfile.TemporaryDirectory() as d:
    root = pathlib.Path(d)
    for path, text in {
        'usr/lib/os-release': 'VARIANT_ID=release\n', 'etc/shadow': 'root:*:0:0:99999:7:::\n',
        'etc/systemd/system.conf.d/10-nexiq-watchdog.conf': 'RuntimeWatchdogSec=30s\n',
        'etc/rauc/keyring.pem': 'trust fixture', 'uboot.config': 'CONFIG_BOOTDELAY=-2\n',
    }.items():
        file = root / path; file.parent.mkdir(parents=True, exist_ok=True); file.write_text(text)
    for name in ('getty@', 'serial-getty@', 'console-getty', 'emergency', 'rescue'):
        file = root / f'etc/systemd/system/{name}.service'; file.parent.mkdir(parents=True, exist_ok=True); file.symlink_to('/dev/null')
    assert not m.audit(root, root / 'uboot.config')
    for path, bad in {'etc/shadow':'root::0:', 'uboot.config':'CONFIG_BOOTDELAY=0\n', 'etc/systemd/system.conf.d/10-nexiq-watchdog.conf':'RuntimeWatchdogSec=0\n'}.items():
        file = root / path; old = file.read_text(); file.write_text(bad)
        assert m.audit(root, root / 'uboot.config'), path
        file.write_text(old)
    for path in ('usr/bin/sshd', 'usr/bin/nexiq-dev', 'usr/lib/nexiq/developer.enabled'):
        file = root / path; file.parent.mkdir(parents=True, exist_ok=True); file.touch()
        assert m.audit(root, root / 'uboot.config'), path
        file.unlink()
PY
then pass 'audit rejects unlocked root, debug server, stoppable bootloader and disabled watchdog'; else fail 'lockdown audit regression'; fi
finish

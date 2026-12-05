#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
if python3 - <<'PY'
import os,pathlib,subprocess,tempfile
with tempfile.TemporaryDirectory() as d:
    root=pathlib.Path(d); binary=root/'secret'
    subprocess.run(['gcc','-Wall','-Wextra','-Werror','os/security/nexiq-board-secret.c',
      'os/tests/fixtures/secure-element/mailbox.c','-Wl,--wrap=open,--wrap=close,--wrap=ioctl,--wrap=geteuid',
      '-o',str(binary)],check=True)
    def run(**extra): return subprocess.run([str(binary)],capture_output=True,env={**os.environ,**extra})
    good=run(); assert good.returncode==0 and good.stdout==b'\x01\x02\x03\x04'*16
    for flag in ('MISSING','FAILED','SHORT','ZERO'):
        bad=run(**{flag:'1'}); assert bad.returncode!=0 and not bad.stdout
    bad=subprocess.run([str(binary),'write'],capture_output=True); assert bad.returncode==2 and not bad.stdout
    # Test cleanup on both a successful and a failed secret read, without a real key.
    source=pathlib.Path('os/security/data-key.sh').read_text()
    source=source.replace('/usr/bin/nexiq-board-secret',str(binary)).replace('/run/nexiq-data-key',str(root/'key'))
    for extra in ({},{'FAILED':'1'}):
        result=subprocess.run(['sh','-c',source+'\n[ "$(stat -c %a "$keyfile")" = 600 ]'],
          capture_output=True,env={**os.environ,**extra})
        assert (result.returncode==0)==(not extra)
        assert not list(root.glob('key.*')),'temporary secret remains'
    # Run the exact image-profile mutation against a reused target tree.
    target=root/'target'; (target/'etc').mkdir(parents=True); (target/'usr/lib/nexiq').mkdir(parents=True)
    service=target/'usr/lib/systemd/system/nexiq-data-format.service'; service.parent.mkdir(parents=True)
    service.write_text(pathlib.Path('os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/systemd/system/nexiq-data-format.service').read_text())
    (target/'etc/fstab').write_text('PARTUUID=0e5f1c2a-04  /data  ext4 defaults 0 2\n')
    for binary_path in ('usr/bin/nexiq-board-secret','usr/sbin/cryptsetup'):
        p=target/binary_path; p.parent.mkdir(parents=True,exist_ok=True); p.touch(); p.chmod(0o755)
    code=pathlib.Path('os/buildroot/board/nexiq/common/post-build.sh').read_text()
    code=code[code.index('BOARD_BASE="${NEXIQ_BOARD'):code.index('# The keyring a unit trusts')]
    for mode in ('cm5-luks2','plaintext'):
        subprocess.run(['bash','-eu','-c',code],check=True,
          env={**os.environ,'TARGET_DIR':str(target),'NEXIQ_BOARD':'cm5_prebuilt','NEXIQ_DATA_SECURITY':mode})
        encrypted=mode=='cm5-luks2'
        assert ('/dev/mapper/nexiq-data' in (target/'etc/fstab').read_text())==encrypted
        assert ('dev-mapper-nexiq' in service.read_text())==encrypted
PY
then pass 'read-only CM5 secret adapter, secret cleanup and reversible DATA image profile'
else fail 'encrypted DATA behavioral checks'; fi
assert_no_grep os/security/unlock-data.sh 'luksFormat|mkfs' 'unlock never formats storage'
assert_grep os/security/recreate-encrypted-data.sh 'ERASE NEXIQ DATA' 'encrypted erase requires explicit local phrase'
assert_grep os/security/recreate-encrypted-data.sh 'nexiq\.recovery=1' 'encrypted erase only in recovery'
assert_grep os/buildroot/board/nexiq/common/recovery/init 'plaintext fallback refused' 'recovery will not mount plaintext on encrypted profile'
finish

#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
if python3 - <<'PY'
import os, pathlib, subprocess, tempfile
with tempfile.TemporaryDirectory() as d:
    lock=pathlib.Path(d,'lock'); lock.touch()
    binary=pathlib.Path(d,'helper')
    subprocess.run(['gcc','-Wall','-Wextra','-Werror','-Ios/tests/fixtures/secure-element',
      '-DNEXIQ_SE_LOCK_PATH="'+str(lock)+'"','os/security/nexiq-se.c','-o',str(binary)],check=True)
    def call(op, data=b'', **extra):
        return subprocess.run([str(binary),op],input=data,capture_output=True,env={**os.environ,**extra})
    good=call('public-key'); assert good.returncode==0 and len(good.stdout)==64
    good=call('sign',bytes(range(32))); assert good.returncode==0 and good.stdout==bytes(range(32))*2
    for size in (0,31,33):
        bad=call('sign',bytes(size)); assert bad.returncode==2 and not bad.stdout
    for value in ('0','1'):
        bad=call('public-key',NEXIQ_TEST_UNLOCKED=value); assert bad.returncode!=0 and not bad.stdout
    bad=call('sign',bytes(32),NEXIQ_TEST_SLOT_UNLOCKED='1'); assert bad.returncode!=0 and not bad.stdout
    for op in ('provision','generate','lock','write'):
        bad=call(op); assert bad.returncode==2 and not bad.stdout
    floor=pathlib.Path(d,'counter'); floor.write_text('3')
    def count(*args, **extra):
        return subprocess.run([str(binary),*args],capture_output=True,env={**os.environ,'NEXIQ_TEST_COUNTER_FILE':str(floor),**extra})
    r=count('counter'); assert r.returncode==0 and r.stdout==b'3\n', r
    r=count('raise-counter','5'); assert r.returncode==0 and r.stdout==b'5\n' and floor.read_text()=='5', r
    r=count('raise-counter','2'); assert r.returncode==0 and r.stdout==b'5\n' and floor.read_text()=='5', 'never down'
    r=count('raise-counter','22'); assert r.returncode!=0 and floor.read_text()=='5', 'a jump of 17 is refused'
    for bad in ('-1','x','2097152','12345678',''):
        r=count('raise-counter',bad); assert r.returncode==2 and floor.read_text()=='5', bad
    r=count('raise-counter'); assert r.returncode==2
    r=count('counter','1'); assert r.returncode==2
    r=count('raise-counter','6',NEXIQ_TEST_UNLOCKED='0'); assert r.returncode!=0 and floor.read_text()=='5', 'unlocked chip'
    lock.unlink()
    bad=call('public-key'); assert bad.returncode!=0 and not bad.stdout
PY
then pass 'runtime helper refuses unlocked chips, invalid input, missing lock and provisioning commands; the floor counter only rises, by small steps'
else fail 'runtime secure-element behavioral checks'; fi
assert_grep os/buildroot/package/nexiq-secure-element/nexiq-secure-element.mk 'd49c7d578efb09d4a498d5ab86839d4c17812f15' 'official signing library pinned'
assert_grep os/buildroot/board/nexiq/common/recovery/files.txt 'optional: usr/bin/nexiq-se usr/lib/nexiq/identity.env' 'recovery retains hardware backend'
assert_grep os/buildroot/board/nexiq/common/recovery/init 'mode=recovery' 'hardware identity survives locally consented DATA recreation'
finish

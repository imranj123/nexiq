#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
if python3 - <<'PY'
import os, pathlib, subprocess, tempfile
source=pathlib.Path('os/buildroot/board/nexiq/common/rootfs-overlay/usr/lib/nexiq/prepare-data.sh').read_text()
# Exercise the exact authorization branch; block/grow operations are irrelevant
# to this fixture and no real filesystem is ever formatted.
branch=source[source.index('if [ -z "$fstype" ]; then'):source.index('\nfw_setenv NEXIQ_DATA_INITIALIZED')]
with tempfile.TemporaryDirectory() as d:
    root=pathlib.Path(d)
    for name,body in {
      'fw_printenv':'#!/bin/sh\n[ "$READ_ERROR" = 0 ] || exit 1\nprintf "%s\\n" "$STATE"\n',
      'mkfs.ext4':'#!/bin/sh\nprintf formatted > "$MARKER"\n',
    }.items():
        p=root/name; p.write_text(body); p.chmod(0o755)
    marker=root/'formatted'
    for state,failed,allowed in [('',False,True),('NEXIQ_DATA_INITIALIZED=0',False,True),
       ('NEXIQ_DATA_INITIALIZED=1',False,False),('NEXIQ_DATA_INITIALIZED=oops',False,False),
       ('',True,False)]:
        marker.unlink(missing_ok=True)
        env={**os.environ,'PATH':d+':'+os.environ['PATH'],'MARKER':str(marker),
             'STATE':state,'READ_ERROR':'1' if failed else '0'}
        result=subprocess.run(['sh','-c','fstype=""; dev=/fake; '+branch],env=env,capture_output=True)
        assert marker.exists()==allowed,(state,failed,result.stderr)
PY
then pass 'unreadable, invalid and initialized DATA state cannot authorize formatting'
else fail 'DATA consent guard'; fi
finish

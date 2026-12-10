import pathlib
import subprocess
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
VALID = ('FORMAT cm5-verified-v1\nOS_VERSION 1.2.3\nROOT_HASH ' + 'ab' * 32 + '\nROOT_SALT ' + 'cd' * 32 +
         '\nDATA_BLOCKS 8\nPAYLOAD_SECTORS 72\nSECURITY_EPOCH 3\nFLOOR secure-element\n')


class InitTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = pathlib.Path(self.tmp.name)
        self.library = self.base / 'library.sh'
        self.library.write_text((HERE / 'init').read_text().split('# ---- boot ----')[0])
        self.metadata = self.base / 'root.meta'
        self.metadata.write_text(VALID)
        self.commands = self.base / 'commands'
        self.commands.mkdir()
        self.log = self.base / 'log'
        for command in ('dmsetup', 'veritysetup', 'mount', 'blkid', 'sleep', 'switch_root', 'mkdir', 'nexiq-se'):
            mock = self.commands / command
            mock.write_text('#!/bin/sh\necho "${0##*/} $*" >> "$TEST_LOG"\n'
                            'case "${0##*/}" in blkid) printf "%s\\n" "$TEST_DEVICE";; '
                            'nexiq-se) [ -n "$TEST_COUNTER" ] || exit 1; echo "$TEST_COUNTER";; '
                            'switch_root) exit "${TEST_HANDOFF_STATUS:-0}";; esac\n'
                            'case "$*" in *open*) exit "${TEST_OPEN_STATUS:-0}";; esac\n')
            mock.chmod(0o755)

    def run_shell(self, body, status=0, device='', handoff=0, counter=''):
        import os
        env = dict(os.environ, TEST_LOG=str(self.log), TEST_OPEN_STATUS=str(status),
                   TEST_DEVICE=device, TEST_HANDOFF_STATUS=str(handoff), TEST_COUNTER=counter)
        return subprocess.run(['sh', '-c', '. "$1"; PATH="$3:$PATH"; ' + body,
                               'fixture', str(self.library), str(self.metadata), str(self.commands)],
                              env=env, capture_output=True, text=True, timeout=5)

    def test_metadata_rejects_missing_duplicate_unknown_and_executable_fields(self):
        self.assertEqual(self.run_shell('read_metadata "$2"').returncode, 0)
        for bad in (VALID.replace('DATA_BLOCKS 8\n', ''), VALID + 'DATA_BLOCKS 8\n',
                    VALID + 'EXTRA value\n', VALID.replace('8\n', '0\n'),
                    VALID.replace('8\n', '9999999999999999999\n'),
                    VALID.replace('ab' * 32, 'zz' * 32),
                    VALID.replace('DATA_BLOCKS 8', 'DATA_BLOCKS $(touch ' + str(self.base / 'executed') + ')'),
                    VALID + 'UNKNOWN no-newline'):
            self.metadata.write_text(bad)
            self.assertNotEqual(self.run_shell('read_metadata "$2"').returncode, 0, bad)
            self.assertFalse((self.base / 'executed').exists())

    def test_a_root_below_the_floor_is_refused_and_an_unreadable_chip_fails_closed(self):
        floor = 'read_metadata "$2" && check_floor'
        # The metadata says epoch 3. The lock file lives in /run, which the
        # fixture can't write: mkdir is mocked and the lock touch made a no-op.
        library = self.library.read_text().replace(': >/run/nexiq/secure-element.lock', 'true')
        self.library.write_text(library)
        for counter, ok in (('0', True), ('2', True), ('3', True), ('4', False), ('', False),
                            ('x', False), ('03', False), ('12345678', False)):
            result = self.run_shell(floor, counter=counter)
            self.assertEqual(result.returncode == 0, ok, (counter, result.stderr))
        self.metadata.write_text(VALID.replace('FLOOR secure-element', 'FLOOR none'))
        self.assertEqual(self.run_shell(floor).returncode, 0, 'no chip, no floor at boot')
        for bad in (VALID.replace('SECURITY_EPOCH 3\n', ''), VALID.replace('SECURITY_EPOCH 3', 'SECURITY_EPOCH 03'),
                    VALID.replace('SECURITY_EPOCH 3', 'SECURITY_EPOCH 1e3'), VALID.replace('FLOOR secure-element', 'FLOOR file'),
                    VALID.replace('FLOOR secure-element\n', '')):
            self.metadata.write_text(bad)
            self.assertNotEqual(self.run_shell('read_metadata "$2"').returncode, 0, bad)

    def test_only_verified_readonly_mapping_is_mounted(self):
        result = self.run_shell('read_metadata "$2" && prepare_root /dev/mmcblk0p2')
        self.assertEqual(result.returncode, 0, result.stderr)
        commands = self.log.read_text().splitlines()
        self.assertIn('dmsetup create nexiq-root-payload --readonly --table 0 72 linear /dev/mmcblk0p2 262144', commands)
        self.assertIn('--hash-offset=32768', commands[1])
        self.assertIn('--restart-on-corruption', commands[1])
        self.assertEqual(commands[-1], 'mount -t squashfs -o ro /dev/mapper/nexiq-root /newroot')

    def test_verity_failure_never_mounts_original_root(self):
        result = self.run_shell('read_metadata "$2" && prepare_root /dev/mmcblk0p3', status=1)
        self.assertNotEqual(result.returncode, 0)
        commands = self.log.read_text()
        self.assertNotIn('mount ', commands)
        self.assertIn('dmsetup remove nexiq-root-payload', commands)

    def test_slot_selection_refuses_missing_duplicate_and_invalid_slots(self):
        self.assertEqual(self.run_shell('select_slot "quiet rauc.slot=B" && echo "$part"').stdout.strip(), '3')
        for args in ('quiet', 'rauc.slot=A rauc.slot=B', 'rauc.slot=A rauc.slot=A', 'rauc.slot=C'):
            self.assertNotEqual(self.run_shell('select_slot "' + args + '"').returncode, 0)

    def test_device_selection_refuses_duplicate_wrong_partition_and_nonblock_devices(self):
        body = 'is_block_device() { return 0; }; part=2; find_slot_device && echo "$device"'
        self.assertEqual(self.run_shell(body, device='/dev/mmcblk0p2').stdout.strip(), '/dev/mmcblk0p2')
        for device in ('/dev/mmcblk0p2\n/dev/mmcblk1p2', '/dev/mmcblk0p3', '/dev/sda2', ''):
            self.assertNotEqual(self.run_shell(body, device=device).returncode, 0)
        body = 'is_block_device() { return 1; }; part=2; find_slot_device'
        self.assertNotEqual(self.run_shell(body, device='/dev/mmcblk0p2').returncode, 0)

    def test_failed_pid1_handoff_exits_without_original_root_fallback(self):
        result = self.run_shell('handoff_root; echo original-root-fallback', handoff=1)
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn('original-root-fallback', result.stdout)
        self.assertEqual(self.log.read_text().splitlines()[-1], 'switch_root /newroot /sbin/init')


if __name__ == '__main__':
    unittest.main()

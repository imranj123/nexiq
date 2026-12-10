import gzip
import json
import os
import pathlib
import subprocess
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
MKIMAGE = os.environ.get('MKIMAGE', 'mkimage')
CHECK = os.environ.get('FIT_CHECK_SIGN')


@unittest.skipUnless(CHECK, 'build-gated: set FIT_CHECK_SIGN from pinned U-Boot 2026.01')
class SlotTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = pathlib.Path(self.tmp.name)
        source = self.base / 'source'
        source.mkdir()
        (source / 'content').write_bytes(bytes(range(256)) * 128)
        root = self.base / 'root.squashfs'
        subprocess.run(['mksquashfs', str(source), str(root), '-noappend', '-noD',
                        '-noF', '-comp', 'zstd', '-processors', '1'], check=True, capture_output=True)
        self.root = self.base / 'root'
        subprocess.run(['python3', str(HERE / 'mk-root.py'), str(root), str(self.root)],
                       check=True, capture_output=True)
        self.target = self.base / 'target'
        # Minimal static ELF archive fixtures, not a runnable target userspace.
        elf = bytearray(64)
        elf[:7] = b'\x7fELF\x02\x01\x01'
        elf[16:20] = b'\x02\x00\xb7\x00'  # ET_EXEC, AArch64
        elf[20:24] = b'\x01\x00\x00\x00'
        elf[52:54] = b'\x40\x00'
        for name in ('usr/bin/busybox', 'usr/sbin/veritysetup', 'usr/sbin/dmsetup', 'usr/sbin/blkid'):
            file = self.target / name
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_bytes(elf)
            file.chmod(0o755)
        (self.base / 'Image').write_bytes(bytes(56) + b'ARM\x64' + bytes(1024))
        self.kernel_config = self.base / 'linux.config'
        self.kernel_config.write_text('\n'.join(key + '=y' for key in (
            'CONFIG_BLK_DEV_DM', 'CONFIG_DM_VERITY', 'CONFIG_BLK_DEV_INITRD',
            'CONFIG_DEVTMPFS', 'CONFIG_SQUASHFS', 'CONFIG_SQUASHFS_ZSTD',
            'CONFIG_CRYPTO_SHA256', 'CONFIG_MMC_BLOCK', 'CONFIG_RD_GZIP')) + '\nCONFIG_PANIC_TIMEOUT=10\n')
        for name, compatible in (('cm5', 'raspberrypi,5-compute-module'), ('control', 'fixture')):
            source_dtb = self.base / (name + '.dts')
            source_dtb.write_text('/dts-v1/; / { compatible = "' + compatible + '"; };')
            subprocess.run(['dtc', '-I', 'dts', '-O', 'dtb', '-o',
                            str(self.base / (name + '.dtb')), str(source_dtb)], check=True)
        self.keys = self.base / 'keys'
        self.keys.mkdir()
        subprocess.run(['openssl', 'genpkey', '-algorithm', 'RSA', '-pkeyopt',
                        'rsa_keygen_bits:2048', '-out', str(self.keys / 'nexiq.key')],
                       check=True, capture_output=True)
        subprocess.run(['openssl', 'req', '-new', '-x509', '-key', str(self.keys / 'nexiq.key'),
                        '-subj', '/CN=temporary-test-key', '-out', str(self.keys / 'nexiq.crt')],
                       check=True, capture_output=True)
        self.out = self.base / 'slot'

    def build(self, *extra):
        return subprocess.run(['python3', str(HERE / 'mk-slot.py'), '--root', str(self.root),
                               '--target', str(self.target), '--kernel', str(self.base / 'Image'),
                               '--kernel-config', str(self.kernel_config),
                               '--dtb', str(self.base / 'cm5.dtb'), '--control', str(self.base / 'control.dtb'),
                               '--keys', str(self.keys), '--version', '1.2.3', '--out', str(self.out), *extra],
                              capture_output=True, text=True)

    def check(self, control=None):
        return subprocess.run([CHECK, '-f', str(self.out / 'slot.itb'), '-k',
                               str(control or self.out / 'control.dtb'), '-c', 'cm5'], capture_output=True)

    def test_signed_configuration_binds_kernel_initramfs_and_dtb(self):
        result = self.build()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.check().returncode, 0)
        manifest = json.loads((self.out / 'artifacts.json').read_text())
        self.assertFalse(manifest['boot_chain_verified'])
        archive = gzip.decompress((self.out / 'initramfs.cpio.gz').read_bytes())
        meta = json.loads((self.root / 'root.json').read_text())
        self.assertIn(meta['root_hash'].encode(), archive)
        with (self.out / 'slot.img').open('rb') as slot:
            self.assertEqual(slot.read(4), b'\xd0\x0d\xfe\xed')
            slot.seek(128 * 1024 * 1024)
            self.assertEqual(slot.read(), (self.root / 'root.verity').read_bytes())
        # Alter each image's actual bytes, rather than only its stored hash.
        fit = self.out / 'slot.itb'
        original = fit.read_bytes()
        for name in ('kernel', 'ramdisk', 'fdt'):
            value = subprocess.check_output(['fdtget', '-t', 'bx', str(fit), '/images/' + name, 'data'])
            data = bytes(int(word, 16) for word in value.split())
            offset = original.index(data)
            corrupted = bytearray(original)
            corrupted[offset] ^= 1
            fit.write_bytes(corrupted)
            self.assertNotEqual(self.check().returncode, 0, name)
            fit.write_bytes(original)
        subprocess.run(['fdtput', '-t', 's', str(fit), '/configurations/cm5', 'kernel', 'fdt'], check=True)
        self.assertNotEqual(self.check().returncode, 0, 'changed image selection')
        fit.write_bytes(original)
        subprocess.run(['fdtput', '-r', str(fit), '/configurations/cm5/signature-1'], check=True)
        self.assertNotEqual(self.check().returncode, 0, 'missing required signature')
        fit.write_bytes(original)

    def test_the_rollback_floor_is_in_the_signed_metadata(self):
        result = self.build('--security-epoch', '4', '--floor', 'secure-element')
        self.assertNotEqual(result.returncode, 0, 'a secure-element floor needs nexiq-se in the initramfs')
        self.assertIn('nexiq-se', result.stderr)
        self.assertFalse(self.out.exists())
        helper = self.target / 'usr/bin/nexiq-se'
        helper.write_bytes((self.target / 'usr/bin/busybox').read_bytes())
        helper.chmod(0o755)
        result = self.build('--security-epoch', '4', '--floor', 'secure-element')
        self.assertEqual(result.returncode, 0, result.stderr)
        archive = gzip.decompress((self.out / 'initramfs.cpio.gz').read_bytes())
        self.assertIn(b'SECURITY_EPOCH 4\nFLOOR secure-element\n', archive)
        self.assertIn(b'usr/bin/nexiq-se', archive)
        manifest = json.loads((self.out / 'artifacts.json').read_text())
        self.assertEqual((manifest['security_epoch'], manifest['floor']), (4, 'secure-element'))
        self.assertEqual(self.check().returncode, 0)

    def test_an_epoch_outside_the_counter_is_refused(self):
        self.assertNotEqual(self.build('--security-epoch', '2097152').returncode, 0)
        self.assertFalse(self.out.exists())

    def test_wrong_required_key_is_rejected(self):
        result = self.build()
        self.assertEqual(result.returncode, 0, result.stderr)
        # A separately generated key/control DTB is required, even for an unchanged FIT.
        wrong = self.base / 'wrong'
        wrong.mkdir()
        subprocess.run(['openssl', 'genpkey', '-algorithm', 'RSA', '-pkeyopt', 'rsa_keygen_bits:2048',
                        '-out', str(wrong / 'nexiq.key')], check=True, capture_output=True)
        subprocess.run(['openssl', 'req', '-new', '-x509', '-key', str(wrong / 'nexiq.key'),
                        '-subj', '/CN=wrong-key', '-out', str(wrong / 'nexiq.crt')], check=True, capture_output=True)
        subprocess.run([MKIMAGE, '-f', 'slot.its', '-k', str(wrong), '-K', str(self.base / 'control.dtb'),
                        '-r', 'wrong.itb'], cwd=self.out, check=True, capture_output=True)
        self.assertNotEqual(self.check(self.base / 'control.dtb').returncode, 0)

    def test_changed_root_metadata_and_disabled_kernel_verity_are_refused(self):
        meta = json.loads((self.root / 'root.json').read_text())
        meta['root_hash'] = '00' * 32
        (self.root / 'root.json').write_text(json.dumps(meta))
        self.assertNotEqual(self.build().returncode, 0)
        self.assertFalse(self.out.exists())
        self.kernel_config.write_text('CONFIG_DM_VERITY=m\n')
        self.assertNotEqual(self.build().returncode, 0)
        self.assertFalse(self.out.exists())


if __name__ == '__main__':
    unittest.main()

import json
import pathlib
import subprocess
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent


class RootTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.base = pathlib.Path(self.tmp.name)
        source = self.base / 'source'
        source.mkdir()
        (source / 'content').write_bytes(bytes(range(256)) * 128)
        self.root = self.base / 'root.squashfs'
        subprocess.run(['mksquashfs', str(source), str(self.root), '-noappend',
                        '-comp', 'zstd', '-noD', '-noF', '-processors', '1'], check=True, capture_output=True)
        self.out = self.base / 'out'

    def build(self):
        return subprocess.run(['python3', str(HERE / 'mk-root.py'), str(self.root),
                               str(self.out)], capture_output=True, text=True)

    def verify(self, metadata=None):
        meta = metadata or json.loads((self.out / 'root.json').read_text())
        payload = str(self.out / 'root.verity')
        return subprocess.run(['veritysetup', 'verify', payload, payload, meta['root_hash'],
                               '--no-superblock', '--format=1', '--hash=sha256',
                               '--data-block-size=4096', '--hash-block-size=4096',
                               '--data-blocks=' + str(meta['data_blocks']),
                               '--hash-offset=' + str(meta['hash_offset']),
                               '--salt=' + meta['salt']], capture_output=True)

    def test_real_verity_rejects_modified_data_and_hash_blocks(self):
        self.assertEqual(self.build().returncode, 0)
        meta = json.loads((self.out / 'root.json').read_text())
        self.assertEqual(meta['compatible'], 'nexiq-signage-cm5-verified-v1')
        self.assertEqual(self.verify().returncode, 0)
        payload = self.out / 'root.verity'
        original = payload.read_bytes()
        for offset in (0, meta['hash_offset']):
            corrupted = bytearray(original)
            corrupted[offset] ^= 1
            payload.write_bytes(corrupted)
            self.assertNotEqual(self.verify().returncode, 0)
            payload.write_bytes(original)
        meta['root_hash'] = '00' * 32
        self.assertNotEqual(self.verify(meta).returncode, 0)

    def test_invalid_input_and_existing_output_are_preserved(self):
        self.root.write_bytes(b'not squashfs')
        self.assertNotEqual(self.build().returncode, 0)
        self.assertFalse(self.out.exists())
        self.out.mkdir()
        (self.out / 'keep').write_text('prior artifact')
        self.assertNotEqual(self.build().returncode, 0)
        self.assertEqual((self.out / 'keep').read_text(), 'prior artifact')

    def test_unsupported_squashfs_compression_is_refused(self):
        source = self.base / 'source'
        self.root.unlink()
        subprocess.run(['mksquashfs', str(source), str(self.root), '-noappend',
                        '-comp', 'gzip', '-processors', '1'], check=True, capture_output=True)
        self.assertNotEqual(self.build().returncode, 0)
        self.assertFalse(self.out.exists())


if __name__ == '__main__':
    unittest.main()

#!/usr/bin/env python3
"""Build CM5 verity root data. Metadata is unsigned until embedded in a signed FIT.

Uses cryptsetup's documented format-1 layout, without a mutable superblock:
https://www.kernel.org/doc/html/latest/admin-guide/device-mapper/verity.html
"""
import argparse
import json
import pathlib
import secrets
import shutil
import subprocess
import sys

BLOCK = 4096
COMPATIBLE = 'nexiq-signage-cm5-verified-v1'


def build(root: pathlib.Path, out: pathlib.Path):
    # Creation is exclusive: never replace an existing release or partial build.
    if out.exists():
        raise ValueError('output already exists')
    size = root.stat().st_size
    with root.open('rb') as src:
        header = src.read(96)
        if header[:4] != b'hsqs' or size < 96:
            raise ValueError('input must be a built little-endian squashfs')
        # Format 4.0, compressor 6 (zstd), matching the required target decoder.
        # https://github.com/torvalds/linux/blob/v6.12/fs/squashfs/squashfs_fs.h
        if header[20:22] != b'\x06\x00' or header[28:32] != b'\x04\x00\x00\x00':
            raise ValueError('verified format requires squashfs 4.0 with zstd compression')
    blocks = (size + BLOCK - 1) // BLOCK
    if blocks > 262144:
        raise ValueError('root exceeds the verified format limit of 1 GiB')
    out.mkdir()
    try:
        payload = out / 'root.verity'
        shutil.copyfile(root, payload)
        with payload.open('ab') as dst:
            dst.write(bytes(blocks * BLOCK - size))
        salt = secrets.token_hex(32)
        tree = out / 'hash.tree'
        root_hash = out / 'root.hash'
        options = ['--no-superblock', '--format=1', '--hash=sha256',
                   '--data-block-size=4096', '--hash-block-size=4096',
                   '--data-blocks=' + str(blocks), '--salt=' + salt]
        subprocess.run(['veritysetup', 'format', str(payload), str(tree), *options,
                        '--root-hash-file=' + str(root_hash)], check=True,
                       capture_output=True, text=True)
        digest = root_hash.read_text().strip()
        if len(digest) != 64 or any(c not in '0123456789abcdef' for c in digest):
            raise ValueError('veritysetup returned an invalid SHA-256 root hash')
        with payload.open('ab') as dst, tree.open('rb') as src:
            shutil.copyfileobj(src, dst)
        if payload.stat().st_size % BLOCK:
            raise ValueError('verity tree is not block aligned')
        subprocess.run(['veritysetup', 'verify', str(payload), str(payload), digest,
                        *options, '--hash-offset=' + str(blocks * BLOCK)],
                       check=True, capture_output=True, text=True)
        tree.unlink()
        root_hash.unlink()
        metadata = dict(schema=1, compatible=COMPATIBLE, block_size=BLOCK,
                        data_blocks=blocks, hash_offset=blocks * BLOCK,
                        payload_bytes=payload.stat().st_size, root_hash=digest, salt=salt)
        (out / 'root.json').write_text(json.dumps(metadata, indent=2) + '\n')
    except BaseException:
        shutil.rmtree(out)
        raise


def main():
    parser = argparse.ArgumentParser(description=__doc__.split('\n')[0])
    parser.add_argument('rootfs', type=pathlib.Path)
    parser.add_argument('out', type=pathlib.Path)
    args = parser.parse_args()
    try:
        build(args.rootfs, args.out)
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        print('mk-root: ' + str(error), file=sys.stderr)
        return 1
    print('mk-root: verified root data created; boot authentication still required')
    return 0


if __name__ == '__main__':
    sys.exit(main())

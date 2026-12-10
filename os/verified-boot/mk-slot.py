#!/usr/bin/env python3
"""Build offline CM5 verified-format slot artifacts. Does not enable secure boot.

FIT configuration signing and required control-DTB keys follow pinned U-Boot:
https://docs.u-boot.org/en/v2026.01/usage/fit/signature.html
"""
import argparse
import hashlib
import importlib.util
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys

HERE = pathlib.Path(__file__).resolve().parent
COMPATIBLE = 'nexiq-signage-cm5-verified-v1'
HEADER_BYTES = 128 * 1024 * 1024
REQUIRED_CONFIG = ('CONFIG_BLK_DEV_DM', 'CONFIG_DM_VERITY', 'CONFIG_BLK_DEV_INITRD',
                   'CONFIG_DEVTMPFS', 'CONFIG_SQUASHFS', 'CONFIG_SQUASHFS_ZSTD',
                   'CONFIG_CRYPTO_SHA256', 'CONFIG_MMC_BLOCK', 'CONFIG_RD_GZIP')
MKIMAGE = os.environ.get('MKIMAGE', 'mkimage')
CHECK = os.environ.get('FIT_CHECK_SIGN', 'fit_check_sign')


def run(*argv, cwd=None):
    return subprocess.run(list(map(str, argv)), cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


def metadata(root):
    m = json.loads((root / 'root.json').read_text())
    keys = {'schema', 'compatible', 'block_size', 'data_blocks', 'hash_offset', 'payload_bytes', 'root_hash', 'salt'}
    if set(m) != keys or m['compatible'] != COMPATIBLE:
        raise ValueError('not CM5 verified-format root metadata')
    if any(type(m[key]) is not int for key in ('schema', 'block_size', 'data_blocks', 'hash_offset', 'payload_bytes')):
        raise ValueError('root sizes must be integers')
    if (m['schema'] != 1 or m['block_size'] != 4096 or not 1 <= m['data_blocks'] <= 262144 or
            m['hash_offset'] != m['data_blocks'] * 4096 or m['payload_bytes'] < m['hash_offset'] or
            m['payload_bytes'] % 4096 or m['payload_bytes'] > 2162688 * 512 or
            (root / 'root.verity').stat().st_size != m['payload_bytes']):
        raise ValueError('invalid root geometry')
    for field in ('root_hash', 'salt'):
        if not isinstance(m[field], str) or not re.fullmatch('[0-9a-f]{64}', m[field]):
            raise ValueError('invalid SHA-256 root hash or salt')
    payload = root / 'root.verity'
    with payload.open('rb') as src:
        header = src.read(96)
    if header[:4] != b'hsqs' or header[20:22] != b'\x06\x00' or header[28:32] != b'\x04\x00\x00\x00':
        raise ValueError('verified format requires squashfs 4.0 with zstd compression')
    run('veritysetup', 'verify', payload, payload, m['root_hash'], '--no-superblock', '--format=1',
        '--hash=sha256', '--data-block-size=4096', '--hash-block-size=4096',
        '--data-blocks=' + str(m['data_blocks']), '--hash-offset=' + str(m['hash_offset']), '--salt=' + m['salt'])
    return m


def archive(target, out, m, readelf, version, epoch=1, floor='none'):
    spec = importlib.util.spec_from_file_location('recovery_archive', HERE.parent /
        'buildroot/board/nexiq/common/recovery/mk-recovery.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)

    class VerifiedArchive(module.Archive):
        def elf_deps(self, path):
            # Helpers and all recursively included libraries must be target AArch64 ELF.
            with open(path, 'rb') as file:
                header = file.read(20)
            if header[:7] != b'\x7fELF\x02\x01\x01' or header[18:20] != b'\xb7\x00':
                raise ValueError('initramfs ELF is not little-endian AArch64')
            run(readelf, '-l', '-d', '-W', path)
            return super().elf_deps(path)

    a = VerifiedArchive(str(target), readelf)
    a.add_top_level_links()
    for name in ('busybox', 'veritysetup', 'dmsetup', 'blkid'):
        candidate = next((path for path in ('usr/bin/' + name, 'usr/sbin/' + name)
                          if (target / path).is_file()), None)
        if candidate is None or not os.access(target / candidate, os.X_OK) or not a.is_elf(str(target / candidate)):
            raise ValueError('missing target ELF helper: ' + name)
        a.add(candidate)
    if floor == 'secure-element':
        # The rollback floor is read from the chip at boot (ADR 0027).
        if not (target / 'usr/bin/nexiq-se').is_file() or not a.is_elf(str(target / 'usr/bin/nexiq-se')):
            raise ValueError('missing target ELF helper: nexiq-se (the secure-element floor)')
        a.add('usr/bin/nexiq-se')
    a.add_applets('usr/bin/busybox', ['sh', 'mount', 'mkdir', 'cat', 'grep', 'tr', 'sleep', 'reboot', 'switch_root'])
    a.entries.setdefault('bin', dict(type='link', target='usr/bin'))
    for directory in ('dev', 'proc', 'sys', 'run', 'newroot'):
        a.entries.setdefault(directory, dict(type='dir', mode=0o755))
    a.entries['dev/console'] = dict(type='chr', mode=0o600, rdev=(5, 1))
    a.add_file_from('init', str(HERE / 'init'), 0o755)
    meta = out / 'root.meta'
    meta.write_text('FORMAT cm5-verified-v1\nOS_VERSION ' + version + '\nROOT_HASH ' + m['root_hash'] + '\nROOT_SALT ' + m['salt'] +
                    '\nDATA_BLOCKS ' + str(m['data_blocks']) + '\nPAYLOAD_SECTORS ' +
                    str(m['payload_bytes'] // 512) + '\nSECURITY_EPOCH ' + str(epoch) + '\nFLOOR ' + floor + '\n')
    a.add_file_from('etc/nexiq/root.meta', str(meta), 0o644)
    a.write(str(out / 'initramfs.cpio.gz'))


def build(args):
    if args.out.exists():
        raise ValueError('output already exists')
    if not re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?', args.version) or len(args.version) > 64:
        raise ValueError('invalid OS version')
    if not 0 <= args.security_epoch <= 2097151:
        raise ValueError('security epoch out of the secure element counter range')
    config = set(args.kernel_config.read_text().splitlines())
    if any(key + '=y' not in config for key in REQUIRED_CONFIG):
        raise ValueError('kernel must build in initramfs, storage, squashfs and dm-verity support')
    if 'CONFIG_PANIC_TIMEOUT=10' not in config:
        raise ValueError('verified kernel must reset after a failed PID1 handoff')
    with args.kernel.open('rb') as kernel:
        if kernel.read(60)[56:60] != b'ARM\x64':
            raise ValueError('kernel is not an arm64 Image')
    if 'raspberrypi,5-compute-module' not in run('fdtget', args.dtb, '/', 'compatible').split():
        raise ValueError('DTB is not for CM5')
    if run(MKIMAGE, '-V') != 'mkimage version 2026.01':
        raise ValueError('use the pinned U-Boot 2026.01 host tools')
    m = metadata(args.root)
    args.out.mkdir()
    try:
        archive(args.target, args.out, m, args.readelf, args.version, args.security_epoch, args.floor)
        for source, dest in ((args.kernel, 'Image'), (args.dtb, 'cm5.dtb'), (args.control, 'control.dtb')):
            shutil.copyfile(source, args.out / dest)
        its = '''/dts-v1/;
/ {
 description = "NEXIQ CM5 verified slot";
 #address-cells = <1>;
 images {
  kernel { data = /incbin/("Image"); type = "kernel"; arch = "arm64"; os = "linux";
   compression = "none"; load = <0x02000000>; entry = <0x02000000>; hash-1 { algo = "sha256"; }; };
  ramdisk { data = /incbin/("initramfs.cpio.gz"); type = "ramdisk"; arch = "arm64"; os = "linux";
   compression = "gzip"; hash-1 { algo = "sha256"; }; };
  fdt { data = /incbin/("cm5.dtb"); type = "flat_dt"; arch = "arm64";
   compression = "none"; hash-1 { algo = "sha256"; }; };
 };
 configurations {
  default = "cm5";
  cm5 { kernel = "kernel"; ramdisk = "ramdisk"; fdt = "fdt";
   signature-1 { algo = "sha256,rsa2048"; key-name-hint = "nexiq";
    sign-images = "kernel", "ramdisk", "fdt"; };
  };
 };
};
'''
        (args.out / 'slot.its').write_text(its)
        run(MKIMAGE, '-f', 'slot.its', '-k', args.keys.resolve(), '-K', 'control.dtb', '-r', 'slot.itb', cwd=args.out)
        if run('fdtget', args.out / 'control.dtb', '/signature/key-nexiq', 'required') != 'conf':
            raise ValueError('control DTB does not require configuration signatures')
        run(CHECK, '-f', args.out / 'slot.itb', '-k', args.out / 'control.dtb', '-c', 'cm5')
        fit = args.out / 'slot.itb'
        if fit.stat().st_size > HEADER_BYTES:
            raise ValueError('FIT exceeds the fixed 128 MiB region')
        with (args.out / 'slot.img').open('wb') as slot, fit.open('rb') as src:
            shutil.copyfileobj(src, slot)
            slot.seek(HEADER_BYTES)
            with (args.root / 'root.verity').open('rb') as root:
                shutil.copyfileobj(root, slot)
        hashes = {}
        for name in ('slot.img', 'slot.itb', 'control.dtb'):
            digest = hashlib.sha256()
            with (args.out / name).open('rb') as src:
                for chunk in iter(lambda: src.read(1024 * 1024), b''):
                    digest.update(chunk)
            hashes[name] = digest.hexdigest()
        manifest = dict(schema=1, compatible=COMPATIBLE, version=args.version,
                        security_epoch=args.security_epoch, floor=args.floor,
                        root_offset_bytes=HEADER_BYTES, boot_chain_verified=False, sha256=hashes)
        (args.out / 'artifacts.json').write_text(json.dumps(manifest, indent=2) + '\n')
    except BaseException:
        shutil.rmtree(args.out)
        raise


def main():
    parser = argparse.ArgumentParser(description=__doc__.split('\n')[0])
    for arg in ('root', 'target', 'kernel', 'kernel-config', 'dtb', 'control', 'keys', 'out'):
        parser.add_argument('--' + arg, required=True, type=pathlib.Path)
    parser.add_argument('--version', required=True)
    parser.add_argument('--readelf', default='readelf')
    parser.add_argument('--security-epoch', type=int, default=int((HERE.parent / 'security/epoch').read_text()),
                        help="the release's security epoch (default: os/security/epoch)")
    parser.add_argument('--floor', choices=('none', 'secure-element'), default='none',
                        help='where the boot reads its rollback floor: secure-element on production boards')
    args = parser.parse_args()
    try:
        build(args)
    except (OSError, ValueError, SystemExit, subprocess.CalledProcessError) as error:
        print('mk-slot: ' + str(error), file=sys.stderr)
        return 1
    print('mk-slot: signed payload created; U-Boot/EEPROM policy and bench gates remain open')
    return 0


if __name__ == '__main__':
    sys.exit(main())

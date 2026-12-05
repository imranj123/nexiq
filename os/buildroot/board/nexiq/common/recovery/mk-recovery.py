#!/usr/bin/env python3
"""Assemble the recovery initramfs from a finished Buildroot target tree.

    mk-recovery.py TARGET_DIR OUT.cpio.gz [--manifest FILE] [--init FILE]
                   [--readelf BIN]

U-Boot boots it when every slot is out of attempts (boot.cmd): both root
filesystems failed, so everything recovery needs has to be in here, taken from
the same build as the slots. files.txt lists what: paths and globs from the
target, the shared libraries their ELF files need (from readelf, recursively),
kernel modules with their modules.dep dependencies, and busybox applets.

The archive is written directly in the kernel's newc cpio format, so every
entry is owned by root and /dev/console exists without privileges (the kernel
opens it before /init runs).
"""

from __future__ import annotations

import argparse
import glob
import gzip
import os
import stat
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))


class Archive:
    def __init__(self, target: str, readelf: str):
        self.target = os.path.realpath(target)
        self.readelf = readelf
        # path (relative, no leading slash) -> entry
        self.entries: dict[str, dict] = {}

    # ---- paths ------------------------------------------------------------
    def canonical(self, rel: str) -> str:
        """rel with every directory symlink in the target resolved (merged
        /usr: bin -> usr/bin), the last component kept as it is."""
        rel = os.path.normpath(rel.lstrip("/"))
        parent = os.path.dirname(rel)
        real = os.path.realpath(os.path.join(self.target, parent))
        if not (real == self.target or real.startswith(self.target + os.sep)):
            raise SystemExit(f"mk-recovery: {rel} leaves the target tree")
        base = os.path.relpath(real, self.target)
        return os.path.normpath(os.path.join(base, os.path.basename(rel)))

    def mkdirs(self, rel: str) -> None:
        d = os.path.dirname(rel)
        while d and d != ".":
            self.entries.setdefault(d, {"type": "dir", "mode": 0o755})
            d = os.path.dirname(d)

    def add(self, rel: str, required: bool = True) -> None:
        rel = self.canonical(rel)
        if rel in self.entries:
            return
        src = os.path.join(self.target, rel)
        if not os.path.lexists(src):
            if required:
                raise SystemExit(f"mk-recovery: {rel} is not in the target")
            return
        self.mkdirs(rel)
        st = os.lstat(src)
        if stat.S_ISLNK(st.st_mode):
            dest = os.readlink(src)
            self.entries[rel] = {"type": "link", "target": dest}
            follow = dest if dest.startswith("/") else os.path.join(os.path.dirname(rel), dest)
            self.add(follow, required)
        elif stat.S_ISDIR(st.st_mode):
            self.entries[rel] = {"type": "dir", "mode": stat.S_IMODE(st.st_mode)}
            for name in sorted(os.listdir(src)):
                self.add(os.path.join(rel, name), required)
        elif stat.S_ISREG(st.st_mode):
            self.entries[rel] = {"type": "file", "mode": stat.S_IMODE(st.st_mode), "src": src,
                                 "mtime": int(st.st_mtime)}
            if self.is_elf(src):
                for dep in self.elf_deps(src):
                    self.add(dep)

    @staticmethod
    def is_elf(path: str) -> bool:
        with open(path, "rb") as f:
            return f.read(4) == b"\x7fELF"

    def elf_deps(self, path: str) -> list[str]:
        """The interpreter and the NEEDED libraries, as target paths."""
        out = []
        prog = subprocess.run([self.readelf, "-l", "-d", "-W", path], capture_output=True, text=True, check=False)
        for line in prog.stdout.splitlines():
            if "Requesting program interpreter:" in line:
                out.append(line.split(":", 1)[1].strip().rstrip("]").strip())
            elif "(NEEDED)" in line and "[" in line:
                lib = line.rsplit("[", 1)[1].rstrip("]")
                found = self.find_lib(lib)
                if not found:
                    raise SystemExit(f"mk-recovery: {os.path.relpath(path, self.target)} needs {lib}, not in the target")
                out.append(found)
        return out

    def find_lib(self, name: str) -> str | None:
        for d in ("usr/lib", "lib", "usr/lib64", "lib64"):
            if os.path.lexists(os.path.join(self.target, d, name)):
                return os.path.join(d, name)
        return None

    # ---- modules ----------------------------------------------------------
    def add_modules(self, names: list[str]) -> None:
        for moddir in sorted(glob.glob(os.path.join(self.target, "lib/modules/*"))):
            if not os.path.isdir(moddir):
                continue
            rel_moddir = os.path.relpath(moddir, self.target)
            deps = self.read_modules_dep(os.path.join(moddir, "modules.dep"))
            by_name = {self.modname(p): p for p in deps}
            want = []
            for n in names:
                key = n.replace("-", "_")
                if key in by_name:
                    want.append(by_name[key])
            seen: set[str] = set()
            while want:
                p = want.pop()
                if p in seen:
                    continue
                seen.add(p)
                want.extend(deps.get(p, []))
            for p in sorted(seen):
                self.add(os.path.join(rel_moddir, p))
            # modules.dep and friends, so modprobe resolves what is there.
            for meta in ("modules.dep", "modules.dep.bin", "modules.alias", "modules.alias.bin",
                         "modules.builtin", "modules.builtin.bin", "modules.builtin.modinfo",
                         "modules.order", "modules.softdep", "modules.symbols", "modules.symbols.bin"):
                self.add(os.path.join(rel_moddir, meta), required=False)

    @staticmethod
    def modname(path: str) -> str:
        base = os.path.basename(path)
        for ext in (".ko.zst", ".ko.xz", ".ko.gz", ".ko"):
            if base.endswith(ext):
                base = base[: -len(ext)]
                break
        return base.replace("-", "_")

    @staticmethod
    def read_modules_dep(path: str) -> dict[str, list[str]]:
        deps: dict[str, list[str]] = {}
        if not os.path.exists(path):
            return deps
        with open(path, encoding="utf-8") as f:
            for line in f:
                if ":" not in line:
                    continue
                mod, rest = line.split(":", 1)
                deps[mod.strip()] = rest.split()
        return deps

    # ---- extras -----------------------------------------------------------
    def add_applets(self, busybox: str, names: list[str]) -> None:
        """Symlinks to busybox for applets nothing else provides."""
        bb = self.canonical(busybox)
        if bb not in self.entries:
            self.add(busybox)
        bindir = os.path.dirname(bb)
        for name in names:
            rel = os.path.join(bindir, name)
            if rel not in self.entries:
                self.entries[rel] = {"type": "link", "target": os.path.basename(bb)}

    def add_top_level_links(self) -> None:
        """The target's merged-/usr links (bin -> usr/bin, lib -> usr/lib)."""
        for name in ("bin", "sbin", "lib", "lib64", "usr/sbin", "usr/lib64"):
            src = os.path.join(self.target, name)
            if os.path.islink(src) and name not in self.entries:
                self.mkdirs(name)
                self.entries[name] = {"type": "link", "target": os.readlink(src)}

    def add_file_from(self, rel: str, src: str, mode: int) -> None:
        self.mkdirs(rel)
        self.entries[rel] = {"type": "file", "mode": mode, "src": src, "mtime": int(os.stat(src).st_mtime)}

    # ---- output -----------------------------------------------------------
    def write(self, out: str) -> None:
        ino = 1
        # No name or time in the gzip header: the same tree gives the same bytes.
        with open(out, "wb") as raw, gzip.GzipFile(filename="", mode="wb", compresslevel=9, fileobj=raw, mtime=0) as gz:
            for path in sorted(self.entries):
                e = self.entries[path]
                ino += 1
                if e["type"] == "dir":
                    mode, data, rdev = stat.S_IFDIR | e["mode"], b"", (0, 0)
                elif e["type"] == "link":
                    mode, data, rdev = stat.S_IFLNK | 0o777, e["target"].encode(), (0, 0)
                elif e["type"] == "chr":
                    mode, data, rdev = stat.S_IFCHR | e["mode"], b"", e["rdev"]
                else:
                    with open(e["src"], "rb") as f:
                        data = f.read()
                    mode, rdev = stat.S_IFREG | e["mode"], (0, 0)
                write_entry(gz, path, ino, mode, data, rdev, e.get("mtime", 0))
            write_entry(gz, "TRAILER!!!", 0, 0, b"", (0, 0), 0)


def write_entry(f, name: str, ino: int, mode: int, data: bytes, rdev: tuple[int, int], mtime: int) -> None:
    """One newc entry: header, name, data, each padded to 4 bytes. uid/gid 0."""
    nb = name.encode() + b"\0"
    fields = [ino, mode, 0, 0, 1 if not stat.S_ISDIR(mode) else 2, mtime, len(data), 0, 0, rdev[0], rdev[1], len(nb), 0]
    header = b"070701" + b"".join(b"%08X" % v for v in fields)
    f.write(header + nb)
    f.write(b"\0" * ((4 - (len(header) + len(nb)) % 4) % 4))
    f.write(data)
    f.write(b"\0" * ((4 - len(data) % 4) % 4))


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("target")
    ap.add_argument("out")
    ap.add_argument("--manifest", default=os.path.join(HERE, "files.txt"))
    ap.add_argument("--init", default=os.path.join(HERE, "init"))
    ap.add_argument("--readelf", default=os.environ.get("READELF", "readelf"))
    ap.add_argument("--accounts", help="directory with passwd and group from the finished rootfs")
    args = ap.parse_args()

    a = Archive(args.target, args.readelf)
    a.add_top_level_links()
    with open(args.manifest, encoding="utf-8") as f:
        for raw in f:
            line = raw.split("#", 1)[0].strip()
            if not line:
                continue
            kind, _, rest = line.partition(" ")
            if kind == "modules:":
                a.add_modules(rest.split())
            elif kind == "applets:":
                a.add_applets("usr/bin/busybox", rest.split())
            elif kind == "optional:":
                for pattern in rest.split():
                    for m in sorted(glob.glob(pattern, root_dir=a.target)) or []:
                        a.add(m, required=False)
            else:
                matches = sorted(glob.glob(line, root_dir=a.target))
                if not matches:
                    raise SystemExit(f"mk-recovery: nothing in the target matches {line}")
                for m in matches:
                    a.add(m)
    if args.accounts:
        for name in ("passwd", "group"):
            a.add_file_from(f"etc/{name}", os.path.join(args.accounts, name), 0o644)
    # The kernel runs /init and needs /dev/console before it does.
    a.add_file_from("init", args.init, 0o755)
    for d in ("dev", "proc", "sys", "run", "tmp", "data", "mnt/usb", "var"):
        a.mkdirs(d + "/x")
        a.entries.setdefault(d, {"type": "dir", "mode": 0o755})
    a.entries["dev/console"] = {"type": "chr", "mode": 0o600, "rdev": (5, 1)}
    a.write(args.out)
    print(f"mk-recovery: {args.out} ({len(a.entries)} entries, {os.path.getsize(args.out) // 1024} KiB)")
    return 0


if __name__ == "__main__":
    sys.exit(main())

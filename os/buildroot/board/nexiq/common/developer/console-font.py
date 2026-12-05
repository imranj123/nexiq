#!/usr/bin/env python3
"""Rasterize the bundled monospace font for Linux's framebuffer console."""
import struct
import subprocess
import sys
from pathlib import Path

font, output = map(Path, sys.argv[1:])
for width, height, point, baseline in [(12, 24, 18, 18), (16, 32, 24, 25)]:
    stride = (width + 7) // 8
    sheet_width = width * 16
    sheet_height = height * 16
    commands = []
    for code in range(33, 127):
        char = chr(code).replace("\\", "\\\\").replace("'", "\\'")
        x = code % 16 * width + 1
        y = code // 16 * height + baseline
        commands.append(f"text {x},{y} '{char}'")
    pixels = subprocess.check_output([
        "convert", "-size", f"{sheet_width}x{sheet_height}", "xc:black",
        "-font", str(font), "-pointsize", str(point), "-fill", "white",
        "-draw", " ".join(commands), "-threshold", "42%", "-depth", "8", "gray:-",
    ])
    if len(pixels) != sheet_width * sheet_height:
        raise ValueError("unexpected console font raster size")

    header = struct.pack("<8I", 0x864AB572, 0, 32, 1, 256, stride * height, height, width)
    bitmaps = bytearray(256 * stride * height)
    unicode_table = bytearray()
    for code in range(256):
        x0 = code % 16 * width
        y0 = code // 16 * height
        for y in range(height):
            for x in range(width):
                if pixels[(y0 + y) * sheet_width + x0 + x]:
                    bitmaps[(code * height + y) * stride + x // 8] |= 1 << (7 - x % 8)
        if 32 <= code <= 126:
            unicode_table.append(code)
        unicode_table.append(0xFF)
    (output / f"{width}x{height}.psf").write_bytes(header + bitmaps + unicode_table)

"""Blocky PNG pictures for test projects. usage: pictures.py <icon|scene> <seed> <path>"""
import random
import struct
import sys
import zlib

kind, seed, path = sys.argv[1:]
rnd = random.Random(seed)
PALETTES = [
    ["2f3e46", "52796f", "84a98c", "cad2c5"],
    ["3d2c2e", "8c5a3c", "d9a566", "f3e0b5"],
    ["22223b", "4a4e69", "9a8c98", "f2e9e4"],
    ["0b3954", "087e8b", "bfd7ea", "ff5a5f"],
    ["3a0f1d", "7b2d26", "d7c9aa", "0b7a75"],
]
colors = [tuple(bytes.fromhex(c)) for c in rnd.choice(PALETTES)]
if kind == "icon":  # an 8x8 pattern, mirrored
    width = height = 128
    cells = [[rnd.choice(colors) for _ in range(4)] for _ in range(8)]
    pixel = lambda x, y: cells[y // 16][min(x // 16, 7 - x // 16)]
else:  # hills of blocks under a flat sky
    width, height, size = 1280, 720, 40
    levels, level = [], 9
    for _ in range(width // size):
        level = max(5, min(14, level + rnd.choice([-1, 0, 0, 1])))
        levels.append(level)
    shade = [[rnd.randint(-8, 8) for _ in range(width // size)] for _ in range(height // size)]

    def pixel(x, y):
        column, row = x // size, y // size
        if row < levels[column]:
            return colors[3]
        base = colors[1] if row == levels[column] else colors[0]
        return tuple(max(0, min(255, c + shade[row][column])) for c in base)

rows = b"".join(b"\0" + b"".join(bytes(pixel(x, y)) for x in range(width)) for y in range(height))
chunk = lambda tag, data: struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data))
with open(path, "wb") as f:
    f.write(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows, 9)) + chunk(b"IEND", b""))

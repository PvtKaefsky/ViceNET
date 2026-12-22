"""Makes the picture and the table of the letters VISE's atlas lacks.

Usage: fork_phone_letters.py [--check]

Writes vicenet_fork_letters.png and vicenet_fork_letters.luau into
plugin/scripts/. With --check it writes nothing and exits 1 where the pixels or
the table differ from what it makes. Needs network access and clang, or the C
compiler CC names. Roboto and imgui's copy of stb_truetype are downloaded and
checked against their SHA-256.

A row of the table is x, y, w, h in the picture, the offset of the rectangle
from the pen and from the top of the capitals, and the advance, in pixels.
"""

import ctypes
import hashlib
import os
import pathlib
import shlex
import struct
import subprocess
import sys
import tempfile
import urllib.request
import zlib

OUT = pathlib.Path(__file__).resolve().parent.parent / "plugin" / "scripts"
NAME = "vicenet_fork_letters"
ROBOTO = "https://raw.githubusercontent.com/googlefonts/roboto-2/v2.138/src/hinted/"
SOURCES = {
    "imstb_truetype.h": ("https://raw.githubusercontent.com/ocornut/imgui/v1.91.6/",
                         "87f08919ae8e7223451d0e9d06b62829075d3e920c9e6ad436db9d7e7427ffce"),
    "Roboto-Medium.ttf": (ROBOTO, "2879a5ecb7fbfa13a7fc3e2cdd7fecbf73aa45e91b541dfdfa2c442eed0aac21"),
    "Roboto-Bold.ttf": (ROBOTO, "61f89f8db49261c2f6106e8dccc35df7b2f7ed909020db40a3fc905e95f99334"),
}
FACES = (("plain", "Roboto-Medium.ttf"), ("bold", "Roboto-Bold.ttf"))
LETTERS = "".join(map(chr, range(0x410, 0x450))) + "Ёё«»„№−●"
DRAWN_AS = {"●": "•"}
SIZE, WIDTH, HEIGHT = 40, 1024, 256


def fetch(folder):
    """Downloads SOURCES into folder and exits where a file is not the pinned one."""
    for name, (url, digest) in SOURCES.items():
        with urllib.request.urlopen(url + name, timeout=60) as reply:
            data = reply.read()
        if hashlib.sha256(data).hexdigest() != digest:
            sys.exit(f"{name}: not the pinned file")
        (folder / name).write_bytes(data)


def rasterizer(folder):
    """Returns stb_truetype as a loaded library."""
    source, library = folder / "stb.c", folder / "stb.so"
    source.write_text('#define STB_TRUETYPE_IMPLEMENTATION\n#include "imstb_truetype.h"\n')
    subprocess.run([*shlex.split(os.environ.get("CC", "clang")), "-O1", "-w", "-ffp-contract=off", "-shared", "-fPIC",
                    "-o", library, source, "-lm"], check=True)
    stb = ctypes.CDLL(str(library))
    stb.stbtt_ScaleForMappingEmToPixels.restype = ctypes.c_float
    return stb


def draw(stb, font, place, alpha):
    """Draws LETTERS of one font into alpha and returns the capitals' height and the rows."""
    info = ctypes.create_string_buffer(1024)
    if not stb.stbtt_InitFont(info, font, 0):
        sys.exit("the font cannot be read")
    scale = ctypes.c_float(stb.stbtt_ScaleForMappingEmToPixels(info, ctypes.c_float(SIZE)))
    box = [ctypes.c_int() for _ in range(4)]
    refs = [ctypes.byref(b) for b in box]
    stb.stbtt_GetCodepointBox(info, ord("H"), *refs)
    cap = box[3].value * scale.value
    rows = {}
    for letter in LETTERS:
        code = ord(DRAWN_AS.get(letter, letter))
        if not stb.stbtt_FindGlyphIndex(info, code):
            sys.exit(f"the font has no {letter}")
        stb.stbtt_GetCodepointBitmapBox(info, code, scale, scale, *refs)
        left, up, right, down = (b.value for b in box)
        w, h = right - left, down - up
        pixels = ctypes.create_string_buffer(w * h)
        stb.stbtt_MakeCodepointBitmap(info, pixels, w, h, w, scale, scale, code)
        x, y = place(w + 2, h + 2)
        for line in range(h):
            at = (y + 1 + line) * WIDTH + x + 1
            alpha[at:at + w] = pixels.raw[line * w:(line + 1) * w]
        advance = ctypes.c_int()
        stb.stbtt_GetCodepointHMetrics(info, code, ctypes.byref(advance), None)
        rows[letter] = (x, y, w + 2, h + 2, left - 1, round(cap + up - 1, 2), round(advance.value * scale.value, 2))
    return round(cap, 2), rows


def shelves():
    """Returns a function that gives each rectangle its place, row by row."""
    x = y = tallest = 0

    def place(w, h):
        nonlocal x, y, tallest
        if x + w > WIDTH:
            x, y, tallest = 0, y + tallest + 1, 0
        if y + h > HEIGHT:
            sys.exit("the picture is full")
        at = x, y
        x, tallest = x + w + 1, max(tallest, h)
        return at

    return place


def png(alpha):
    """Returns a PNG of white pixels with the given alpha."""
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    rows = b"".join(b"\0" + b"".join(b"\xff\xff\xff" + bytes((a,)) for a in alpha[y * WIDTH:(y + 1) * WIDTH])
                    for y in range(HEIGHT))
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">2I5B", WIDTH, HEIGHT, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(rows, 9)) + chunk(b"IEND", b""))


def pixels_of(data):
    """Returns the bytes a PNG made by png() holds before compression."""
    at, body = 8, b""
    while at < len(data):
        size, kind = struct.unpack(">I4s", data[at:at + 8])
        if kind == b"IDAT":
            body += data[at + 8:at + 8 + size]
        at += size + 12
    return zlib.decompress(body)


def table(fonts):
    """Returns the Luau module with the rows of every face."""
    lines = ["--!strict", "return {", f'    file = "lib/{NAME}.png",', f'    name = "{NAME}",',
             f"    width = {WIDTH},", f"    height = {HEIGHT},"]
    for face, (cap, rows) in fonts.items():
        lines += [f"    {face} = {{", f"        cap = {cap},", "        glyphs = {"]
        lines += [f'            ["{letter}"] = {{ {", ".join(map(str, row))} }},' for letter, row in rows.items()]
        lines += ["        } :: { [string]: { number } },", "    },"]
    return "\n".join(lines + ["}", ""])


def main():
    if sys.argv[1:] not in ([], ["--check"]):
        sys.exit(__doc__)
    with tempfile.TemporaryDirectory() as name:
        folder = pathlib.Path(name)
        fetch(folder)
        stb = rasterizer(folder)
        alpha, place = bytearray(WIDTH * HEIGHT), shelves()
        fonts = {face: draw(stb, (folder / file).read_bytes(), place, alpha) for face, file in FACES}
    picture, rows = png(alpha), table(fonts)
    picture_file, table_file = OUT / f"{NAME}.png", OUT / f"{NAME}.luau"
    if sys.argv[1:]:
        if pixels_of(picture_file.read_bytes()) != pixels_of(picture) or table_file.read_text("utf-8") != rows:
            sys.exit(f"{NAME}: differs from what {sys.argv[0]} makes")
        print(f"{NAME}: as made")
        return
    picture_file.write_bytes(picture)
    table_file.write_bytes(rows.encode())


if __name__ == "__main__":
    main()

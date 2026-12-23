"""Pack the unsigned, single-file ULMO image produced by package-macos.sh.

UDIF stores independent runs of sectors. Repack those runs contiguously,
trying the standard XZ ARM64 filter on larger LZMA runs. Keep the original
sector mapping and partition checksums. Never modify the app or a signed DMG.
"""

import lzma
import plistlib
import struct
import subprocess
import sys
from pathlib import Path


RUN = struct.Struct(">IIQQQQ")  # type, reserved, sector, count, file offset, length
LZMA = 0x80000008


def compress_block(block, sectors):
    raw = lzma.decompress(block)
    if len(raw) != sectors * 512:
        raise ValueError("unexpected uncompressed sector count")
    # Instructions are four bytes wide. For data (including already compressed
    # artwork) the original encoder can win; always take the smaller stream.
    candidate = subprocess.check_output([
        "xz", "--stdout", "--threads=1", "--check=none", "--arm64",
        "--lzma2=preset=6,dict=1MiB,lc=2,lp=2,pb=2",
    ], input=raw)
    return min(block, candidate, key=len)


def compact(image):
    footer = bytearray(image[-512:])
    offset, length = struct.unpack_from(">QQ", footer, 216)
    # Only accept hdiutil's unsigned v4 layout: data, XML, koly trailer.
    # Reject split images, resource forks, compressed-data hashes and signatures.
    if (struct.unpack_from(">4sII", footer) != (b"koly", 4, 512)
            or struct.unpack_from(">5Q", footer, 16) != (0, 0, offset, 0, 0)
            or any(footer[80:216]) or any(footer[296:312])
            or offset + length + 512 != len(image)):
        raise ValueError("unsupported UDIF layout; expected unsigned hdiutil ULMO")
    plist = plistlib.loads(image[offset:offset + length])
    packed = bytearray()
    for entry in plist["resource-fork"]["blkx"]:
        table = bytearray(entry["Data"])
        count, = struct.unpack_from(">I", table, 200)
        if (table[:8] != b"mish\x00\x00\x00\x01" or any(table[24:32])
                or len(table) != 204 + count * RUN.size):
            raise ValueError("unsupported UDIF block table")
        for pos in range(204, len(table), RUN.size):
            kind, _, _, sectors, start, size = RUN.unpack_from(table, pos)
            if not size:  # zero-fill, skipped sectors, or terminator
                continue
            if kind not in (1, LZMA) or start + size > offset:
                raise ValueError("unexpected UDIF run")
            block = image[start:start + size]
            if kind == LZMA and size >= 65536:
                block = compress_block(block, sectors)
            struct.pack_into(">QQ", table, pos + 24, len(packed), len(block))
            packed.extend(block)
        entry["Data"] = bytes(table)
    xml = plistlib.dumps(plist, sort_keys=False)
    struct.pack_into(">Q", footer, 32, len(packed))
    struct.pack_into(">QQ", footer, 216, len(packed), len(xml))
    return packed + xml + footer


if __name__ == "__main__":
    source, destination = map(Path, sys.argv[1:])
    destination.write_bytes(compact(source.read_bytes()))

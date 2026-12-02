#!/usr/bin/env python3
"""Read 192x432 Android RGB frames from stdin; emit timing and fixture pixel counts."""

import struct
import sys
import time

WIDTH, HEIGHT = 192, 432
PAYLOAD = WIDTH * HEIGHT * 3
HEADER = struct.Struct("<5I")
# The pilot gallery fixture is a solid JPEG; allow small decoder color differences.
MASKS = tuple(bytes(abs(value - channel) <= 8 for value in range(256)) for channel in (38, 112, 160))


def main() -> None:
    stream = sys.stdin.buffer
    number = 0
    while header := stream.read(HEADER.size):
        # Android screenrecord --output-format=frames uses length, width, height,
        # byte stride and HAL_PIXEL_FORMAT_RGB_888, followed by packed RGB.
        if len(header) != HEADER.size or HEADER.unpack(header) != (PAYLOAD + 16, WIDTH, HEIGHT, WIDTH * 3, 3):
            raise SystemExit("Unexpected screenrecord frame header")
        pixels = stream.read(PAYLOAD)
        if len(pixels) != PAYLOAD:
            raise SystemExit("Incomplete screenrecord frame")
        received = time.monotonic_ns()
        red, green, blue = (
            int.from_bytes(pixels[offset::3].translate(mask), "little")
            for offset, mask in enumerate(MASKS)
        )
        number += 1
        print(number, received, (red & green & blue).bit_count(), flush=True)
    if not number:
        raise SystemExit("No screenrecord frames received")


if __name__ == "__main__":
    main()

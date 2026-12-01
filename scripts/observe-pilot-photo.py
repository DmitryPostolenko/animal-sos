#!/usr/bin/env python3
"""Measure a foreground photo on an English Android pilot emulator using ADB."""
import argparse
from pathlib import Path
import subprocess
import time
from uuid import UUID
from xml.etree import ElementTree

PACKAGE = "dev.animalsos.spike"
IMAGE = "Opened case photo"


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("serial")
    parser.add_argument("case_id", type=UUID)
    parser.add_argument("photo_id", type=UUID)
    parser.add_argument("signal_dir", type=Path, help="Host directory for this rehearsal")
    args = parser.parse_args()
    signal = args.signal_dir / f"{args.photo_id}.blocked"
    if not signal.parent.is_dir() or signal.exists():
        parser.error("Use a fresh signal directory without a previous confirmation")

    def adb(*command: str) -> bytes:
        return subprocess.check_output(["adb", "-s", args.serial, *command], timeout=15)

    def labels() -> set[str]:
        data = adb("exec-out", "uiautomator", "dump", "/dev/tty")
        start, end = data.find(b"<?xml"), data.find(b"</hierarchy>")
        if start < 0 or end < start:
            raise RuntimeError("ADB did not return an accessibility hierarchy")
        tree = ElementTree.fromstring(data[start:end + len(b"</hierarchy>")])
        nodes = [n for n in tree.iter("node") if n.get("package") == PACKAGE]
        if not nodes:
            raise RuntimeError("The pilot app left the foreground")
        return {n.get(key, "") for n in nodes for key in ("text", "content-desc")}

    assignment = {f"Case ID {args.case_id}", "Assigned to you"}
    process = adb("shell", "pidof", PACKAGE).strip()
    if not process or not (assignment | {IMAGE}).issubset(labels()):
        raise RuntimeError("Keep the case ID, assignment heading and open photo in view")
    print(f"PILOT_VIEWER_OPEN={args.photo_id}", flush=True)
    deadline = time.monotonic() + 45
    while not signal.exists():
        if time.monotonic() >= deadline:
            raise RuntimeError("The dashboard block was not confirmed in time")
        time.sleep(0.05)
    confirmed = time.monotonic()
    last_visible = None
    first_absent = None
    while True:
        # The device captures the tree between the start and end of this ADB call.
        start = time.monotonic() - confirmed
        screen = labels()
        end = time.monotonic() - confirmed
        if not assignment.issubset(screen):
            raise RuntimeError("The original active assignment is no longer visible")
        if IMAGE in screen:
            if first_absent is not None:
                raise RuntimeError("The photo reappeared on the same screen")
            last_visible = start
        elif first_absent is None:
            first_absent = end
        if end >= 65:
            break
    if process != adb("shell", "pidof", PACKAGE).strip():
        raise RuntimeError("The app process changed during the observation")
    if first_absent is None:
        raise RuntimeError("Every sample still showed the image")
    if screen.intersection({"Close photo", "Open photo", "I understand. Open photo"}):
        raise RuntimeError("A photo control was still visible at the end of the observation")

    if last_visible is None:
        print("The first post-confirmation sample already showed no image.")
    else:
        print(f"Last visible sample started at {last_visible:.2f} s")
    print(f"First absent sample ended at {first_absent:.2f} s")


if __name__ == "__main__":
    main()

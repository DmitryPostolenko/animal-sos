#!/usr/bin/env python3
"""Measure a foreground photo on an English Android pilot emulator using ADB."""
import argparse
from pathlib import Path
import re
import subprocess
import time
from uuid import UUID
from xml.etree import ElementTree

PACKAGE = "dev.animalsos.spike"
IMAGE = "Opened case photo"


def visible_labels(tree: ElementTree.Element) -> set[str]:
    window = tree.find("node")
    if window is None or window.get("package") != PACKAGE:
        raise RuntimeError("The pilot app left the foreground")
    labels = set()

    def visit(node, clip=None):
        if node.get("visible-to-user") == "false":
            return
        bounds = re.fullmatch(r"\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]", node.get("bounds", ""))
        if bounds is None:
            raise RuntimeError("Missing accessibility bounds")
        left, top, right, bottom = map(int, bounds.groups())
        if clip is not None:
            left, top = max(left, clip[0]), max(top, clip[1])
            right, bottom = min(right, clip[2]), min(bottom, clip[3])
        if left >= right or top >= bottom:
            return
        if node.get("package") == PACKAGE:
            labels.update((node.get("text", ""), node.get("content-desc", "")))
        for child in node.findall("node"):
            visit(child, (left, top, right, bottom))

    visit(window)
    return labels


def verify_only_photo(project: str, case_id: UUID, photo_id: UUID, state: str) -> None:
    compose = Path(__file__).resolve().parents[1] / "infra/compose.dev.yaml"
    result = subprocess.check_output(
        ["docker", "compose", "-p", project, "-f", str(compose), "exec", "-T", "postgres",
         "psql", "-XqAt", "-U", "animalsos", "-d", "animalsos", "-v", "ON_ERROR_STOP=1",
         "-v", f"case_id={case_id}", "-v", f"photo_id={photo_id}", "-v", f"state={state}"],
        input="""SELECT count(*) = 1 AND count(*) FILTER (
                     WHERE id = :'photo_id'::uuid AND moderation_state = :'state'
                 ) = 1
                 FROM public.case_media WHERE case_id = :'case_id'::uuid;
""",
        text=True,
        timeout=15,
    )
    if result.strip() != "t":
        raise RuntimeError(f"The case must contain only the requested photo in state {state}")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--project", required=True, help="Local Docker Compose rehearsal project")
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
        return visible_labels(tree)

    verify_only_photo(args.project, args.case_id, args.photo_id, "allowed_restricted")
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
    verify_only_photo(args.project, args.case_id, args.photo_id, "blocked")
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
        elif last_visible is None:
            raise RuntimeError("Image absent in the first confirmed sample; removal timing is inconclusive")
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

    verify_only_photo(args.project, args.case_id, args.photo_id, "blocked")
    print(f"Last visible sample started at {last_visible:.2f} s")
    print(f"First absent sample ended at {first_absent:.2f} s")


if __name__ == "__main__":
    main()

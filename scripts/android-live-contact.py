#!/usr/bin/env python3
"""Check assignment contact changes on two disposable emulators with the local Docker API."""

import argparse
import asyncio
import re
from uuid import UUID


TEST = "dev.animalsos.spike.PilotCaseJourneyTest#checksContactConsentOnAnOpenAssignment"
RUNNER = "dev.animalsos.spike.test/androidx.test.runner.AndroidJUnitRunner"


async def instrument(device, role, case, replacement, on_signal):
    extra = ["-e", "pilotCaseId", case] if case else []
    if replacement:
        extra += ["-e", "pilotContactReplacement", "true"]
    proc = await asyncio.create_subprocess_exec(
        "adb", "-s", device, "shell", "am", "instrument", "-w", "-r", "-e", "class", TEST,
        "-e", "pilotLiveContactRole", role, *extra, RUNNER, stdout=asyncio.subprocess.PIPE,
    )
    passed = False
    try:
        # The raw test runner output can include private UI text. Only relay fixed phases.
        async for raw in proc.stdout:
            line = raw.decode(errors="replace").strip()
            match = re.fullmatch(r"PILOT_CONTACT_([A-Z]+)=(.+)", line)
            if match:
                await on_signal(role, match[1], str(UUID(match[2])))
            if line.startswith("INSTRUMENTATION_STATUS_CODE:"):
                passed = line == "INSTRUMENTATION_STATUS_CODE: 0"
        if await proc.wait() or not passed:
            raise RuntimeError(f"{role} did not finish with a passing instrumentation status")
        print(f"{role} passed", flush=True)
    finally:
        if proc.returncode is None:
            proc.kill()
            await proc.wait()


async def journey(reporter, volunteer, replacement):
    stages = [("reporter", "PUBLISHED"), ("volunteer", "CLAIMED"), ("volunteer", "VISIBLE")]
    if replacement:
        stages += [("reporter", "EDITING"), ("volunteer", "REPLACED")]
    published = asyncio.get_running_loop().create_future()

    async def signal(role, stage, case):
        if not stages or stages.pop(0) != (role, stage):
            raise RuntimeError("Unexpected contact phase")
        if stage == "PUBLISHED":
            published.set_result(case)
        else:
            if case != published.result():
                raise RuntimeError("The two clients opened different cases")
            receipt = f"/sdcard/Android/data/dev.animalsos.spike/files/contact-{stage.lower()}-{case}"
            peer = volunteer if role == "reporter" else reporter
            ack = await asyncio.create_subprocess_exec("adb", "-s", peer, "shell", "touch", receipt)
            if await ack.wait():
                raise RuntimeError("Could not deliver the contact receipt")
        print(stage, flush=True)

    async def watch():
        await instrument(volunteer, "volunteer", await published, replacement, signal)

    await asyncio.gather(instrument(reporter, "reporter", None, replacement, signal), watch())
    if stages:
        raise RuntimeError("Incomplete contact sequence")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("reporter")
    parser.add_argument("volunteer")
    parser.add_argument("--replacement", action="store_true", help="Release and claim as a second volunteer")
    args = parser.parse_args()
    devices = (args.reporter, args.volunteer)
    if devices[0] == devices[1] or not all(re.fullmatch(r"emulator-[0-9]+", d) for d in devices):
        parser.error("Specify two different emulator serials")
    asyncio.run(asyncio.wait_for(journey(*devices, args.replacement), timeout=360))

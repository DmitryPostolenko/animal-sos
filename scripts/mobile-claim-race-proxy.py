"""Release two Android claims for the same pilot fixture to the upstream API together."""

import http.server
import json
import threading
from pathlib import Path

from probe import ProbeProxy  # Mounted by compose.pilot-journey.yaml.

SIGNALS = Path("/signals")
claims = threading.Barrier(2, timeout=10)
slots = threading.BoundedSemaphore(2)


class ClaimRaceProbe(ProbeProxy):
    def forward_body(self, body):
        self.slot = None
        case = SIGNALS / "case-id"
        if self.command == "POST" and case.is_file() and self.path == f"/api/v1/cases/{case.read_text().strip()}/claim":
            # Only the first pair of requests participates in this one-shot rehearsal.
            if slots.acquire(blocking=False):
                try:
                    self.slot = claims.wait()
                except threading.BrokenBarrierError:
                    (SIGNALS / "claim-timeout").touch()
                    self.reply(503, [], b"")
                    return
            else:
                (SIGNALS / "extra-claim").touch()
        super().forward_body(body)

    def truncate_receipt(self, status, body, payload):
        if self.slot is not None:
            version = self.headers.get("If-Match")
            result = f"{status} " + ("version-1" if version == '"1"' else "unexpected-version")
            (SIGNALS / f"claim-{self.slot}").write_text(result + "\n")
            if status == 409:
                try:
                    code = json.loads(payload)["error"]["code"]
                except (ValueError, KeyError, TypeError):
                    code = None
                recorded = code if code in ("CASE_ALREADY_ASSIGNED", "VERSION_CONFLICT") else "unexpected"
                (SIGNALS / "conflict-code").write_text(recorded + "\n")
        return False


if __name__ == "__main__":
    http.server.ThreadingHTTPServer(("0.0.0.0", 8080), ClaimRaceProbe).serve_forever()

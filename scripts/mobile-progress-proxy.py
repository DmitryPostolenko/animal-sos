"""Exercise a lost progress receipt and two overlapping staff operations in the local pilot."""

import http.server
import json
from pathlib import Path
import threading
import time

from probe import ProbeProxy  # Mounted by compose.pilot-journey.yaml.

SIGNALS = Path("/signals")
receipt_lock = threading.Lock()
departed_receipt = None


class ProgressProbe(ProbeProxy):
    def forward_body(self, body):
        self.milestone = None
        self.phase = None
        case_file = SIGNALS / "case-id"
        if self.command == "POST" and case_file.is_file():
            case_id = case_file.read_text().strip()
            if self.path == f"/api/v1/cases/{case_id}/progress":
                try:
                    event = json.loads(body)
                except (ValueError, UnicodeError):
                    event = None
                if isinstance(event, dict):
                    self.milestone = event.get("event")

        if self.milestone == "arrived":
            for phase in ("conflict", "replacement"):
                release = SIGNALS / f"release-{phase}"
                if not release.exists():
                    self.phase = phase
                    (SIGNALS / f"held-{phase}").touch()
                    end = time.monotonic() + 12
                    while not release.exists():
                        if time.monotonic() >= end:
                            (SIGNALS / f"timeout-{phase}").touch()
                            self.reply(503, [], b"")
                            return
                        time.sleep(0.02)
                    break
        super().forward_body(body)

    def truncate_receipt(self, status, body, payload):
        global departed_receipt
        if self.milestone == "departed" and status == 200:
            receipt = (self.headers.get("Idempotency-Key"), self.headers.get("If-Match"), body)
            with receipt_lock:
                if departed_receipt is None:
                    departed_receipt = receipt
                    (SIGNALS / "departed-committed").touch()
                    return True
                if all(receipt) and receipt == departed_receipt:
                    (SIGNALS / "departed-replayed").touch()
        if self.phase:
            code = ""
            if status in (403, 404, 409):
                try:
                    error = json.loads(payload)["error"]["code"]
                except (KeyError, TypeError, ValueError, UnicodeError):
                    error = None
                if error in ("VERSION_CONFLICT", "ACCESS_DENIED", "NOT_FOUND"):
                    code = " " + error
            (SIGNALS / f"result-{self.phase}").write_text(f"{status}{code}\n")
        return False


if __name__ == "__main__":
    http.server.ThreadingHTTPServer(("0.0.0.0", 8080), ProgressProbe).serve_forever()

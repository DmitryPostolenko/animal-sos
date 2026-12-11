"""Exercise AC-06 on one explicitly named publication in the local pilot."""

import hashlib
import http.server
import json
from pathlib import Path
import threading

from probe import ProbeProxy  # Mounted by compose.pilot-journey.yaml.

DESCRIPTION = "DEMO AC-06 publication conflict"
CHANGED_DESCRIPTION = "DEMO AC-06 changed description"
SIGNALS = Path("/signals")
lock = threading.Lock()
committed = None
original_id = None
next_attempt = "initial"


class PublicationConflictProbe(ProbeProxy):
    def forward_body(self, body):
        global next_attempt
        self.phase = None
        if self.command != "POST" or self.path != "/api/v1/cases":
            return super().forward_body(body)

        try:
            command = json.loads(body)
        except (UnicodeError, ValueError):
            return super().forward_body(body)
        key = self.headers.get("Idempotency-Key")
        if not isinstance(command, dict) or command.get("description") != DESCRIPTION or not key:
            return super().forward_body(body)

        # Compare the key and entire client command without keeping either in the fixture.
        canonical = json.dumps(command, sort_keys=True, separators=(",", ":")).encode()
        self.identity = (hashlib.sha256(key.encode()).digest(), hashlib.sha256(canonical).digest())
        with lock:
            if next_attempt == "initial":
                self.phase = "initial"
            elif next_attempt == "retry" and self.identity == committed:
                next_attempt = "pending"
                self.phase = "retry"
                command["description"] = CHANGED_DESCRIPTION
                body = json.dumps(command).encode()
            elif next_attempt == "replay" and self.identity == committed:
                next_attempt = "done"
                self.phase = "replay"
            else:
                (SIGNALS / "unexpected-publication").touch()
            super().forward_body(body)

    def truncate_receipt(self, status, body, payload):
        global committed, next_attempt, original_id
        if self.phase == "initial" and status == 201:
            original_id = json.loads(payload)["id"]
            committed = self.identity
            next_attempt = "retry"
            (SIGNALS / "original-committed").touch()
            return True
        if self.phase == "retry":
            try:
                code = json.loads(payload)["error"]["code"]
            except (UnicodeError, ValueError, KeyError, TypeError):
                code = None
            if status == 409 and code == "IDEMPOTENCY_KEY_REUSED":
                (SIGNALS / "upstream-key-conflict").touch()
                next_attempt = "replay"
            else:
                (SIGNALS / "unexpected-publication").touch()
        if self.phase == "replay":
            if status == 201 and json.loads(payload).get("id") == original_id:
                (SIGNALS / "original-replayed").touch()
            else:
                (SIGNALS / "unexpected-publication").touch()
        return False


if __name__ == "__main__":
    http.server.ThreadingHTTPServer(("0.0.0.0", 8080), PublicationConflictProbe).serve_forever()

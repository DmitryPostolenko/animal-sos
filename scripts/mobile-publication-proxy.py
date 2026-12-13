"""Truncate selected committed receipts in the isolated mobile probes."""

import http.client
import http.server
import json
import os
import re
import socket
import threading

DEMO_PREFIX = "DEMO mobile publication "
PILOT_JOURNEY = os.environ.get("ANIMAL_SOS_PILOT_JOURNEY") == "1"
UPSTREAM = ("proxy", 8081) if PILOT_JOURNEY else ("api", 8080)
CASE_MESSAGES = re.compile(r"/api/v1/cases/[a-f0-9-]+/messages")
lost_receipts = set()
lock = threading.Lock()
HOP_HEADERS = {
    "connection", "content-length", "host", "keep-alive", "proxy-connection",
    "te", "trailer", "transfer-encoding", "upgrade",
}


class ProbeProxy(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *_):
        # The probe never logs paths, addresses, headers, or request bodies.
        pass

    def forward(self):
        if not PILOT_JOURNEY and self.command == "GET" and self.path == "/__publication_probe":
            self.reply(200, [], b"animal-sos-mobile-publication")
            return
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        self.forward_body(body)

    def forward_body(self, body):
        headers = {name: value for name, value in self.headers.items()
                   if name.lower() not in HOP_HEADERS}
        # Preserve the production proxy budgets when injecting lost receipts.
        completion = re.fullmatch(r"/api/v1/uploads/[^/]+/complete", self.path)
        upstream = http.client.HTTPConnection(*UPSTREAM, timeout=62 if completion else 25)
        try:
            upstream.request(self.command, self.path, body, headers)
            response = upstream.getresponse()
            payload = response.read()
            lose = self.truncate_receipt(response.status, body, payload)
            self.reply(response.status, response.getheaders(), payload, lose)
        except (BrokenPipeError, ConnectionResetError):
            pass
        finally:
            upstream.close()

    def truncate_receipt(self, status, body, payload):
        return status == 201 and self.should_lose(body)

    def should_lose(self, body):
        if self.command != "POST":
            return False
        try:
            data = json.loads(body)
        except (UnicodeError, ValueError):
            return False
        if not isinstance(data, dict):
            return False
        if self.path == "/api/v1/cases":
            key = self.headers.get("Idempotency-Key")
            text, prefix = data.get("description"), DEMO_PREFIX
        elif PILOT_JOURNEY and CASE_MESSAGES.fullmatch(self.path):
            key = data.get("client_message_id")
            text, prefix = data.get("plain_text"), "DEMO mobile chat "
        else:
            return False
        receipt = (self.path, key)
        if not isinstance(key, str) or not key or not isinstance(text, str) or not text.startswith(prefix):
            return False
        with lock:
            if receipt in lost_receipts:
                return False
            lost_receipts.add(receipt)
            return True

    def reply(self, status, headers, body, lose=False):
        self.send_response(status)
        for name, value in headers:
            if name.lower() not in HOP_HEADERS:
                self.send_header(name, value)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Connection", "close")
        self.end_headers()
        self.close_connection = True
        self.wfile.write(body[:1] if lose else body)
        self.wfile.flush()
        if lose:
            self.connection.shutdown(socket.SHUT_WR)

    do_GET = do_POST = do_PATCH = forward


if __name__ == "__main__":
    http.server.ThreadingHTTPServer(("0.0.0.0", 8080), ProbeProxy).serve_forever()

"""Forward the isolated mobile probe API and truncate its first create receipt."""

import http.client
import http.server
import json
import socket
import threading

DEMO_PREFIX = "DEMO mobile publication "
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
        if self.command == "GET" and self.path == "/__publication_probe":
            self.reply(200, [], b"animal-sos-mobile-publication")
            return
        body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        headers = {name: value for name, value in self.headers.items()
                   if name.lower() not in HOP_HEADERS}
        upstream = http.client.HTTPConnection("api", 8080, timeout=20)
        try:
            upstream.request(self.command, self.path, body, headers)
            response = upstream.getresponse()
            payload = response.read()
            lose = response.status == 201 and self.should_lose(body)
            self.reply(response.status, response.getheaders(), payload, lose)
        except (BrokenPipeError, ConnectionResetError):
            pass
        finally:
            upstream.close()

    def should_lose(self, body):
        if self.command != "POST" or self.path != "/api/v1/cases":
            return False
        try:
            description = json.loads(body).get("description")
        except (UnicodeError, ValueError, AttributeError):
            return False
        key = self.headers.get("Idempotency-Key")
        if not key or not isinstance(description, str) or not description.startswith(DEMO_PREFIX):
            return False
        with lock:
            if key in lost_receipts:
                return False
            lost_receipts.add(key)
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

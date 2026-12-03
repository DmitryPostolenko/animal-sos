"""Disposable TLS receiver for the Android gallery upload retry rehearsal."""

from http.server import BaseHTTPRequestHandler, HTTPServer
import ssl


class InterruptedUpload(BaseHTTPRequestHandler):
    def log_message(self, *args):
        # A request line would include the signed URL.
        pass

    def do_PUT(self):
        size = self.headers.get("Content-Length", "")
        if not (self.path.startswith("/upload/") and self.headers.get("Content-Type") == "image/jpeg"
                and len(size) <= 8 and size.isascii() and size.isdecimal() and 1 < int(size) <= 10 * 1024 * 1024):
            self.send_error(400)
            return
        if self.rfile.read(1):
            print("Interrupted a synthetic JPEG upload after reading its first byte.", flush=True)
        self.close_connection = True


if __name__ == "__main__":
    tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    tls.load_cert_chain("/run/media-tls/server.pem", "/run/media-tls/server-key.pem")
    with HTTPServer(("0.0.0.0", 8443), InterruptedUpload) as server:
        server.socket = tls.wrap_socket(server.socket, server_side=True)
        server.serve_forever()

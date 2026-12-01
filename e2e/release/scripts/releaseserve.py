# ruff: noqa: INP001  # standalone script run by path in the e2e image, not a package
"""Serve a directory over HTTPS in the layout of GitHub's release downloads, for the release
suite's install script: /releases/download/<tag>/<file> is <root>/releases/download/<tag>/<file>,
/releases/latest redirects (302) to /releases/tag/<latest-tag>, and /releases/tag/<tag> answers
200 for a tag that has downloads, as github.com does. Anything else is 404. Every request appends
"<METHOD> <path>" to /run/gitserve/releases.log (a tmpfs the runner mounts), so a case asserts
that a step made no request by comparing the file's line count before and after it.

usage: releaseserve.py <root> <port> <cert> <key> <latest-tag>"""
import functools
import http.server
import ssl
import sys
import threading
from pathlib import Path

ARGC = 6  # releaseserve.py <root> <port> <cert> <key> <latest-tag>
USAGE = "usage: releaseserve.py <root> <port> <cert> <key> <latest-tag>"

if len(sys.argv) != ARGC:
    sys.exit(USAGE)
ROOT = Path(sys.argv[1])
PORT = int(sys.argv[2])
LATEST = sys.argv[5]
LOG = Path("/run/gitserve/releases.log")
LOG_LOCK = threading.Lock()
DOWNLOAD = "/releases/download/"
TAG = "/releases/tag/"


class Handler(http.server.SimpleHTTPRequestHandler):
    def do_GET(self):  # noqa: N802  # http.server dispatches to do_<METHOD> by name
        path = self.path.partition("?")[0]
        with LOG_LOCK, LOG.open("a", encoding="utf-8") as log:
            log.write(f"{self.command} {path}\n")
        if path == "/releases/latest":
            self.send_response(302)
            self.send_header("Location", TAG + LATEST)
            self.send_header("Content-Length", "0")
            self.end_headers()
        elif path.startswith(TAG):
            tag = path.removeprefix(TAG)
            known = tag not in ("", ".", "..") and "/" not in tag
            if known and (ROOT / "releases" / "download" / tag).is_dir():
                body = f"{tag}\n".encode()
                self.send_response(200)
                self.send_header("Content-Type", "text/plain")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)
            else:
                self.send_error(404)
        elif path.startswith(DOWNLOAD) and not path.endswith("/"):
            super().do_GET()  # translate_path keeps the request inside ROOT
        else:
            self.send_error(404)

    def log_message(self, *args):
        pass


server = http.server.ThreadingHTTPServer(
    ("127.0.0.1", PORT), functools.partial(Handler, directory=str(ROOT))
)
# DevSkim DS440072: PROTOCOL_TLS_SERVER negotiates the highest version both ends
# support (Python 3.10+ floors it at TLS 1.2); it pins no old protocol.
context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)  # DevSkim: ignore DS440072
context.load_cert_chain(sys.argv[3], sys.argv[4])
server.socket = context.wrap_socket(server.socket, server_side=True)
server.serve_forever()

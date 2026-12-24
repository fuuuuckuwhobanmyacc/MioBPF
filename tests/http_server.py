#!/usr/bin/env python3
"""Tiny fixture server for mihomoctl integration tests."""
import http.server
import os
import sys
from urllib.parse import urlparse, parse_qs

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(HERE)
DEFAULTS = os.path.join(REPO, "module", "defaults")
IT = os.path.join(REPO, "build", "it")
flip = {"n": 0}
flaky = {"n": 0}

SUB_V1 = """proxies:
  - name: "节点A"
    type: ss
    server: 1.2.3.4
    port: 443
    cipher: aes-128-gcm
    password: "pw-a"
  - name: "节点B"
    type: ss
    server: 1.2.3.5
    port: 443
    cipher: aes-128-gcm
    password: "pw-b"
  - name: "节点C"
    type: vmess
    server: example.com
    port: 443
    uuid: 11111111-1111-1111-1111-111111111111
    alterId: 0
    cipher: auto
"""

SUB_V2 = """proxies:
  - name: "节点B"
    type: ss
    server: 1.2.3.5
    port: 443
    cipher: aes-128-gcm
    password: "pw-b"
  - name: "节点C"
    type: vmess
    server: example.com
    port: 443
    uuid: 11111111-1111-1111-1111-111111111111
    alterId: 0
    cipher: auto
"""


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def _send(self, code, body, ctype="text/plain; charset=utf-8", headers=None):
        if isinstance(body, str):
            body = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        u = urlparse(self.path)
        path = u.path
        q = parse_qs(u.query)
        if path == "/sub.yaml":
            if self.headers.get("X-Test") != "tok-value":
                self._send(403, "missing X-Test header")
                return
            ver = 1
            if q.get("v") == ["flip"]:
                flip["n"] += 1
                ver = 1 if flip["n"] == 1 else 2
            body = SUB_V1 if ver == 1 else SUB_V2
            self._send(200, body, "text/yaml; charset=utf-8", {
                "Subscription-Userinfo": "upload=1024; download=2048; total=1073741824; expire=4102444800",
            })
            return
        if path == "/flaky.yaml":
            flaky["n"] += 1
            if flaky["n"] == 1:
                self._send(200, SUB_V1, "text/yaml; charset=utf-8")
            else:
                self._send(200, "<html><body>gateway error</body></html>", "text/html")
            return
        if path == "/bad.html":
            self._send(200, "<html><body>error page</body></html>", "text/html")
            return
        if path == "/empty.yaml":
            self._send(200, "proxies: []\n", "text/yaml")
            return
        if path == "/rules/cn_ip.mrs":
            self._binary(os.path.join(DEFAULTS, "cn_ip.mrs"))
            return
        if path == "/rules/valid-copy.mrs":
            self._binary(os.path.join(DEFAULTS, "cn_ip.mrs"))
            return
        if path == "/rules/cn_domain.mrs":
            self._binary(os.path.join(DEFAULTS, "cn_domain.mrs"))
            return
        if path.startswith("/rules/rec/"):
            # Runtime fixtures written into build/it by the integration script
            # (e.g. recompressed .mrs files). Local file:// rule sources are
            # allowlisted to user storage dirs (#011), so runtime fixtures are
            # served over HTTP instead. Basename-sanitized, .mrs only.
            name = os.path.basename(path)
            full = os.path.join(IT, name)
            if name.endswith(".mrs") and os.path.isfile(full):
                self._binary(full)
            else:
                self._send(404, "not found")
            return
        if path == "/rules/bad.mrs":
            self._send(200, "<html>bad rule</html>", "text/html")
            return
        self._send(404, "not found")

    def _binary(self, path):
        with open(path, "rb") as f:
            data = f.read()
        self._send(200, data, "application/octet-stream")


if __name__ == "__main__":
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 18765
    http.server.HTTPServer.allow_reuse_address = True
    with http.server.ThreadingHTTPServer(("127.0.0.1", port), Handler) as srv:
        print(f"READY {port}", flush=True)
        srv.serve_forever()

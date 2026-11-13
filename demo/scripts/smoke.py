#!/usr/bin/env python3
"""Exercise the packaged binary or Docker Compose service with temporary credentials."""
import argparse
import http.cookiejar
import json
import os
from pathlib import Path
import re
import secrets
import signal
import socket
import subprocess
import tempfile
import time
import urllib.error
import urllib.request


def available_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def wait_for(condition, timeout=10):
    deadline = time.monotonic() + timeout
    while True:
        try:
            result = condition()
            if result:
                return result
        except (OSError, urllib.error.URLError):
            pass
        if time.monotonic() >= deadline:
            raise AssertionError("condition deadline exceeded")
        time.sleep(0.05)


def check_shutdown(logs, password):
    assert password not in logs, "credential appeared in server logs"
    rows = [json.loads(line) for line in logs.splitlines() if line.startswith("{")]
    shutdown = next(row for row in rows if row.get("msg") == "shutdown complete")
    assert all(shutdown[key] == 0 for key in ("requests", "subscriptions", "clusterRequests", "scenarioTasks"))


class Instance:
    def __init__(self, args, password):
        self.args = args
        self.password = password
        self.process = None
        self.logs = None

    def start(self):
        port = available_port()
        self.origin = f"http://127.0.0.1:{port}"
        env = {
            **os.environ, "PORT": str(port), "ADMIN_PASSWORD": self.password,
            "ALLOW_INSECURE_HTTP": "true", "PUBLIC_ORIGIN": self.origin,
            "SESSION_SAME_SITE": "strict",
            "TRUSTED_PROXY_CIDRS": "", "STATIC_DIR": str(Path(self.args.static_dir).resolve()),
        }
        self.logs = tempfile.TemporaryFile()
        self.process = subprocess.Popen([str(Path(self.args.binary).resolve())],
                                        env=env, stdout=self.logs, stderr=self.logs)
        wait_for(lambda: self.anonymous("/healthz")[0] == 200)

    def anonymous(self, path):
        try:
            with urllib.request.urlopen(self.origin + path, timeout=6) as response:
                return response.status, response.read(), response.headers
        except urllib.error.HTTPError as error:
            with error:
                return error.code, error.read(), error.headers

    def stop(self):
        started = time.monotonic()
        self.process.send_signal(signal.SIGTERM)
        assert self.process.wait(timeout=10) == 0, "binary did not exit cleanly"
        self.logs.seek(0)
        logs = self.logs.read().decode()
        assert time.monotonic() - started < 10, "SIGTERM deadline exceeded"
        check_shutdown(logs, self.password)

    def close(self):
        if self.process and self.process.poll() is None:
            self.process.kill()
            self.process.wait()
        if self.logs:
            self.logs.close()


class ComposeInstance(Instance):
    def __init__(self, args, password):
        super().__init__(args, password)
        self.project = "raftscope-smoke-" + secrets.token_hex(6)
        self.compose_file = Path(__file__).resolve().parents[1] / "docker-compose.yml"
        self.env = None

    def compose(self, *arguments):
        return subprocess.run(
            ["docker", "compose", "-f", str(self.compose_file), "-p", self.project, *arguments],
            env=self.env, check=True, capture_output=True, text=True,
        ).stdout

    def start(self):
        port = available_port()
        self.origin = f"http://127.0.0.1:{port}"
        self.env = {
            **os.environ, "DEMO_PORT": str(port), "DEMO_BIND_ADDRESS": "127.0.0.1",
            "ADMIN_PASSWORD": self.password, "PUBLIC_ORIGIN": self.origin,
            "ALLOW_INSECURE_HTTP": "true", "SESSION_SAME_SITE": "strict",
            "TRUSTED_PROXY_CIDRS": "",
        }
        self.compose("up", "--no-build", "--wait", "--wait-timeout", "45")
        assert self.anonymous("/healthz")[0] == 200

    def stop(self):
        started = time.monotonic()
        self.compose("stop", "demo")
        assert time.monotonic() - started < 15, "container SIGTERM deadline exceeded"
        container = self.compose("ps", "--all", "--quiet", "demo").strip()
        exit_code = subprocess.check_output(
            ["docker", "inspect", "--format", "{{.State.ExitCode}}", container], text=True,
        ).strip()
        assert exit_code == "0", "container did not exit cleanly"
        check_shutdown(self.compose("logs", "--no-color", "--no-log-prefix", "demo"), self.password)

    def close(self):
        if self.env is not None:
            self.compose("down", "--remove-orphans")
            self.env = None


def smoke(args):
    instance_type = ComposeInstance if args.compose else Instance
    instance = instance_type(args, secrets.token_urlsafe(32))
    jar = http.cookiejar.CookieJar()
    browser = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

    def api(method, path, data=None):
        body = None if data is None else json.dumps(data).encode()
        req = urllib.request.Request(instance.origin + path, data=body, method=method,
                                     headers={"Origin": instance.origin, "Content-Type": "application/json"})
        try:
            response = browser.open(req, timeout=6)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            return response.status, json.load(response)

    try:
        instance.start()
        status, index, _ = instance.anonymous("/")
        assert status == 200 and b'<div id="root">' in index
        assert instance.anonymous("/about")[:2] == (200, index)
        asset = re.search(rb'src="(/assets/[^\"]+\.js)"', index)
        assert asset and instance.anonymous(asset[1].decode())[0] == 200
        for path in ("/assets/missing.js", "/assets/missing", "/api/unknown", "/api", "/healthz/unknown"):
            status, body, _ = instance.anonymous(path)
            assert status == 404 and body != index, f"unexpected SPA fallback: {path}"
        assert api("GET", "/api/kv?key=smoke")[0] == 401
        assert api("POST", "/api/auth/login", {"password": instance.password})[0] == 200
        cookie = next(iter(jar))
        assert cookie.has_nonstandard_attr("HttpOnly") and cookie.get_nonstandard_attr("SameSite") == "Strict"
        assert api("PUT", "/api/kv", {"key": "smoke", "value": "works", "version": "0"})[0] == 200
        status, result = api("GET", "/api/kv?key=smoke")
        assert status == 200 and result["value"] == "works" and result["version"] == "1"
        old_id = result["clusterId"]
        streams = []
        try:
            for _ in range(20):
                stream = urllib.request.urlopen(instance.origin + "/api/events", timeout=6)
                streams.append(stream)
                assert stream.headers.get_content_type() == "text/event-stream"
                assert stream.readline() == b"event: state\n"
                initial = json.loads(stream.readline().removeprefix(b"data: "))
                assert initial["clusterId"] == old_id and [node["id"] for node in initial["nodes"]] == list(range(5))
            assert instance.anonymous("/api/events")[0] == 429
            for node in initial["nodes"]:
                assert api("POST", f"/api/nodes/{node['id']}/stop")[0] == 200
            assert instance.anonymous("/healthz")[0] == 200
            instance.stop()  # Leave actual SSE sockets open while delivering SIGTERM.
        finally:
            for stream in streams:
                stream.close()
        instance.close()
        instance.start()
        state = json.loads(instance.anonymous("/api/state")[1])
        assert state["clusterId"] != old_id and not state["recentOperations"]
        assert all(not node["kv"] for node in state["nodes"])
        assert api("GET", "/api/kv?key=smoke")[0] == 401  # Old Cookie survived only in this client.
        instance.stop()
        print("PASS: pages/assets, auth/KV, 20 SSE, no-majority health, SIGTERM, fresh restart")
    finally:
        instance.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    target = parser.add_mutually_exclusive_group(required=True)
    target.add_argument("--binary")
    target.add_argument("--compose", action="store_true", help="test the prebuilt raftscope-demo:local image")
    parser.add_argument("--static-dir", default="build/web")
    smoke(parser.parse_args())

#!/usr/bin/env python3
"""Run Go and Vite together and retire both process groups on exit."""
import os
from pathlib import Path
import signal
import subprocess
import threading


def main():
    root = Path(__file__).resolve().parent.parent
    port = int(os.environ.get("PORT", "8080"))
    web_port = int(os.environ.get("WEB_PORT", "5173"))
    if not 1 <= port <= 65535 or not 1 <= web_port <= 65535 or port == web_port:
        raise ValueError("PORT and WEB_PORT must be different ports in 1..65535")
    binary = root / "build/dev-demo"
    binary.parent.mkdir(exist_ok=True)
    subprocess.run(["go", "build", "-o", str(binary), "./cmd/demo"],
                   cwd=root / "backend", check=True)
    stopping = threading.Event()
    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, lambda *_: stopping.set())
    backend_env = {
        **os.environ, "PORT": str(port), "STATIC_DIR": "",
        "ALLOW_INSECURE_HTTP": "true",
        "PUBLIC_ORIGIN": f"http://localhost:{web_port}",
        "TRUSTED_PROXY_CIDRS": "",
    }
    frontend_env = {**os.environ, "DEMO_API_TARGET": f"http://127.0.0.1:{port}"}
    children = []
    try:
        children.append(subprocess.Popen([str(binary)], cwd=root / "backend", env=backend_env,
                                         start_new_session=True))
        children.append(subprocess.Popen(
            ["pnpm", "dev", "--host", "127.0.0.1", "--port", str(web_port), "--strictPort"],
            cwd=root / "frontend", env=frontend_env, start_new_session=True))
        print(f"Console: http://localhost:{web_port} (Ctrl-C stops both servers)", flush=True)
        while not stopping.wait(0.1):
            for child in children:
                if child.poll() is not None:
                    return child.returncode or 1
        return 0
    finally:
        for child in children:
            try:
                os.killpg(child.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
        for child in children:
            try:
                child.wait(timeout=10)
            except subprocess.TimeoutExpired:
                pass
            finally:
                # A package-manager parent can exit before its Vite child.
                try:
                    os.killpg(child.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                child.wait()


if __name__ == "__main__":
    raise SystemExit(main())

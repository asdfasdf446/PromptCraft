"""All mutation tests use a new private world on a random loopback port."""
import os
import secrets
import socket
import subprocess
import sys
import tempfile
import time
from pathlib import Path
from urllib.request import urlopen

ROOT = Path(__file__).resolve().parents[1]


class LocalServer:
    def __init__(self):
        self.tmp = tempfile.TemporaryDirectory(prefix="promptcraft-test-")
        self.folder = Path(self.tmp.name)
        self.env = dict(os.environ, JWT_SECRET=secrets.token_hex(32), SEED="42",
                        DB_PATH=str(self.folder / "test.db"), STATIC_DIR=str(ROOT / "frontend/dist"),
                        NO_PROXY="localhost,127.0.0.1", no_proxy="localhost,127.0.0.1")
        self.env.pop("PROMPTCRAFT_TOKEN", None)
        self.process = None

    def start(self):
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            address = "127.0.0.1:" + str(sock.getsockname()[1])
        self.url = "http://" + address
        self.env["SERVER_ADDR"] = address
        self.process = subprocess.Popen([ROOT / "build/promptcraft"], cwd=self.folder, env=self.env)
        for _ in range(100):
            if self.process.poll() is not None:
                raise RuntimeError("server exited")
            try:
                with urlopen(self.url + "/health/ready", timeout=1) as response:
                    if response.status == 200:
                        return self
            except OSError:
                time.sleep(0.05)
        self.stop()
        raise RuntimeError("readiness timeout")

    def stop(self):
        if self.process and self.process.poll() is None:
            self.process.terminate()
            if self.process.wait(timeout=10):
                raise RuntimeError("shutdown failed")

    def __enter__(self):
        return self.start()

    def __exit__(self, *_):
        self.stop()
        self.tmp.cleanup()


if __name__ == "__main__":
    with LocalServer() as server:
        subprocess.run([*sys.argv[1:], server.url], check=True, env=server.env, cwd=ROOT)

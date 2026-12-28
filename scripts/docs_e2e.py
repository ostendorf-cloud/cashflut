# SPDX-License-Identifier: Elastic-2.0
"""Run the browser suite against the docs image at the origin and below a path."""

import os
import socket
import subprocess
import sys
import time
import urllib.request
from uuid import uuid4

from image_run import engine_of

IMAGE = "localhost/cashflut-docs:check"


def build_command(engine: str) -> list[str]:
    return [engine, "build", "--file", "build/docs/Containerfile", "--tag", IMAGE, "."]


def free_port() -> int:
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return listener.getsockname()[1]


def run_command(engine: str, name: str, port: int, url: str) -> list[str]:
    return [
        engine,
        "run",
        "--detach",
        "--name",
        name,
        "--publish",
        f"127.0.0.1:{port}:8080",
        "--env",
        "STATIC_SERVER_LISTEN_ADDR=:8080",
        "--env",
        f"STATIC_SERVER_PUBLIC_URL={url}",
        "--env",
        "STATIC_SERVER_VAR_IMPRINT_URL=https://example.org/imprint",
        "--env",
        "STATIC_SERVER_VAR_PRIVACY_URL=https://example.org/privacy",
        IMAGE,
    ]


def wait_ready(url: str, timeout: float = 60) -> None:
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        try:
            with urllib.request.urlopen(url + "/", timeout=2) as response:
                if response.status == 200:
                    return
        except OSError:
            pass
        time.sleep(0.25)
    raise TimeoutError("The documentation site did not start")


def check_site(engine: str, path: str) -> None:
    port = free_port()
    url = f"http://127.0.0.1:{port}{path}"
    name = f"cashflut-docs-{uuid4().hex}"
    try:
        subprocess.run(run_command(engine, name, port, url), check=True)
        wait_ready(url)
        subprocess.run(
            ["pnpm", "--filter", "@cashflut/docs", "exec", "playwright", "test"],
            env={**os.environ, "DOCS_TEST_URL": url},
            check=True,
        )
    finally:
        subprocess.run([engine, "rm", "--force", name], check=False)


def main(compose: str) -> None:
    engine = engine_of(compose)
    subprocess.run(build_command(engine), check=True)
    for path in ("", "/help/docs"):
        check_site(engine, path)


if __name__ == "__main__":
    main(sys.argv[1])

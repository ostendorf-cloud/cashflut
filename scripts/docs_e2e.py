# SPDX-License-Identifier: Elastic-2.0
"""Run the browser suite against the docs image at the origin and below a path.

Usage:
    python scripts/docs_e2e.py "<compose command>"

The container engine is the first word of the Compose command.
"""

from __future__ import annotations

import argparse
import os
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request
from collections.abc import Callable, Mapping, Sequence
from typing import Protocol, TextIO
from uuid import uuid4

from image_run import engine_of

IMAGE = "localhost/cashflut-docs:check"
SITE_PATHS = ("", "/help/docs")
PLAYWRIGHT_COMMAND = ("pnpm", "--filter", "@cashflut/docs", "exec", "playwright", "test")

Requester = Callable[[str], int]
Clock = Callable[[], float]
Sleeper = Callable[[float], None]


class Runner(Protocol):
    def __call__(
        self,
        command: Sequence[str],
        *,
        env: Mapping[str, str] | None = None,
    ) -> int: ...


class DocsE2EError(RuntimeError):
    """An expected failure while running the docs image check."""


def build_command(engine: str) -> list[str]:
    """Return the container build command for the docs image."""
    return [engine, "build", "--file", "build/docs/Containerfile", "--tag", IMAGE, "."]


def free_port() -> int:
    """Return an available TCP port on the loopback interface."""
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        return int(listener.getsockname()[1])


def run_command(engine: str, name: str, port: int, url: str) -> list[str]:
    """Return the container run command for the docs image."""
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


def remove_command(engine: str, name: str) -> list[str]:
    """Return the container removal command."""
    return [engine, "rm", "--force", name]


def http_status(url: str) -> int:
    """Return the HTTP status code of a GET request to url."""
    try:
        with urllib.request.urlopen(url, timeout=2) as response:
            return int(response.status)
    except urllib.error.HTTPError as error:
        status = int(error.code)
        error.close()
        return status


def wait_ready(
    url: str,
    timeout: float = 60,
    request: Requester | None = None,
    clock: Clock | None = None,
    sleep: Sleeper | None = None,
) -> None:
    """Wait until url serves HTTP 200 or raise TimeoutError after timeout seconds."""
    fetch = http_status if request is None else request
    now = time.monotonic if clock is None else clock
    pause = time.sleep if sleep is None else sleep
    target = f"{url.rstrip('/')}/"
    deadline = now() + timeout
    while now() < deadline:
        try:
            if fetch(target) == 200:
                return
        except OSError:
            pass
        pause(0.25)
    raise TimeoutError(f"the documentation site did not start at {target}")


def run_process(
    command: Sequence[str],
    *,
    env: Mapping[str, str] | None = None,
) -> int:
    """Run command and return its exit code."""
    try:
        result = (
            subprocess.run(list(command), check=False)
            if env is None
            else subprocess.run(list(command), env=env, check=False)
        )
    except OSError as error:
        raise DocsE2EError(f"cannot run {command[0]}: {error}") from error
    return result.returncode


def run_checked(
    command: Sequence[str],
    *,
    env: Mapping[str, str] | None = None,
    runner: Runner | None = None,
) -> None:
    """Run command and raise DocsE2EError when it exits non-zero."""
    run = run_process if runner is None else runner
    code = run(command, env=env)
    if code != 0:
        raise DocsE2EError(f"command failed (exit {code}): {' '.join(command)}")


def check_site(
    engine: str,
    path: str,
    *,
    runner: Runner | None = None,
    port_picker: Callable[[], int] | None = None,
    name_factory: Callable[[], str] | None = None,
    request: Requester | None = None,
    clock: Clock | None = None,
    sleep: Sleeper | None = None,
    stderr: TextIO | None = None,
) -> None:
    """Start the docs image at path, wait until ready, run Playwright and remove it."""
    run = run_process if runner is None else runner
    pick_port = free_port if port_picker is None else port_picker
    port = pick_port()
    url = f"http://127.0.0.1:{port}{path}"
    name = f"cashflut-docs-{uuid4().hex}" if name_factory is None else name_factory()
    err = sys.stderr if stderr is None else stderr
    primary_error: BaseException | None = None
    try:
        run_checked(run_command(engine, name, port, url), runner=run)
        wait_ready(url, request=request, clock=clock, sleep=sleep)
        run_checked(
            PLAYWRIGHT_COMMAND,
            env={**os.environ, "DOCS_TEST_URL": url},
            runner=run,
        )
    except BaseException as error:
        primary_error = error
        raise
    finally:
        cleanup_error: DocsE2EError | None = None
        try:
            code = run(remove_command(engine, name), env=None)
            if code != 0:
                cleanup_error = DocsE2EError(f"failed to remove container {name} (exit {code})")
        except (DocsE2EError, OSError) as error:
            cleanup_error = DocsE2EError(f"failed to remove container {name}: {error}")
        if cleanup_error is not None:
            if primary_error is None:
                raise cleanup_error
            print(f"docs_e2e: {cleanup_error}", file=err)


def run_suite(
    engine: str,
    *,
    runner: Runner | None = None,
    port_picker: Callable[[], int] | None = None,
    name_factory: Callable[[], str] | None = None,
    request: Requester | None = None,
    clock: Clock | None = None,
    sleep: Sleeper | None = None,
    stderr: TextIO | None = None,
) -> None:
    """Build the docs image and test it at the origin and below a path."""
    run_checked(build_command(engine), runner=runner)
    for path in SITE_PATHS:
        check_site(
            engine,
            path,
            runner=runner,
            port_picker=port_picker,
            name_factory=name_factory,
            request=request,
            clock=clock,
            sleep=sleep,
            stderr=stderr,
        )


def parse_engine(argv: Sequence[str] | None = None) -> str:
    """Parse CLI arguments and return the container engine name."""
    parser = argparse.ArgumentParser(
        prog="docs_e2e.py",
        description="Run the browser suite against the docs image at the origin and below a path.",
    )
    parser.add_argument(
        "compose",
        help="Compose command whose first word is the container engine.",
    )
    arguments = parser.parse_args(None if argv is None else list(argv))
    compose: str = arguments.compose
    try:
        return engine_of(compose)
    except (IndexError, ValueError) as error:
        parser.error(f"invalid compose command: {error}")


def main(argv: Sequence[str] | None = None) -> int:
    """CLI entry point."""
    try:
        engine = parse_engine(argv)
    except SystemExit as error:
        return error.code if isinstance(error.code, int) else 2
    try:
        run_suite(engine)
    except (DocsE2EError, TimeoutError, OSError) as error:
        print(f"docs_e2e: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())

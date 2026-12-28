# SPDX-License-Identifier: Elastic-2.0
"""Command, readiness, cleanup and CLI checks without a container engine."""

from __future__ import annotations

import io
import subprocess
import sys
import unittest
from collections.abc import Mapping, Sequence
from contextlib import redirect_stderr
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import docs_e2e  # noqa: E402


class DocsImageTest(unittest.TestCase):
    def test_commands(self) -> None:
        self.assertTrue((ROOT / "build" / "docs" / "Containerfile").is_file())
        for engine in ("docker", "podman"):
            image = "localhost/cashflut-docs:check"
            self.assertEqual(
                docs_e2e.build_command(engine),
                [engine, "build", "--file", "build/docs/Containerfile", "--tag", image, "."],
            )
            url = "http://127.0.0.1:12345/help/docs"
            command = docs_e2e.run_command(engine, "docs-test", 12345, url)
            self.assertEqual(command[:5], [engine, "run", "--detach", "--name", "docs-test"])
            self.assertEqual(command[-1], image)
            self.assertIn("127.0.0.1:12345:8080", command)
            self.assertIn("STATIC_SERVER_LISTEN_ADDR=:8080", command)
            self.assertIn(f"STATIC_SERVER_PUBLIC_URL={url}", command)
            for key in ("IMPRINT", "PRIVACY"):
                self.assertIn(
                    f"STATIC_SERVER_VAR_{key}_URL=https://example.org/{key.lower()}", command
                )
            self.assertEqual(
                docs_e2e.remove_command(engine, "docs-test"),
                [engine, "rm", "--force", "docs-test"],
            )

    def test_wait_ready_retries_and_succeeds_at_nested_url(self) -> None:
        requested: list[str] = []
        sleeps: list[float] = []
        now = 0.0
        responses: list[int | BaseException] = [ConnectionRefusedError(), 503, 200]

        def fake_request(url: str) -> int:
            requested.append(url)
            outcome = responses.pop(0)
            if isinstance(outcome, BaseException):
                raise outcome
            return outcome

        def fake_clock() -> float:
            return now

        def fake_sleep(seconds: float) -> None:
            nonlocal now
            sleeps.append(seconds)
            now += seconds

        docs_e2e.wait_ready(
            "http://127.0.0.1:12345/help/docs",
            timeout=10,
            request=fake_request,
            clock=fake_clock,
            sleep=fake_sleep,
        )
        self.assertEqual(requested, ["http://127.0.0.1:12345/help/docs/"] * 3)
        self.assertEqual(sleeps, [0.25, 0.25])

    def test_wait_ready_times_out_at_nested_url(self) -> None:
        requested: list[str] = []
        sleeps: list[float] = []
        now = 0.0

        def fake_request(url: str) -> int:
            requested.append(url)
            raise ConnectionRefusedError()

        def fake_clock() -> float:
            return now

        def fake_sleep(seconds: float) -> None:
            nonlocal now
            sleeps.append(seconds)
            now += seconds

        with self.assertRaisesRegex(TimeoutError, "http://127.0.0.1:12345/help/docs/"):
            docs_e2e.wait_ready(
                "http://127.0.0.1:12345/help/docs",
                timeout=0.5,
                request=fake_request,
                clock=fake_clock,
                sleep=fake_sleep,
            )
        self.assertEqual(requested, ["http://127.0.0.1:12345/help/docs/"] * 2)
        self.assertEqual(sleeps, [0.25, 0.25])

    def test_check_site_probes_nested_url_and_removes_container(self) -> None:
        calls: list[tuple[list[str], str | None]] = []
        probed: list[str] = []

        def fake_runner(command: Sequence[str], *, env: Mapping[str, str] | None = None) -> int:
            calls.append((list(command), None if env is None else env.get("DOCS_TEST_URL")))
            return 0

        def fake_request(url: str) -> int:
            probed.append(url)
            return 200

        docs_e2e.check_site(
            "docker",
            "/help/docs",
            runner=fake_runner,
            port_picker=lambda: 12345,
            name_factory=lambda: "docs-test",
            request=fake_request,
            clock=lambda: 0.0,
            sleep=lambda _: None,
        )
        self.assertEqual(probed, ["http://127.0.0.1:12345/help/docs/"])
        self.assertEqual(len(calls), 3)
        self.assertEqual(
            calls[0][0],
            docs_e2e.run_command("docker", "docs-test", 12345, "http://127.0.0.1:12345/help/docs"),
        )
        self.assertEqual(
            calls[1], (list(docs_e2e.PLAYWRIGHT_COMMAND), "http://127.0.0.1:12345/help/docs")
        )
        self.assertEqual(calls[2], (["docker", "rm", "--force", "docs-test"], None))

    def test_run_suite_builds_and_checks_origin_and_nested_path(self) -> None:
        calls: list[list[str]] = []
        probed: list[str] = []
        ports = iter((12345, 12346))
        names = iter(("docs-origin", "docs-nested"))

        def fake_runner(command: Sequence[str], *, env: Mapping[str, str] | None = None) -> int:
            calls.append(list(command))
            return 0

        def fake_request(url: str) -> int:
            probed.append(url)
            return 200

        docs_e2e.run_suite(
            "podman",
            runner=fake_runner,
            port_picker=lambda: next(ports),
            name_factory=lambda: next(names),
            request=fake_request,
            clock=lambda: 0.0,
            sleep=lambda _: None,
        )
        self.assertEqual(probed, ["http://127.0.0.1:12345/", "http://127.0.0.1:12346/help/docs/"])
        self.assertEqual(calls[0], docs_e2e.build_command("podman"))
        self.assertEqual(calls[3], ["podman", "rm", "--force", "docs-origin"])
        self.assertEqual(calls[6], ["podman", "rm", "--force", "docs-nested"])

    def test_timeout_removes_container(self) -> None:
        calls: list[list[str]] = []
        now = 0.0

        def fake_runner(command: Sequence[str], *, env: Mapping[str, str] | None = None) -> int:
            calls.append(list(command))
            return 0

        def fake_sleep(seconds: float) -> None:
            nonlocal now
            now += seconds

        stderr = io.StringIO()
        with self.assertRaises(TimeoutError):
            docs_e2e.check_site(
                "docker",
                "",
                runner=fake_runner,
                port_picker=lambda: 12345,
                name_factory=lambda: "docs-test",
                request=lambda _: 503,
                clock=lambda: now,
                sleep=fake_sleep,
                stderr=stderr,
            )
        self.assertEqual(calls[-1], ["docker", "rm", "--force", "docs-test"])
        self.assertEqual(stderr.getvalue(), "")

    def test_failed_removal_fails_successful_run(self) -> None:
        def fake_runner(command: Sequence[str], *, env: Mapping[str, str] | None = None) -> int:
            return 1 if command[:2] == ["docker", "rm"] else 0

        with self.assertRaisesRegex(docs_e2e.DocsE2EError, "failed to remove container docs-test"):
            docs_e2e.check_site(
                "docker",
                "",
                runner=fake_runner,
                port_picker=lambda: 12345,
                name_factory=lambda: "docs-test",
                request=lambda _: 200,
                clock=lambda: 0.0,
                sleep=lambda _: None,
            )

    def test_failed_removal_reports_and_preserves_original_error(self) -> None:
        now = 0.0

        def fake_runner(command: Sequence[str], *, env: Mapping[str, str] | None = None) -> int:
            return 1 if command[:2] == ["docker", "rm"] else 0

        def fake_sleep(seconds: float) -> None:
            nonlocal now
            now += seconds

        stderr = io.StringIO()
        with self.assertRaises(TimeoutError):
            docs_e2e.check_site(
                "docker",
                "/help/docs",
                runner=fake_runner,
                port_picker=lambda: 12345,
                name_factory=lambda: "docs-test",
                request=lambda _: 503,
                clock=lambda: now,
                sleep=fake_sleep,
                stderr=stderr,
            )
        self.assertIn("failed to remove container docs-test (exit 1)", stderr.getvalue())


class MainTest(unittest.TestCase):
    def test_wrong_usage_returns_two(self) -> None:
        for argv in ([], ["podman compose", "extra"], [""], ["   "], ["podman '"]):
            with self.subTest(argv=argv):
                stderr = io.StringIO()
                with redirect_stderr(stderr):
                    code = docs_e2e.main(argv)
                self.assertEqual(code, 2)
                self.assertIn("usage: docs_e2e.py", stderr.getvalue())

    def test_missing_engine_returns_one_without_traceback(self) -> None:
        stderr = io.StringIO()
        with (
            patch(
                "docs_e2e.subprocess.run",
                side_effect=FileNotFoundError(2, "No such file or directory", "podman"),
            ),
            redirect_stderr(stderr),
        ):
            code = docs_e2e.main(["podman compose"])
        self.assertEqual(code, 1)
        self.assertIn("docs_e2e: cannot run podman:", stderr.getvalue())
        self.assertNotIn("Traceback", stderr.getvalue())

    def test_command_failure_returns_one_without_traceback(self) -> None:
        stderr = io.StringIO()
        with (
            patch(
                "docs_e2e.subprocess.run",
                return_value=subprocess.CompletedProcess(["docker", "build"], 1),
            ),
            redirect_stderr(stderr),
        ):
            code = docs_e2e.main(["docker compose"])
        self.assertEqual(code, 1)
        self.assertIn("docs_e2e: command failed (exit 1):", stderr.getvalue())
        self.assertNotIn("Traceback", stderr.getvalue())

    def test_main_fails_when_container_removal_fails(self) -> None:
        def fake_subprocess(
            command: list[str], **_kwargs: object
        ) -> subprocess.CompletedProcess[bytes]:
            code = 1 if command[:2] == ["docker", "rm"] else 0
            return subprocess.CompletedProcess(command, code)

        stderr = io.StringIO()
        with (
            patch("docs_e2e.subprocess.run", side_effect=fake_subprocess),
            patch("docs_e2e.http_status", return_value=200),
            redirect_stderr(stderr),
        ):
            code = docs_e2e.main(["docker compose"])
        self.assertEqual(code, 1)
        self.assertIn("docs_e2e: failed to remove container", stderr.getvalue())

    def test_readiness_timeout_returns_one_without_traceback(self) -> None:
        stderr = io.StringIO()
        with (
            patch(
                "docs_e2e.run_suite",
                side_effect=TimeoutError("the documentation site did not start"),
            ),
            redirect_stderr(stderr),
        ):
            code = docs_e2e.main(["docker compose"])
        self.assertEqual(code, 1)
        self.assertEqual(stderr.getvalue(), "docs_e2e: the documentation site did not start\n")


if __name__ == "__main__":
    unittest.main()

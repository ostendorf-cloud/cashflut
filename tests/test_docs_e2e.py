# SPDX-License-Identifier: Elastic-2.0
"""Command and readiness checks without a container engine."""

import sys
import unittest
from pathlib import Path
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))

import docs_e2e  # noqa: E402


class DocsImageTest(unittest.TestCase):
    def test_commands(self) -> None:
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

    def test_timeout_removes_container(self) -> None:
        with (
            patch("docs_e2e.subprocess.run") as run,
            patch("docs_e2e.time.monotonic", side_effect=[0, 1, 61]),
            patch("docs_e2e.time.sleep"),
            patch("docs_e2e.urllib.request.urlopen", side_effect=ConnectionRefusedError),
            self.assertRaises(TimeoutError),
        ):
            docs_e2e.check_site("docker", "")
        name = run.call_args_list[0].args[0][4]
        run.assert_called_with(["docker", "rm", "--force", name], check=False)

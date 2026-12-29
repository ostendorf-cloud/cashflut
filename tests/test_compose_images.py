# SPDX-License-Identifier: Elastic-2.0
"""Tests of the Compose pin and both checks' validation before engine calls."""

import contextlib
import io
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import chart_install  # noqa: E402
import compose_images  # noqa: E402
import image_run  # noqa: E402

SERVICE = "services:\n  postgres:\n"
IMAGE = SERVICE + "    image: "
PIN = "postgres:18@sha256:" + "a" * 64


class ComposeImages(unittest.TestCase):
    def test_only_direct_children_count(self) -> None:
        for name, prefix in [
            ("postgres", "docker.io/library/"),
            ("team/postgres", "docker.io/"),
            ("localhost/postgres", ""),
            ("registry.example:5000/db/postgres", ""),
        ]:
            for quote in ("", "'", '"'):
                pin = name + ":18.2-RC@sha256:" + "ab" * 32
                text = (
                    "services:\n  app:\n    image: other\n  'postgres':\n"
                    "    environment:\n      image: nested\n"
                    f'    "image": {quote}{pin}{quote} # pinned\n'
                )
                self.assertEqual(compose_images.parse_postgres_image(text), prefix + pin)

    def test_invalid_names_and_ambiguous_mappings(self) -> None:
        for text in (
            IMAGE + PIN + "\n" + SERVICE,
            SERVICE + "  postgres:\n    image: " + PIN,
            SERVICE + "    environment:\n      image: " + PIN,
            IMAGE + PIN + "\n      continuation",
            IMAGE + "bad//" + PIN,
            IMAGE + "'" + PIN,
            IMAGE + PIN.upper(),
            IMAGE + PIN + "a",
        ):
            with self.subTest(text=text), self.assertRaises(ValueError):
                compose_images.parse_postgres_image(text)

    def test_invalid_compose_starts_no_commands(self) -> None:
        for text, reason in [
            (None, "No such file"),
            ("services:\n  app:", "1: missing postgres"),
            (SERVICE, "2: missing image"),
            (IMAGE + PIN + "\n    image: hidden", "4: duplicate image"),
            (IMAGE + PIN.replace(":18", ""), "3: expected image"),
            (IMAGE + PIN[:-1], "3: expected image"),
            (IMAGE + "hidden", "3: expected image"),
        ]:
            with self.subTest(reason=reason), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                path = root / "compose.yaml"
                if text is not None:
                    path.write_text(text, encoding="utf-8")
                for module, argv in (
                    (chart_install, ["chart_install.py", "docker compose"]),
                    (image_run, ["podman compose"]),
                ):
                    with (
                        patch.object(module, "ROOT", root),
                        patch("subprocess.run") as run,
                        contextlib.redirect_stderr(io.StringIO()) as stderr,
                    ):
                        self.assertEqual(module.main(argv), 1)
                        run.assert_not_called()
                        self.assertIn(str(path), stderr.getvalue())
                        self.assertIn(reason, stderr.getvalue())
                        self.assertNotIn("hidden", stderr.getvalue())
                        self.assertEqual(len(stderr.getvalue().splitlines()), 1)

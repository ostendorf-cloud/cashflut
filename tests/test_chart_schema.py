# SPDX-License-Identifier: Elastic-2.0
"""Check the model provider fields with Helm, which applies the schema before rendering."""

import json
import subprocess
import unittest
from pathlib import Path

CHART = Path(__file__).resolve().parents[1] / "charts" / "cashflut"


def render(field: str, value: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["helm", "template", "test", ".", "-f", "ci/all-values.yaml", "-f", "-"],
        cwd=CHART,
        input=json.dumps({"landing": {"modelProvider": {field: value}}}),
        capture_output=True,
        text=True,
    )


class ModelProvider(unittest.TestCase):
    def test_accepts_static_server_text(self) -> None:
        for field in ("name", "country"):
            with self.subTest(field=field):
                result = render(field, "Az0 -_.,:@/+()!?#~*".ljust(200, "x"))
                self.assertEqual(result.returncode, 0, result.stderr)

    def test_rejects_invalid_text_before_startup(self) -> None:
        for field in ("name", "country"):
            for value in ("A & B", "x" * 201, "a__Ss_b", "Österreich"):
                with self.subTest(field=field, value=value):
                    result = render(field, value)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn(f"landing/modelProvider/{field}", result.stderr)

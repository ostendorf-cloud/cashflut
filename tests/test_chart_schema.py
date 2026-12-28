# SPDX-License-Identifier: Elastic-2.0
"""Check the model provider fields with Helm, which applies the schema before rendering."""

import json
import subprocess
import unittest
from pathlib import Path

CHART = Path(__file__).resolve().parents[1] / "charts" / "cashflut"


def render(field: str, value: object, *, enabled: bool = True) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["helm", "template", "test", ".", "-f", "ci/all-values.yaml", "-f", "-"],
        cwd=CHART,
        input=json.dumps({"landing": {"enabled": enabled, "modelProvider": {field: value}}}),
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

    def test_requires_a_nonempty_list_of_codes(self) -> None:
        for value in ([], ["de"], ["DE", "FIN"], ["D1"], [42], [True], [""]):
            with self.subTest(value=value):
                result = render("country", value)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("landing/modelProvider/country", result.stderr)

    def test_country_names_fit_static_server_text(self) -> None:
        countries = json.loads((CHART / "countries.json").read_text(encoding="utf-8"))
        schema = json.loads((CHART / "values.schema.json").read_text(encoding="utf-8"))
        text = schema["definitions"]["staticServerText"]
        self.assertEqual(len(countries), 249)
        for code, names in countries.items():
            self.assertRegex(code, "^[A-Z]{2}$")
            self.assertEqual(set(names), {"de-DE", "en-US"})
            for name in names.values():
                self.assertTrue(name)
                self.assertRegex(name, text["pattern"])
                self.assertNotRegex(name, text["not"]["pattern"])
                self.assertLessEqual(len(name.encode()), text["maxLength"])

    def test_accepts_200_bytes(self) -> None:
        phrase = "Finnland, " * 18 + "Indien oder Finnland"
        self.assertEqual(len(phrase), 200)
        result = render("country", ["FI"] * 18 + ["IN", "FI"])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(phrase, result.stdout)

    def test_rejects_unknown_codes_and_overflow_even_when_disabled(self) -> None:
        for codes, reason in (
            (["DE", "ZZ"], "assigned ISO"),
            (["FI"] * 19 + ["CH"], "de-DE"),
            (["IS"] * 21 + ["CH"], "en-US"),
        ):
            for enabled in (True, False):
                with self.subTest(reason=reason, enabled=enabled):
                    result = render("country", codes, enabled=enabled)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn(reason, result.stderr)

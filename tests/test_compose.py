# SPDX-License-Identifier: Elastic-2.0
"""Tests of the addresses that the local environment gives the web app, the API and the stubs."""

import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
INNERMOST = re.compile(r"\$\{(\w+):-([^${}]*)\}")


def value(name: str, environment: dict[str, str]) -> str:
    """Return a setting of compose.yaml as Compose fills in its variables."""
    text = (ROOT / "compose.yaml").read_text(encoding="utf-8")
    found = re.findall(rf"^ +{name}: (.+)$", text, re.MULTILINE)
    assert len(found) == 1, f"{name} is in compose.yaml {len(found)} times"
    result: str = found[0]
    while match := INNERMOST.search(result):
        result = result.replace(match[0], environment.get(match[1]) or match[2])
    return result


class Addresses(unittest.TestCase):
    def check(self, environment: dict[str, str], app: str, api: str) -> None:
        self.assertEqual(value("CASHFLUT_APP_URL", environment), app)
        self.assertEqual(value("CASHFLUT_PUBLIC_URL", environment), api)
        self.assertEqual(value("STATIC_SERVER_VAR_API_URL", environment), api)
        redirects = value("STUB_REDIRECT_URLS", environment).split(",")
        self.assertEqual(redirects[0], f"{api}/v1/auth/callback")

    def test_the_api_has_a_port_of_its_own(self) -> None:
        self.check({}, "http://localhost:3000", "http://localhost:8080")
        ports = {"WEB_PORT": "4000", "API_PORT": "4080"}
        self.check(ports, "http://localhost:4000", "http://localhost:4080")

    def test_one_address_serves_both(self) -> None:
        address = "https://app.example.com"
        self.check({"APP_URL": address}, address, address)

    def test_two_hosts(self) -> None:
        app, api = "https://app.example.com", "https://api.example.com"
        self.check({"APP_URL": app, "API_URL": api}, app, api)

    def test_the_stub_knows_the_server_of_task_dev(self) -> None:
        taskfile = (ROOT / "Taskfile.yaml").read_text(encoding="utf-8")
        found = re.search(r"CASHFLUT_PUBLIC_URL: (\S+)", taskfile)
        assert found is not None
        redirects = value("STUB_REDIRECT_URLS", {}).split(",")
        self.assertIn(f"{found[1]}/v1/auth/callback", redirects)


if __name__ == "__main__":
    unittest.main()

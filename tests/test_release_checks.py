# SPDX-License-Identifier: Elastic-2.0
"""Exercise release checks without contacting GitHub."""

import contextlib
import io
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from urllib.error import HTTPError

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))

import affected_checks as ac  # noqa: E402 - Add scripts to sys.path before importing local modules.
import release_checks as rc  # noqa: E402 - Add scripts to sys.path before importing local modules.

SHA = "a" * 40
ENV = {
    "GITHUB_REPOSITORY": "o/r",
    "PR_NUMBER": "4",
    "HEAD_SHA": SHA,
    "HEAD_REF": "release-me/main",
    "HEAD_REPOSITORY": "o/r",
    "LABEL_NAME": "ci: release",
}
RUN = {
    "id": 8,
    "status": "completed",
    "event": "pull_request",
    "head_sha": SHA,
    "head_repository": {"full_name": "o/r"},
    "pull_requests": [{"number": 4}],
}


def failure(status: int, code: str = "") -> HTTPError:
    body = {"errors": [{"resource": "Label", "field": "name", "code": code}]}
    return HTTPError("", status, "private", {}, io.BytesIO(json.dumps(body).encode()))


class Requests(unittest.TestCase):
    def setUp(self) -> None:
        self.enterContext(patch.dict(os.environ, ENV, GITHUB_TOKEN="unused"))
        self.open = self.enterContext(patch.object(rc, "urlopen"))
        self.enterContext(patch.object(rc.time, "sleep"))

    def test_existing_label(self) -> None:
        self.open.return_value = io.BytesIO(b'{"name":"ci: release"}')
        rc.ensure_label("o/r")
        self.open.assert_called_once()
        self.assertTrue(self.open.call_args.args[0].full_url.endswith("/labels/ci%3A%20release"))

    def test_create_only_on_missing(self) -> None:
        for response in (io.BytesIO(), failure(422, "already_exists")):
            self.open.reset_mock()
            self.open.side_effect = [failure(404), response]
            rc.ensure_label("o/r")
            request = self.open.call_args.args[0]
            self.assertEqual(request.method, "POST")
            self.assertTrue(request.full_url.endswith("/repos/o/r/labels"))
            self.assertEqual(json.loads(request.data), {"name": "ci: release"})
        for errors in (
            [failure(403)],
            [io.BytesIO(b"{}")],
            [failure(404), failure(422, "invalid")],
        ):
            self.open.side_effect = errors
            with self.assertRaises(rc.ReleaseError):
                rc.ensure_label("o/r")

    def test_case_variant_keeps_ordinary_scans(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "out"
            os.environ.update(HEAD_REF="Release-Me/main", GITHUB_OUTPUT=str(output))
            self.assertEqual(rc.main(["require-label"]), 0)
            self.open.assert_not_called()
            self.assertEqual(output.read_text(encoding="utf-8"), "run=true\n")

    def test_read_retries_and_codeql_output(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "out"
            os.environ["GITHUB_OUTPUT"] = str(output)
            self.open.side_effect = [
                TimeoutError(),
                failure(503),
                io.BytesIO(
                    json.dumps({"head": {"sha": SHA}, "labels": [{"name": rc.LABEL}]}).encode()
                ),
            ]
            self.assertEqual(rc.main(["require-label"]), 0)
            self.assertEqual(output.read_text(encoding="utf-8"), "run=true\n")
            output.unlink()
            self.open.side_effect = TimeoutError("private")
            with contextlib.redirect_stderr(io.StringIO()) as err:
                self.assertEqual(rc.main(["require-label"]), 1)
            self.assertNotIn("private", err.getvalue())
            self.assertFalse(output.exists())
            self.assertEqual(self.open.call_count, 6)


class Reconcile(unittest.TestCase):
    def setUp(self) -> None:
        self.enterContext(patch.dict(os.environ, ENV))
        self.enterContext(patch.object(rc.time, "sleep"))
        self.enterContext(patch.object(rc, "api", side_effect=self.api))
        self.posts: list[str] = []
        self.labels = [{"name": rc.LABEL}]
        self.sha = SHA
        self.check = [RUN]
        self.scan = [dict(RUN, id=9)]
        self.waiting = False

    def api(self, repo: str, path: str, *, post: bool = False) -> dict[str, object]:
        self.assertEqual(repo, "o/r")
        if post:
            self.posts.append(path)
            return {}
        if path == "pulls/4":
            return {"head": {"sha": self.sha}, "labels": self.labels}
        if path.startswith("actions/workflows/"):
            self.assertIn(f"event=pull_request&head_sha={SHA}", path)
            return {"workflow_runs": self.check if "/check.yaml/runs?" in path else self.scan}
        return {"status": "in_progress" if self.waiting else "completed"}

    def test_add_latest_matching_runs(self) -> None:
        self.check.extend(
            [
                dict(RUN, id=1),
                dict(RUN, id=10, head_sha="b" * 40),
                dict(RUN, id=11, event="push"),
                dict(RUN, id=12, pull_requests=[{"number": 3}]),
                dict(RUN, id=13, head_repository={"full_name": "fork/r"}),
            ]
        )
        self.assertEqual(rc.main(["rerun"]), 0)
        self.assertEqual(self.posts, ["actions/runs/8/rerun", "actions/runs/9/rerun"])

    def test_remove_after_green_cancels_scan(self) -> None:
        self.labels = []
        self.scan = [dict(RUN, id=9, status="queued")]
        self.assertEqual(rc.main(["rerun"]), 0)
        self.assertEqual(self.posts, ["actions/runs/8/rerun", "actions/runs/9/cancel"])

    def test_label_removed_during_cancellation(self) -> None:
        self.check = [dict(RUN, status="in_progress")]
        with patch.object(rc.time, "sleep", side_effect=lambda _: self.labels.clear()):
            self.assertEqual(rc.main(["rerun"]), 0)
        self.assertEqual(self.posts, ["actions/runs/8/cancel", "actions/runs/8/rerun"])

    def test_ignore_unrelated_events_and_stale_heads(self) -> None:
        for field in ("LABEL_NAME", "HEAD_REF", "HEAD_REPOSITORY"):
            with patch.dict(os.environ, {field: "other"}), patch.object(rc, "api") as api:
                self.assertEqual(rc.main(["rerun"]), 0)
                api.assert_not_called()
        self.sha = "b" * 40
        self.assertEqual(rc.main(["rerun"]), 0)
        self.assertEqual(self.posts, [])

    def test_missing_scan_and_cancellation_timeout(self) -> None:
        self.scan = []
        with contextlib.redirect_stderr(io.StringIO()) as err:
            self.assertEqual(rc.main(["rerun"]), 1)
        self.assertIn("No matching", err.getvalue())
        self.assertEqual(self.posts, ["actions/runs/8/rerun"])
        self.waiting = True
        self.scan = [dict(RUN, id=9, status="queued")]
        with contextlib.redirect_stderr(io.StringIO()) as err:
            self.assertEqual(rc.main(["rerun"]), 1)
        self.assertIn("timed out", err.getvalue())
        self.assertEqual(self.posts[-1], "actions/runs/9/cancel")

    def test_denied_or_expired_scan_still_rechecks(self) -> None:
        def denied(repo: str, path: str, *, post: bool = False) -> dict[str, object]:
            if path == "actions/runs/9/rerun":
                raise rc.ReleaseError("HTTP 403")
            return self.api(repo, path, post=post)

        with (
            patch.object(rc, "api", side_effect=denied),
            contextlib.redirect_stderr(io.StringIO()) as err,
        ):
            self.assertEqual(rc.main(["rerun"]), 1)
        self.assertIn("Close and reopen", err.getvalue())
        self.assertEqual(self.posts, ["actions/runs/8/rerun"])


def workflow(name: str) -> str:
    return (ROOT / ".github/workflows" / f"{name}.yaml").read_text(encoding="utf-8")


PREDICATE = (
    "github.event_name == 'pull_request' && "
    "github.event.pull_request.head.ref == 'release-me/main' "
    "&& github.event.pull_request.head.repo.full_name != '' && "
    "github.event.pull_request.head.repo.full_name == github.repository"
)


class Wiring(unittest.TestCase):
    def test_fallback_after_affected_failure(self) -> None:
        job = workflow("check").split("\n  fallback:\n")[1].split("\n\n")[0]
        self.assertIn("needs: affected", job)
        self.assertIn("if: ${{ !cancelled() && needs.affected.result != 'success' }}", job)
        self.assertIn("run: ${{ steps.decide.outputs.run }}", job)
        self.assertIn("id: decide", job)
        self.assertIn("uses: actions/checkout@", job)
        self.assertIn("persist-credentials: false", job)
        self.assertIn("install_args: python", job)
        self.assertNotIn("needs.affected.outputs", job)
        self.assertIn(
            'python scripts/check_fallback.py --event "$EVENT" '
            '--repository "$GITHUB_REPOSITORY" --head-ref="$HEAD_REF" '
            '--head-repository="$HEAD_REPOSITORY" >> "$GITHUB_OUTPUT"',
            " ".join(job.split()),
        )
        for key, field in (
            ("EVENT", "event_name"),
            ("HEAD_REF", "event.pull_request.head.ref"),
            ("HEAD_REPOSITORY", "event.pull_request.head.repo.full_name"),
        ):
            self.assertIn(f"{key}: ${{{{ github.{field} }}}}", job)
        for branch, repo, expected in (
            (rc.BRANCH, "o/r", "false"),
            ("feature", "o/r", "true"),
            ("Release-Me/main", "o/r", "true"),
            (rc.BRANCH, "fork/r", "true"),
            (rc.BRANCH, "", "true"),
        ):
            with self.subTest(branch=branch, repo=repo), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                (root / ".github").mkdir()
                (root / ".github/affected-checks.json").write_text("{", encoding="utf-8")
                args = [
                    "--event",
                    "pull_request",
                    "--repository",
                    "o/r",
                    f"--head-ref={branch}",
                    f"--head-repository={repo}",
                ]
                with contextlib.redirect_stderr(io.StringIO()) as error:
                    self.assertEqual(ac.main(args, root), 1)
                self.assertIn("affected-checks.json", error.getvalue())
                for script in ("affected_checks.py", "check_fallback.py"):
                    shutil.copy(ROOT / "scripts" / script, root)
                (root / "release_checks.py").write_text("if", encoding="utf-8")
                failed = subprocess.run(
                    [sys.executable, "affected_checks.py", *args],
                    cwd=root,
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertNotEqual(failed.returncode, 0)
                self.assertIn("SyntaxError", failed.stderr)
                self.assertIn("release_checks.py", failed.stderr)
                fallback = subprocess.run(
                    [sys.executable, "check_fallback.py", *args],
                    cwd=root,
                    capture_output=True,
                    text=True,
                    check=True,
                )
                self.assertEqual(fallback.stdout, f"run={expected}\n")

    def test_every_check_guard(self) -> None:
        check = workflow("check")
        self.assertIn("on:\n  pull_request:\n  push:\n    branches: [main]\n", check)
        jobs = re.split(r"^  ([\w-]+):\n", check.split("\njobs:\n")[1], flags=re.M)
        self.assertEqual(jobs[1], "affected")
        self.assertNotIn("if:", jobs[2])
        for name in ("pull-requests: read", "PR_NUMBER:", "GITHUB_TOKEN:"):
            self.assertIn(name, jobs[2])
        self.assertEqual(jobs[3], "fallback")
        for name, job in zip(jobs[5::2], jobs[6::2], strict=True):
            with self.subTest(job=name):
                pr_only = name in ("commit-signoff", "commit-subjects", "dependency-review")
                prefix = "github.event_name == 'pull_request' && " if pr_only else ""
                self.assertIn("needs: [affected, fallback]", job)
                guard = re.search(r"    if: >-\n((?:      .*\n)+)", job)[1]
                self.assertEqual(
                    " ".join(guard.split()),
                    f"!cancelled() && {prefix}( (needs.affected.result == 'success' && "
                    f"contains(fromJSON(needs.affected.outputs.checks), '{name}')) || "
                    "(needs.fallback.result == 'success' && "
                    "needs.fallback.outputs.run == 'true') )",
                )

    def test_scans_and_label_events(self) -> None:
        scan = workflow("codeql")
        self.assertIn(
            "pull_request:\n    branches: [main]\n  push:\n    branches: [main]\n  schedule:", scan
        )
        self.assertIn(PREDICATE, " ".join(scan.split()))
        self.assertIn("release_checks.py require-label", scan)
        self.assertIn(
            "!cancelled() && (needs.release-gate.result == 'skipped' || "
            "(needs.release-gate.result == 'success' && needs.release-gate.outputs.run == 'true'))",
            " ".join(scan.split()),
        )
        self.assertEqual(
            re.findall(r"- language: (\S+)", scan),
            ["python", "actions", "go", "javascript-typescript"],
        )
        events = workflow("release-checks")
        self.assertIn("pull_request:\n    types: [labeled, unlabeled]", events)
        self.assertIn(
            f"{PREDICATE} && github.event.label.name == '{rc.LABEL}'", " ".join(events.split())
        )
        for value in (
            "actions: write",
            "ref: ${{ github.event.pull_request.base.sha }}",
            "persist-credentials: false",
            "cancel-in-progress: true",
            "release_checks.py rerun",
        ):
            self.assertIn(value, events)
        self.assertNotIn("pull_request_target", events)
        self.assertNotIn("secrets.", events)
        release = workflow("release")
        self.assertLess(
            release.index("release_checks.py ensure-label"), release.index("id: release-me")
        )
        self.assertNotIn(rc.LABEL, release)
        self.assertIn(rc.LABEL, (ROOT / "CONTRIBUTING.md").read_text(encoding="utf-8"))

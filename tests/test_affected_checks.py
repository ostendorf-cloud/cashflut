# SPDX-License-Identifier: Elastic-2.0
"""Tests of scripts/affected_checks.py."""

import contextlib
import io
import json
import os
import re
import subprocess
import sys
import tempfile
import unittest
import unittest.mock
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))

import affected_checks  # noqa: E402

CHECKS = {
    "always": ["Taskfile.yaml"],
    "lint": ["**/*.py"],
    "docs": ["docs/**"],
    "site": ["**", "!docs/**", "!*.md"],
}


class Glob(unittest.TestCase):
    def test_a_double_star_crosses_directories(self):
        self.assertTrue(affected_checks.matches("a/b/c.py", ["**/*.py"]))
        self.assertTrue(affected_checks.matches("c.py", ["**/*.py"]))

    def test_a_single_star_stays_in_one_directory(self):
        self.assertTrue(affected_checks.matches("docs/a.md", ["docs/*.md"]))
        self.assertFalse(affected_checks.matches("docs/x/a.md", ["docs/*.md"]))

    def test_a_negative_glob_takes_a_file_out(self):
        self.assertFalse(affected_checks.matches("docs/a.md", ["**", "!docs/**"]))
        self.assertTrue(affected_checks.matches("src/a.go", ["**", "!docs/**"]))

    def test_a_dot_is_not_a_wildcard(self):
        self.assertFalse(affected_checks.matches("aXpy", ["a.py"]))


class Affected(unittest.TestCase):
    def test_guide_alone_selects_script_tests(self) -> None:
        jobs = affected_checks.affected(affected_checks.load_map(ROOT), ["CONTRIBUTING.md"])
        self.assertIn("scripts-test", jobs)

    def test_compose_inputs_select_both_fixtures(self) -> None:
        checks = affected_checks.load_map(ROOT)
        for path in ("compose.yaml", "scripts/compose_images.py"):
            jobs = affected_checks.affected(checks, [path])
            self.assertIn("chart-install", jobs)
            self.assertIn("image-run", jobs)

    def test_browser_tests_run_for_what_they_or_the_static_build_can_see(self) -> None:
        checks = affected_checks.load_map(ROOT)
        for path, expected in (
            ("apps/app/app/pages/budgets.vue", True),
            ("apps/app/e2e/layout-pages.ts", True),
            ("apps/app/playwright.config.ts", True),
            ("packages/theme/theme.css", True),
            ("packages/api-client/src/index.ts", True),
            ("packages/new/index.ts", True),
            ("api/openapi.yaml", True),
            ("package.json", True),
            ("pnpm-lock.yaml", True),
            ("pnpm-workspace.yaml", True),
            ("build/app/build.env", True),
            ("Taskfile.yaml", True),
            ("mise.toml", True),
            (".github/workflows/check.yaml", True),
            (".github/affected-checks.json", True),
            ("internal/httpserver/server.go", False),
            ("internal/db/migrations/0001_init.sql", False),
            ("cmd/cashflut/main.go", False),
            ("docs/index.md", False),
            ("docs/de/index.md", False),
            ("README.md", False),
            ("apps/landing/app/app.vue", False),
            ("charts/cashflut/values.yaml", False),
        ):
            with self.subTest(path=path):
                jobs = affected_checks.affected(checks, [path])
                self.assertEqual("web-e2e" in jobs, expected)

    def test_no_changed_list_means_every_check(self):
        self.assertEqual(affected_checks.affected(CHECKS, None), ["docs", "lint", "site"])

    def test_only_the_matching_checks(self):
        self.assertEqual(affected_checks.affected(CHECKS, ["scripts/a.py"]), ["lint", "site"])
        self.assertEqual(affected_checks.affected(CHECKS, ["docs/a.md"]), ["docs"])

    def test_an_always_path_means_every_check(self):
        self.assertEqual(
            affected_checks.affected(CHECKS, ["Taskfile.yaml"]), ["docs", "lint", "site"]
        )

    def test_no_changed_file_means_no_check(self):
        self.assertEqual(affected_checks.affected(CHECKS, []), [])


class CheckJobs(unittest.TestCase):
    def test_every_job_has_a_key_in_the_map(self):
        workflow = ROOT / ".github" / "workflows" / "check.yaml"
        jobs = workflow.read_text(encoding="utf-8").partition("\njobs:\n")[2]
        ids = set(re.findall(r"^  ([A-Za-z0-9_-]+):[ \t]*$", jobs, re.MULTILINE))
        self.assertIn("affected", ids)
        self.assertEqual(
            ids - {"affected", "fallback"} - set(affected_checks.load_map(ROOT)), set()
        )


class ChartInstall(unittest.TestCase):
    def test_runs_for_every_script_it_imports(self):
        paths = affected_checks.load_map(ROOT)["chart-install"]
        for script in ("scripts/chart_install.py", "scripts/release.py"):
            with self.subTest(script=script):
                self.assertTrue(affected_checks.matches(script, paths))


class Main(unittest.TestCase):
    def write_map(self, root: Path, name: str, data: object) -> None:
        directory = root / ".github"
        directory.mkdir(exist_ok=True)
        (directory / name).write_text(json.dumps(data), encoding="utf-8")

    def test_map_files_are_merged(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"a": ["x"]})
            self.write_map(root, "affected-checks.extra.json", {"a": ["y"], "b": ["z"]})
            merged = affected_checks.load_map(root)
            self.assertEqual(sorted(merged["a"]), ["x", "y"])
            self.assertEqual(merged["b"], ["z"])

    def test_a_broken_map_is_an_error(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", ["x"])
            with self.assertRaises(affected_checks.MapError):
                affected_checks.load_map(root)

    def test_a_push_runs_every_check_and_writes_the_output(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"b": ["x"], "a": ["y"]})
            output = root / "output"
            out = io.StringIO()
            with (
                contextlib.redirect_stdout(out),
                unittest.mock.patch.dict(os.environ, {"GITHUB_OUTPUT": str(output)}),
            ):
                code = affected_checks.main(["--event", "push"], root)
            self.assertEqual(code, 0)
            self.assertEqual(json.loads(out.getvalue()), ["a", "b"])
            self.assertEqual(output.read_text(encoding="utf-8"), 'checks=["a", "b"]\n')

    def test_a_pull_request_reads_the_changed_files_from_git(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"py": ["**/*.py"], "md": ["**/*.md"]})
            git = ["git", "-c", "user.name=a", "-c", "user.email=a@example.com"]
            for command in (
                ["init", "-b", "main"],
                ["add", "-A"],
                ["-c", "commit.gpgsign=false", "commit", "-m", "base"],
            ):
                subprocess.run([*git, *command], cwd=root, check=True, capture_output=True)
            (root / "a.py").write_text("x = 1\n", encoding="utf-8")
            for command in (
                ["add", "-A"],
                ["-c", "commit.gpgsign=false", "commit", "-m", "change"],
            ):
                subprocess.run([*git, *command], cwd=root, check=True, capture_output=True)
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                code = affected_checks.main(["--base", "HEAD~1", "--head", "HEAD"], root)
            self.assertEqual(code, 0)
            self.assertEqual(json.loads(out.getvalue()), ["py"])

    def test_a_moved_file_counts_with_its_old_path(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "old").mkdir()
            (root / "new").mkdir()
            (root / "old" / "a.py").write_text("x = 1\n", encoding="utf-8")
            git = ["git", "-c", "user.name=a", "-c", "user.email=a@example.com"]
            git += ["-c", "commit.gpgsign=false"]
            for command in (
                ["init", "-b", "main"],
                ["add", "-A"],
                ["commit", "-m", "base"],
                ["mv", "old/a.py", "new/a.py"],
                ["commit", "-m", "move"],
            ):
                subprocess.run([*git, *command], cwd=root, check=True, capture_output=True)
            changed = affected_checks.changed_files(root, "HEAD~1", "HEAD")
            self.assertEqual(sorted(changed or []), ["new/a.py", "old/a.py"])

    def test_only_the_release_pull_request_of_this_repository_runs_every_check(self):
        cases = (
            # head branch, head repository, repository, every check
            ("release-me/main", "o/r", "o/r", True),
            ("release-me/main", "fork/r", "o/r", False),
            ("release-me/main", "", "o/r", False),
            ("release-me/main", "", "", False),
            ("release-me/other", "o/r", "o/r", False),
            ("renovate/pkg", "o/r", "o/r", False),
            ("feat/x", "o/r", "o/r", False),
        )
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.write_map(root, "affected-checks.json", {"a": ["a"], "b": ["b"]})
            for head_ref, head_repository, repository, every in cases:
                with (
                    self.subTest(ref=head_ref, head=head_repository, repository=repository),
                    unittest.mock.patch.object(
                        affected_checks.release_checks.PullRequest, "require_label"
                    ) as gate,
                    # git cannot say here, so the changed files come from a fake.
                    unittest.mock.patch.object(
                        affected_checks, "changed_files", return_value=["a"]
                    ),
                    contextlib.redirect_stdout(io.StringIO()) as out,
                    contextlib.redirect_stderr(io.StringIO()),
                ):
                    code = affected_checks.main(
                        [
                            "--base",
                            "abc",
                            "--repository",
                            repository,
                            f"--head-ref={head_ref}",
                            f"--head-repository={head_repository}",
                        ],
                        root,
                    )
                    self.assertEqual(code, 0)
                    self.assertEqual(gate.call_count, int(every))
                    self.assertEqual(json.loads(out.getvalue()), ["a", "b"] if every else ["a"])

    def test_release_uses_current_labels_and_head_on_every_attempt(self) -> None:
        old, new = "a" * 40, "b" * 40
        opt_in = [{"name": "ci: release"}]
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "output"
            for sha, live, labels, allowed in (
                (old, old, [], False),
                (old, old, [{"name": "release: pending"}], False),
                (old, old, opt_in, True),
                (old, old, [], False),
                (old, new, opt_in, False),
                (new, new, opt_in, True),
                (new, new, [], False),
                (new, new, [*opt_in, {}], False),
                (new, new, None, False),
                (new, new, "error", False),
            ):
                output.write_text("", encoding="utf-8")
                with (
                    self.subTest(sha=sha, live=live, labels=labels),
                    unittest.mock.patch.dict(
                        os.environ, GITHUB_OUTPUT=str(output), GITHUB_ACTIONS="true", PR_NUMBER="4"
                    ),
                    unittest.mock.patch.object(
                        affected_checks.release_checks,
                        "api",
                        return_value={"head": {"sha": live}, "labels": labels},
                    ) as api,
                    contextlib.redirect_stderr(io.StringIO()) as err,
                    contextlib.redirect_stdout(io.StringIO()) as out,
                ):
                    if labels == "error":
                        api.side_effect = affected_checks.release_checks.ReleaseError("Failed.")
                    status = affected_checks.main(
                        [
                            "--head",
                            sha,
                            "--repository",
                            "o/r",
                            "--head-ref=release-me/main",
                            "--head-repository=o/r",
                        ]
                    )
                    api.assert_called_once_with("o/r", "pulls/4")
                    expected = affected_checks.affected(affected_checks.load_map(ROOT), None)
                    self.assertEqual(status, 0 if allowed else 1)
                    self.assertEqual(json.loads(out.getvalue()), expected if allowed else [])
                    self.assertEqual(output.read_text(encoding="utf-8"), "checks=" + out.getvalue())
                    if not allowed:
                        self.assertIn("::error::", err.getvalue())
                        self.assertIn("ci: release", err.getvalue())

    def test_other_events_never_read_labels(self) -> None:
        for event in ("push", "merge_group", "schedule"):
            with (
                unittest.mock.patch.object(affected_checks.release_checks, "api") as api,
                contextlib.redirect_stdout(io.StringIO()) as out,
                unittest.mock.patch.dict(os.environ, GITHUB_OUTPUT=""),
            ):
                self.assertEqual(
                    affected_checks.main(
                        [
                            "--event",
                            event,
                            "--repository",
                            "o/r",
                            "--head-ref=release-me/main",
                            "--head-repository=o/r",
                        ]
                    ),
                    0,
                )
                api.assert_not_called()
                self.assertEqual(
                    json.loads(out.getvalue()),
                    affected_checks.affected(affected_checks.load_map(ROOT), None),
                )

    def test_wrong_usage_is_two(self):
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(affected_checks.main(["--nope"]), 2)


class AffectedJob(unittest.TestCase):
    def test_it_passes_the_branch_of_the_pull_request(self):
        # Without it the release pull request would skip checks again, seen only at a release.
        workflow = ROOT / ".github" / "workflows" / "check.yaml"
        job = workflow.read_text(encoding="utf-8").partition("\n  affected:\n")[2]
        lines = [line.strip() for line in job.partition("\n\n")[0].splitlines()]
        for argument, variable, value in (
            ("--repository ", "REPOSITORY", "github.repository"),
            ("--head-ref=", "HEAD_REF", "github.event.pull_request.head.ref"),
            (
                "--head-repository=",
                "HEAD_REPOSITORY",
                "github.event.pull_request.head.repo.full_name",
            ),
        ):
            with self.subTest(variable=variable):
                self.assertIn(f'{argument}"${variable}"', " ".join(lines))
                self.assertIn(f"{variable}: ${{{{ {value} }}}}", lines)


if __name__ == "__main__":
    unittest.main()

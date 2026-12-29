# SPDX-License-Identifier: Elastic-2.0
"""Manage the release check label and reconcile existing runs after a label change."""

import argparse
import json
import os
import re
import sys
import time
from collections.abc import Sequence
from dataclasses import dataclass
from http.client import HTTPException
from pathlib import Path
from urllib.error import HTTPError
from urllib.parse import quote
from urllib.request import Request, urlopen

LABEL = "ci: release"
BRANCH = "release-me/main"
REMEDY = f"Add '{LABEL}' and rerun checks on the latest commit."
RECOVERY = "Close and reopen the pull request if the run is older than 30 days."


class ReleaseError(Exception):
    """Only safe messages reach the workflow log."""


class MissingLabel(ReleaseError):
    """Only a missing label permits creation."""


def report(error: ReleaseError) -> None:
    prefix = "::error::" if os.getenv("GITHUB_ACTIONS") == "true" else ""
    print(f"{prefix}{error}", file=sys.stderr)


def already_exists(error: HTTPError) -> bool:
    try:
        body = json.load(error)
    except ValueError, HTTPException, OSError:
        return False
    errors = body.get("errors") if isinstance(body, dict) else None
    return (
        isinstance(errors, list)
        and len(errors) == 1
        and isinstance(errors[0], dict)
        and errors[0].get("code") == "already_exists"
        and errors[0].get("field") == "name"
        and errors[0].get("resource") == "Label"
    )


def api(repo: str, path: str, *, post: bool = False) -> dict[str, object]:
    token = os.getenv("GITHUB_TOKEN")
    if not token:
        raise ReleaseError("Missing GitHub access.")
    request = Request(
        f"https://api.github.com/repos/{repo}/{path}",
        headers={"Authorization": f"Bearer {token}", "Accept": "application/vnd.github+json"},
        data=json.dumps({"name": LABEL}).encode() if path == "labels" else None,
        method="POST" if post else "GET",
    )
    if path == "labels":
        request.add_header("Content-Type", "application/json")
    for attempt in range(3):
        try:
            with urlopen(request, timeout=10) as response:
                if post:
                    return {}
                data = json.load(response)
                if isinstance(data, dict):
                    return data
                raise ReleaseError("Invalid GitHub response.")
        except HTTPError as error:
            if error.code == 404 and path.startswith("labels/"):
                raise MissingLabel from None
            if error.code == 422 and path == "labels" and already_exists(error):
                return {}
            if error.code == 409 and path.endswith("/cancel"):
                # The run can finish between listing it and cancellation. Poll it below.
                return {}
            if error.code < 500 or post:
                raise ReleaseError(f"GitHub request failed (HTTP {error.code}).") from None
        except HTTPException, OSError:
            if post:
                raise ReleaseError("GitHub request failed.") from None
        except ValueError, RecursionError:
            raise ReleaseError("Invalid GitHub response.") from None
        if attempt < 2:
            time.sleep(2**attempt)
    raise ReleaseError("GitHub did not respond successfully after three attempts.")


def ensure_label(repo: str) -> None:
    try:
        label = api(repo, f"labels/{quote(LABEL, safe='')}")
    except MissingLabel:
        api(repo, "labels", post=True)
        return
    if label.get("name") != LABEL:
        raise ReleaseError(f"Check the spelling of '{LABEL}' in repository labels.")


@dataclass(frozen=True)
class PullRequest:
    repo: str
    sha: str

    def enabled(self) -> bool | None:
        """Reruns replay the original payload. None means a newer head replaced this one."""
        number = os.getenv("PR_NUMBER", "")
        if not re.fullmatch("[1-9][0-9]*", number):
            raise ReleaseError("Missing pull request number.")
        pr = api(self.repo, f"pulls/{number}")
        head = pr.get("head")
        labels = pr.get("labels")
        sha = head.get("sha") if isinstance(head, dict) else None
        if not isinstance(sha, str) or not re.fullmatch("[0-9a-f]{40}", sha):
            raise ReleaseError("Invalid pull request head.")
        if sha != self.sha:
            return None
        if not isinstance(labels, list) or not all(
            isinstance(item, dict) and isinstance(item.get("name"), str) for item in labels
        ):
            raise ReleaseError("Invalid pull request labels.")
        return any(item["name"] == LABEL for item in labels)

    def require_label(self) -> None:
        try:
            enabled = self.enabled()
        except ReleaseError as error:
            raise ReleaseError(f"{error} {REMEDY}") from None
        if not enabled:
            reason = "The head changed." if enabled is None else "Release checks deferred."
            raise ReleaseError(f"{reason} {REMEDY}")


@dataclass(frozen=True, order=True)
class Run:
    id: int
    completed: bool


def latest(pr: PullRequest, workflow: str) -> Run | None:
    path = f"actions/workflows/{workflow}.yaml/runs?event=pull_request&head_sha={pr.sha}"
    runs = api(pr.repo, f"{path}&per_page=100").get("workflow_runs")
    if not isinstance(runs, list):
        raise ReleaseError("Invalid workflow list.")
    matches = []
    for run in runs:
        if not isinstance(run, dict):
            continue
        repo = run.get("head_repository")
        pulls = run.get("pull_requests")
        if (
            run.get("event") == "pull_request"
            and run.get("head_sha") == pr.sha
            and isinstance(repo, dict)
            and repo.get("full_name") == pr.repo
            and isinstance(pulls, list)
            and any(
                isinstance(pull, dict) and pull.get("number") == int(os.environ["PR_NUMBER"])
                for pull in pulls
            )
            and isinstance(run.get("id"), int)
            and isinstance(run.get("status"), str)
        ):
            matches.append(Run(run["id"], run["status"] == "completed"))
    return max(matches, default=None)


def reconcile(pr: PullRequest, workflow: str) -> None:
    for attempt in range(12):
        if attempt:
            time.sleep(5)
        run = latest(pr, workflow)
        if run:
            break
    else:
        raise ReleaseError("No matching pull request run found.")
    if pr.enabled() is None:
        return
    path = f"actions/runs/{run.id}"
    if not run.completed:
        api(pr.repo, f"{path}/cancel", post=True)
        for _ in range(24):
            time.sleep(5)
            if api(pr.repo, path).get("status") == "completed":
                break
        else:
            raise ReleaseError("Cancellation timed out.")
    enabled = pr.enabled()
    if enabled is not None and (enabled or workflow == "check"):
        api(pr.repo, f"{path}/rerun", post=True)


def rerun(pr: PullRequest) -> None:
    if os.getenv("LABEL_NAME") != LABEL:
        return
    if pr.enabled() is None:
        return
    failures = []
    for workflow in ("check", "codeql"):
        try:
            reconcile(pr, workflow)
        except ReleaseError as error:
            failures.append(f"{workflow} failed. {error}")
    if failures:
        raise ReleaseError(f"{' '.join(failures)} Retry the label change. {RECOVERY}")


def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("command", choices=["ensure-label", "require-label", "rerun"])
    args = parser.parse_args(argv)
    repo = os.environ["GITHUB_REPOSITORY"]
    try:
        if args.command == "ensure-label":
            ensure_label(repo)
        else:
            pr = PullRequest(repo, os.environ["HEAD_SHA"])
            # Actions compares strings without regard to case. Git branch names are exact.
            release = os.environ["HEAD_REF"] == BRANCH and os.environ["HEAD_REPOSITORY"] == repo
            if args.command == "rerun":
                if release:
                    rerun(pr)
            else:
                if release:
                    pr.require_label()
                with Path(os.environ["GITHUB_OUTPUT"]).open("a", encoding="utf-8") as output:
                    output.write("run=true\n")
    except ReleaseError as error:
        report(error)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())

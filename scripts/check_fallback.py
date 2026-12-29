# SPDX-License-Identifier: Elastic-2.0
"""Decide whether to run all checks when the affected job fails."""

import argparse
import sys
from collections.abc import Sequence


def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--event", required=True)
    parser.add_argument("--repository", required=True)
    parser.add_argument("--head-ref", required=True)
    parser.add_argument("--head-repository", required=True)
    args = parser.parse_args(argv)

    # Keep this independent of affected_checks and its imports. Any of them may have failed.
    release = (
        args.event == "pull_request"
        and args.head_ref == "release-me/main"
        and args.head_repository != ""
        and args.head_repository == args.repository
    )
    print("run=false" if release else "run=true")
    return 0


if __name__ == "__main__":
    sys.exit(main())

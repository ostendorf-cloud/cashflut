# Contributing

## Set up

You need Git, mise and Task on your path.

```sh
task setup
```

`task setup` installs the tools that `mise.toml` pins and sets `core.hooksPath` to `hooks/git`. The commit hook needs `python3` on the path. Turn on commit signing with `git config commit.gpgsign true`: the check `commit-signatures` fails for a commit that GitHub does not report as verified.

## Develop with reload

Run `task dev` to start PostgreSQL and the stubs through Compose and the server on your machine. For Docker, use `COMPOSE="docker compose" task dev`. In another terminal, run `task dev:web` to start the web app. Open <http://localhost:3000>. The web app forwards `/v1` to the server on `127.0.0.1:8080`, so both share one origin. `task up` runs the built images with an origin each, as with two hosts. Both reload when you change a file.

## Checks

```sh
task check
```

`task --list` names every check. The Go tests start their own PostgreSQL from `mise.toml`, so they need no container engine. `docs-e2e`, `image-build`, `image-run` and `chart-install` need one. CI runs one job per check, named like the check, and each job runs the task of that name. A job is skipped when no changed file can affect it: the map is in `.github/affected-checks.json`. If `affected` fails outside a release pull request, CI runs every eligible check.

On a pull request from this repository's `release-me/main` branch, `affected` fails and checks and scans wait until you add `ci: release`. Add the label when ready. Remove it to defer the release and wait for `affected` to fail again. With the label in place, wait for green checks and scans on the latest commit, then merge by hand.

## Commits and pull requests

The rules are the skills `commit` and `pull-request`: Conventional Commit, signed, signed off, squash merge. The checks `commit-subjects`, `commit-signoff` and `commit-signatures` enforce the first three.

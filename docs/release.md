<!-- Moved from CLAUDE.md, which keeps the rules and points here. Read
this before changing version.go, the Makefile, scripts/ci/ or
.github/workflows/ (release.yml, ci.yml), and keep it in sync with them. -->

# Versioning and releases

## Version format

The version is `YYYY-MM-DD (short-commit)`, for example `2026-11-19 (a1b2c3d)`.

- **Release builds:** the date comes from the release tag (`v2026-11-19` → `2026-11-19`); the commit is the 7-character short hash of the tagged commit.
- **Local / untagged builds:** the date is today's date in **UTC**, and the commit is the short hash of `HEAD`. If the working tree is not clean, append `-dirty` to the hash: `2026-11-19 (a1b2c3d-dirty)`. "Not clean" means `git status --porcelain` prints anything: modified or staged tracked files **and untracked files** (an untracked `.go` file is still compiled into the binary). Files matched by `.gitignore` do not count.
- Before the first commit (no `HEAD`), the commit part is `unknown` (plus `-dirty` if applicable), never an empty string or a git error.
- Builds without ldflags (e.g. plain `go run`) report `dev (unknown)`.

Inject the two parts separately to avoid quoting problems with the space and parentheses:

```go
// version.go
package main

var (
	versionDate = "dev"     // set via -ldflags "-X main.versionDate=YYYY-MM-DD"
	commit      = "unknown" // set via -ldflags "-X main.commit=a1b2c3d"
)

func Version() string { return versionDate + " (" + commit + ")" }
```

Show the version in `--version` output and at the right end of the window's status bar (`mergediff 2026-11-19 (a1b2c3d)`, see the mockups).

## Tag format and release flow

- Release tags are `vYYYY-MM-DD` (e.g. `v2026-11-19`), annotated, on a commit already pushed to `main`.
- Only **one release per day** is supported by this format. If today's tag already exists (locally or on the remote), `make release` must fail with a clear message and must never move or overwrite an existing tag.
- Pushing the tag triggers the GitHub Actions release workflow. Nothing else triggers a release.

## Makefile

Use GNU Make with POSIX shell commands (works on Linux, macOS, and Windows via Git Bash). Compute version values once at the top:

```make
COMMIT       := $(shell git rev-parse --short=7 HEAD 2>/dev/null || echo unknown)
DIRTY        := $(shell test -z "$$(git status --porcelain 2>/dev/null)" || echo -dirty)
DATE         := $(shell date -u +%Y-%m-%d)
VERSION_DATE ?= $(DATE)
LDFLAGS      := -X main.versionDate=$(VERSION_DATE) -X main.commit=$(COMMIT)$(DIRTY)
TAG          := v$(DATE)
```

Because untracked files count as dirty, `.gitignore` must cover everything that dev and build steps produce (e.g. `bin/`, `frontend/dist/` except its `.gitkeep`, `frontend/node_modules/`, coverage/test output), so a normal build never marks the tree dirty.

Required targets (each with a one-line `## description` shown by `make help`):

- `help` (default) — list targets
- `deps` — `go mod download`, `npm ci` in `frontend/`, `wails3 doctor`
- `dev` — `wails3 dev`
- `build` — `wails3 build EXTRA_LDFLAGS="$(LDFLAGS)"` (output `bin/mergediff`; with `UNIVERSAL=1`, `wails3 task darwin:build:universal`: one macOS binary for arm64 and amd64), then fail if `frontend/dist/index.html` is missing (the binary would have no UI)
- `test` — full test from scratch: `clean`, then `check` with uncached Go tests (`GOTESTFLAGS=-count=1`), then `e2e`. Needs the e2e prerequisites; where there is no display (CI), use `check`.
- `test-backend` — `go test $(GOTESTFLAGS) ./...`
- `vet` — `go vet ./...` and `gofmt -l` (fail if any file listed)
- `format-check` — `npx prettier --check` in `frontend/` on `src/**/*.ts`, `src/styles.css`, `index.html` (Prettier pinned exactly; `.prettierrc`: 120 columns)
- `format` — the same files with `prettier --write`
- `typecheck` — `npx tsc --noEmit` in `frontend/`
- `test-frontend` — `node --test` on `frontend/src/**/*.test.ts`
- `check` — `vet`, `format-check`, `typecheck`, `test-backend`, `test-frontend`
- `e2e` — `build`, then `scripts/e2e/run.sh` (Linux/X11 only; not part of `check`)
- `version` — print the version string the build would embed
- `clean` — remove `bin/`, built files in `frontend/dist` (keep `.gitkeep`) and Wails' task cache `.task/`. The cache must go too: its checksums would otherwise call the frontend build up to date (the committed `dist/.gitkeep` satisfies its output check) and an empty `dist` would be embedded.
- `release` — create and push today's tag. It must, in order, and stop at the first failure:
  1. confirm the current branch is `main`
  2. confirm the working tree is clean: `git status --porcelain` is empty (no `-dirty`; untracked files also fail this step, and the message lists them)
  3. `git fetch origin --tags` and confirm local `main` equals `origin/main`
  4. confirm tag `$(TAG)` does not exist locally or on `origin`
  5. run `make check`
  6. print the tag and commit, then ask `Create and push $(TAG)? [y/N]` (skip the prompt when `YES=1` is set)
  7. `git tag -a $(TAG) -m "Release $(TAG)"` and `git push origin $(TAG)`
  8. print the URL of the Actions run page: `https://github.com/hadi-susanto/mergediff/actions`
- `release-dry-run` — run steps 1–5 and print what would be tagged, without tagging or pushing
  (`release` and `release-dry-run` share steps 1–5 as the internal `release-preflight`
  target, which `make help` does not list)

## Pull request checks (`.github/workflows/ci.yml`)

- Trigger: every pull request into `main`, and every push to `main`. Permissions: `contents: read`. A newer push to a pull request cancels its older run.
- **check** (ubuntu-latest): the same steps as the release workflow's **test** job, without the tag-derived version: install GTK / WebKitGTK, `npm ci`, `make check GOTESTFLAGS=-count=1`. It also installs `zsh` and sets `MERGEDIFF_TEST_ZSH=zsh`, so the shell completion tests run with its bash (5.x) and zsh instead of skipping.
- **completion-macos** (macos-latest): Go only, `go test -count=1 -v -run Completion ./internal/command` with `MERGEDIFF_TEST_BASH=/bin/bash` and `MERGEDIFF_TEST_ZSH=/bin/zsh`, so the completion scripts are tested with macOS's bash 3.2 and zsh (spec 16, D4 / D6). A step fails first if `/bin/bash` is not bash 3, so a runner image change cannot silently drop that coverage; with the variable set, a missing shell fails the test instead of skipping it. It is **not** required by `protected-main`; adding it there is the maintainer's call.
- **completion-windows** (windows-latest): the same tests with Git for Windows' bash (`MERGEDIFF_TEST_BASH=C:\Program Files\Git\bin\bash.exe`), the shell the README recommends on Windows. Not required either.
- The repository ruleset `protected-main` (on the default branch) requires the `check` status from GitHub Actions to pass before a pull request merges, with no bypass, admins included. Renaming the job means updating the ruleset in the same change, or every pull request is blocked.
- `make e2e` needs a display and is not part of it.

## GitHub Actions release workflow (`.github/workflows/release.yml`)

- Trigger: `on: push: tags: ['v[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]']`. Permissions: `contents: write`.
- First step in every job: derive `VERSION_DATE` by stripping the leading `v` from the tag, validate it is a real `YYYY-MM-DD` date, and fail otherwise. Derive `COMMIT` with `git rev-parse --short=7 HEAD`.
- **test** job (ubuntu-latest): Go tests, vet, gofmt check, frontend type-check and frontend tests. The root package imports Wails (cgo), so this job also installs `libgtk-4-dev libwebkitgtk-6.0-dev`; bindings are committed, so it does not need `wails3`.
- Every job that builds or generates bindings installs the `wails3` CLI at the
  version in go.mod.
- **build** job, needs `test`, matrix:
  - `windows-latest` → `windows/amd64`
  - `macos-latest` → `darwin/universal`
  - `ubuntu-latest` → `linux/amd64` (install `libgtk-4-dev libwebkitgtk-6.0-dev` first)
  - Each runs `make build VERSION_DATE=$VERSION_DATE` (macOS adds `UNIVERSAL=1`; so builds use the same Makefile logic as local), then packages the binary as `mergediff_<YYYY-MM-DD>_<os>_<arch>.zip` (`.tar.gz` on Linux) and uploads it as an artifact. The macOS zip holds `mergediff.app` (`wails3 task darwin:create:app:bundle`, `CFBundleShortVersionString`/`CFBundleVersion` set to `YYYY.MM.DD`, ad-hoc signed) instead of the bare binary. Linux also builds `mergediff_<YYYY-MM-DD>_linux_amd64.deb` with `wails3 tool package -format deb` from `build/linux/nfpm/nfpm.yaml` (version `<YYYY-MM-DD>-1`, `/usr/bin/mergediff`, `build/linux/nfpm/mergediff.desktop`, `build/appicon.svg`; `depends` lists the runtime libraries the binary links and must change with them).
- **release** job, needs `build`: downloads all artifacts, generates `SHA256SUMS.txt`, and creates a GitHub Release named `mergediff YYYY-MM-DD (a1b2c3d)` with tag-derived notes (commits since the previous `v*` tag) and all archives attached.
- Pin every third-party action to a specific major version (e.g. `actions/checkout@v4`); verify the current versions before use.
- Code signing / notarization is out of scope for now; mention in the README that macOS users may need to allow the app in Privacy & Security.

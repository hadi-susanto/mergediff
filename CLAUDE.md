# mergediff — Project Instructions for Claude Code

## Goal

Build **mergediff**: a lightweight, cross-platform, open-source **diff and merge tool for everyday code review**, inspired by the JetBrains merge tool: a **3-way merge**, editable **2-way** and **directory** diffs, and windows that read Git directly (a commit, a range of history, two branches, a merge's conflicts) without ever changing commits. It must ship as a small native binary for Windows, macOS and Linux, and work as a Git `mergetool` / `difftool`, including `git difftool -d` (directory diff). `mergediff resolve` lists a stopped merge's conflicts in one window (Feature 2). 2-way diffs are editable, with Load / Save per pane, find / replace and a language picker (Feature 3). Windows open on their first change, and a pane's file path can be copied in several forms (Feature 4), as can the selected file's in the directory diff and the Conflicts window (Feature 5). `F7` twice at a file's last change moves a window opened from a list to the list's next file (Feature 6). `mergediff show` opens one Git commit with the files it changed, each in a read-only diff (Feature 7), `mergediff log` browses a range of history a commit at a time (Feature 8), and `mergediff compare` lists the files that differ between two revisions (Feature 9). Every 2-way diff draws a connector from each change on the left to its place on the right, in the right pane's line-number gutter (Feature 10). Window titles start with what the window shows and end with the app name, `<subject> · <Kind> — mergediff` (Feature 11). `mergediff completion bash|zsh` prints a shell completion script for its commands, options, settings and Git revisions (Feature 12).

## Working rules

- **Always use the Task tool to track progress.** At the start of each phase, break it into tasks; mark each task in progress when you start it and completed when it is done and verified. Never work on something that is not tracked as a task.
- New work comes as a spec, `docs/specs/NN-name.md` (next free number), split into phases or steps. Work **one phase at a time**: do not start the next until the current one's acceptance criteria are met and all tests pass. At the end of each phase, stop and give a short summary of what was done and anything left open. When a feature is done, add it to `docs/history.md` and to "Features" below.
- **Read before you change it:** `docs/architecture.md` (file map, Wails setup, every bound method, sessions, the list windows) before touching `internal/gui`, `internal/session`, a window's frontend or the repository layout; `docs/release.md` before touching `version.go`, the Makefile, `scripts/ci/` or the release workflow; the feature's spec in `docs/specs/` before changing its behaviour. Update those files in the same commit as the change. They are as authoritative as this file. (Specs 01–08 predate them: where one says to update a CLAUDE.md section such as Bound API, the list windows, the file layout or Phases, update `docs/architecture.md` or `docs/history.md` instead.)
- Ask before adding any dependency not listed under "Stack".
- Adding tests is pre-approved and expected: when behaviour changes, add or extend Go tests, frontend `node --test` tests and `scripts/e2e` checks without asking, so dependency upgrades that change behaviour are caught. (New test *dependencies* still need approval.) A check that needs no window belongs in Go or `node --test`, where `make check` and CI run it, not only in `scripts/e2e`.
- `make check` and CI do not run `scripts/e2e` (no display). A phase that changes what a user sees (command-line output, UI text, window behaviour) also runs the e2e scripts covering it (`grep -l` the changed text in `scripts/e2e/` to find them) before its last commit, and updates the stale checks. E2E opens windows and takes the keyboard and mouse: ask the user before each run, and if they defer it, say in the phase summary which scripts are still to run.
- Before using a third-party library, check its current API (docs or source) rather than guessing.
- Never edit generated files (`frontend/bindings/`, `frontend/dist/`, `bin/`).
- Keep code formatted and free of vet / type errors: `gofmt` for Go; Prettier (pinned exactly in `frontend/package.json`, `.prettierrc`: 120 columns, defaults otherwise) for the frontend's `*.ts`, `styles.css` and `index.html`. `make check` checks both; `make format` writes the frontend.
- Make small, focused commits, one per step/completed task, with clear messages. Intermediate commits may have a broken build or failing tests; the **last commit of a phase** must be `gofmt`-clean with all tests green.

## Prerequisites

- Go (latest stable), Node.js LTS + npm
- Wails v3 CLI, pinned to the same version as go.mod:
  `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`, then `wails3 doctor`
- C toolchain for cgo: Xcode command-line tools (macOS), gcc + pkg-config (Linux).
  Windows needs none (Wails on Windows does not use cgo).
- Linux: GTK4 and WebKitGTK 6.0 dev packages (Ubuntu/Debian:
  `libgtk-4-dev libwebkitgtk-6.0-dev`; confirm with `wails3 doctor`)
- `git` 2.11+: used at runtime by `mergediff resolve`, `show`, `log` and `compare` (only), and by tests

## Stack

- **Backend:** Go + Wails **v3.1.0** (pinned; upgrade only on request).
  Default cgo backend on macOS and Linux. The `purego` tag (CGO-free builds) is
  experimental in v3.1.0 and not used; revisit when Wails marks it stable.
- **Frontend:** Vite + TypeScript 5.x, **no UI framework** (vanilla TS); Prettier (dev only, exact version) for formatting
- **Editor:** CodeMirror 6 (`@codemirror/state`, `@codemirror/view`, `@codemirror/language`, `@codemirror/commands`, `@codemirror/search` for find / replace and go to line, plus language packages for syntax highlighting). `@codemirror/merge` may be used for the 2-way view or as reference, but the 3-pane merge view is custom.
- **Frontend tests:** Node's built-in runner (`node --test`, Node 24 type stripping), no test framework dependency. Logic worth testing (chunk tracking, apply/undo) lives in DOM-free modules that import each other with explicit `.ts` extensions and use no TypeScript enums (Node only strips types); they may import types, not values, from `frontend/bindings/`. `@types/node` (pinned to Node 24's major) lets `tsc` type-check the test files.
- **End-to-end tests:** `scripts/e2e/` drives the real window (Linux/X11 only) through AT-SPI (`python3-pyatspi`), XTest (`python3-xlib`) and `wmctrl`: Git mergetool runs, exit codes, file bytes, shortcuts and dialogs. Run with `make e2e`; not part of `make check` or CI (no display). See `scripts/e2e/README.md`.
- **Line and character diff:** `github.com/sergi/go-diff` (diffmatchpatch). Line diff uses its line mode (`DiffLinesToRunes` + `DiffMainRunes`) with `DiffTimeout = 0` so results are exact (a timeout also enables a non-optimal "half-match" shortcut), unless the estimated work, (N+M)·D after the common prefix and suffix, is over 10^9 (~1.4 s at worst; only heavy rewrites of large files): then a 1 s timeout keeps it bounded, the hunks still correct but maybe coarser (`diff.Lines`, `exactBudget`). `github.com/aymanbagabas/go-udiff` was evaluated and rejected: its LCS search is capped at ~50 edits, after which the rest of the file collapses into one huge hunk.

## Repository layout

Full file-by-file map: `docs/architecture.md` ("Repository layout"); keep it
current when adding, moving or removing a file.

```
main.go, version.go, crash.go, devargs.go, console_windows.go   # package main: wiring only (below)
internal/
  cliargs/      # command-line tokenizer → immutable Option
  command/      # Select + one file per command (help, version, settings, diff, scratch, merge, resolve, show, log, compare, completion), Env;
                #   completion/: the shell completion script templates
  config/       # settings registry, TOML config file, flag/file/default layering
  textio/       # reading/writing files, line endings, binary detection, atomic writes
  crash/        # panics in background goroutines → main's crash report
  diff/         # line diff wrapper + character-level diff
  merge/        # diff3 merge engine (testdata/: merge cases)
  dirdiff/      # directory comparison: walk, pair, compare, line stats, progress
  gitexec/      # running git (one runner, errors, version, the working tree), shared by gitconflict and githistory
  gitconflict/  # Git access for `resolve`
  githistory/   # read-only Git history for `show`, `log` and `compare`: a commit, a range, two revisions, two trees' changes, a file at a revision
  session/      # what a window shows: Session interface, one type per kind of window (no Git imports)
    history/    # the Git history windows (show, log, compare)
    conflicts/  # the Conflicts window (resolve)
  gui/          # the window layer, the only internal package importing Wails
  testrepo/     # tests only: a Git repository stopped by a conflicted merge
frontend/src/   # vanilla TS views + DOM-free logic modules (*.test.ts next to them), styles.css
frontend/bindings/, frontend/dist/, bin/        # generated / build output: never edit
scripts/e2e/ (make e2e), scripts/dev/ (sample repositories), scripts/ci/ (release helpers)
testdata/dev/   # samples for make dev / dev-dirdiff (exact bytes: -text)
docs/specs/ (one per feature), docs/mockups/, docs/screenshots/, docs/architecture.md, docs/release.md, docs/history.md
Makefile, Taskfile.yml, build/ (Wails build assets, user-owned; local edits listed in docs/architecture.md)
README.md, GIT.md, SCREENSHOT.md, LICENSE (MIT)
```

Standard Wails v3 layout (`package main` at the root, `wails3 build` via
Taskfile.yml + build/, wrapped by the Makefile). `frontend/dist/.gitkeep` is
committed so `//go:embed all:frontend/dist` compiles before the frontend is
built: `go vet ./...` and `go test ./...` must work on a fresh clone. Wails
has no "quit with code" API: `Quit(code)` stores the code (the first
call's; a later one cannot change it) and closes the window, `gui.Run` returns the session's `ExitCode`, `main` calls `os.Exit`.
Details (dev mode, build-asset edits to re-apply after `wails3 update
build-assets`, the app icon): `docs/architecture.md`, "Wails v3 setup".

Rules for the root `main` package:

- Only startup and wiring: `run(args, env)` parses the arguments
  (`cliargs.Parse`), picks the command (`command.Select`), runs it with the
  real `command.Env` and exits with its code; `report` maps errors to output
  and exit `2`. `Env.OpenWindow` is `gui.Run` with `gui.Options` (embedded
  assets, version, crash hooks). Command logic lives in `internal/command`,
  the window layer in `internal/gui`, not here.
- No diff/merge or window logic lives in the root package.
- `internal/` packages must not import Wails, so they stay testable with plain
  `go test` — except `internal/gui`, the only one that does. It never prints
  or exits: errors and crashes go to `gui.Options` hooks that `main` sets.

## Command-line interface

```
mergediff BASE LOCAL REMOTE -o MERGED    # 3-way merge mode
mergediff BASE LOCAL REMOTE -o MERGED --auto-apply
                                       # same, but non-conflicting changes are applied at startup
mergediff LEFT RIGHT                     # 2-way diff mode (editable)
mergediff LEFTDIR RIGHTDIR               # directory diff (both directories; git difftool -d)
mergediff                                # scratch mode: editable 2-way diff of pasted text
mergediff resolve [--auto-apply] [--] [PATH...]
                                       # Conflicts window for the Git working tree containing the cwd
mergediff show [REV] [-- PATH...]        # one Git commit and the files it changed (read-only)
mergediff log [RANGE] [-n N] [-- PATH...]
                                       # Git history: commits, each one's files (read-only)
mergediff compare A [B] [-- PATH...]     # files differing between two revisions (A..B, A...B too; read-only)
mergediff settings [list | get KEY | set KEY VALUE | unset KEY | path]
                                       # view or change the config file (no window)
mergediff completion bash|zsh            # print a shell completion script (no window)
mergediff help [COMMAND]                 # general usage, or one command's own usage
                                       # (resolve, show, log, compare, settings, completion)
mergediff version                        # same as --version
mergediff --help | --version            # --version prints e.g. "mergediff 2026-11-19 (a1b2c3d)"
```

Every setting with `Flag: true` in the registry is also a flag, valid with any
window mode: `--theme system|light|dark`, `--window-state normal|maximized`
(`--KEY VALUE` or `--KEY=VALUE`).

**Reserved words** — `help`, `version`, `settings`, `resolve`, `show`, `log`, `compare`, `completion` — are
subcommands when they are the first positional argument **before `--`**
(options may come first: `--theme dark settings list` is the settings
command). For a file with such a name, put `--` before the paths (preferred,
options go before it: `mergediff -o M -- help L R`) or write `./help`. A
subcommand handles `--help` / `--version` itself, as its `flags` value
says (`checkFlags`): `settings --help`, `resolve --help`, `show --help`,
`log --help`, `compare --help` and `completion --help` print that command's own usage
(the same text as `help settings`, `help resolve`, …), `version --help` the general one;
`resolve`, `show`, `log`, `compare` and `version` take `--version` (the version), the others reject it. A usage error of one of these commands prints its usage. Without a subcommand `--help` wins, then `--version`, then the
number of paths (3 merge, 2 diff, 0 scratch).

- `resolve` takes `--auto-apply` (passed to every merge window it opens),
  settings flags and `PATH...` limits relative to the cwd; `-o` is a usage
  error.
- `show` takes `[REV]` (one revision, default `HEAD`; a range, an empty
  revision and `^REV` are usage errors), `PATH...` after `--` (relative to
  the cwd) and settings flags; `-o` and `--auto-apply` are usage errors.
- `log` takes `[RANGE]` (`REF`, `A..B`, `A...B`; default `HEAD`), `-n N` /
  `--max-count N` (the only command taking it; every other one rejects it),
  `PATH...` after `--` and settings flags; `-o`, `--auto-apply`, two ranges,
  an empty range, `^REV` and Git's log options (`--graph`, `--author`, …) are usage errors.
- `compare` takes `A [B]` (B defaults to `HEAD`) or `A..B` / `A...B` (an
  empty side is `HEAD`; `...` compares their merge base with B), `PATH...`
  after `--` and settings flags; no revision, three, a range plus a
  revision, `^REV`, `-o`, `--auto-apply` and `-n` are usage errors.
- `settings` rejects `-o`, `--auto-apply`, `--version` and settings flags
  (pointing at `settings set`). `help` takes one topic at most and no
  options (it ignores `--help`; `help --version` is a usage error);
  `version` takes no arguments.
- `completion` takes exactly one shell (`bash`, `zsh`: one per embedded
  template) and rejects every option but `--help`.

Arguments are parsed in two steps, both **before** starting Wails, so bad
arguments print usage and exit without opening a window:

- `internal/cliargs` tokenizes: one flag table (`-o`/`--output`,
  `--auto-apply`, `-n`/`--max-count`, `-h`/`--help`, `-v`/`--version`, the
  registry's settings flags; unknown flags are errors, a new flag is a new table entry), the
  positionals in order, and where `--` was. `Option` is immutable
  (unexported fields, getters return copies). It knows nothing about
  commands.
- `internal/command.Select` picks the command and each command's
  constructor checks its arguments; `Run(env)` does the work. Commands use
  `Env` (stdout/stderr, Getwd, ConfigPath, Version, OpenWindow) instead of
  globals, never import Wails, and live one per file.

Exit codes:

- `0` — merge saved and all conflicts resolved (or diff / directory / scratch window closed normally, or a `settings` command succeeded). `resolve`: no conflicts left within its paths when the window closes (asked from Git, not the UI), or none at start (`mergediff: no conflicts to resolve` on stdout, no window)
- `1` — user cancelled, or closed with unresolved conflicts / unsaved changes; `resolve`: closed with conflicts left
- `2` — usage error or I/O error (message on stderr); `resolve`, `show`, `log`, `compare`: not in a working tree, `git` missing or older than 2.11; `show`, `log`, `compare`: unknown revision; `log`, `compare`: a repository with no commits yet; `compare`: `A...B` with no merge base (`log` with no commits in its range prints `mergediff: no commits to show` and exits `0`)

Two paths that are both directories mean a directory diff; one directory and
one file is a usage error naming which is which (exit `2`). A path that
cannot be read counts as a file, so it is reported as an I/O error.

Git configuration to document (README gives the setup; GIT.md explains
mergetool, difftool and `difftool -d` in detail):

```
git config --global merge.tool mergediff
git config --global mergetool.mergediff.cmd 'mergediff "$BASE" "$LOCAL" "$REMOTE" -o "$MERGED"'
git config --global mergetool.mergediff.trustExitCode true
git config --global diff.tool mergediff
git config --global difftool.mergediff.cmd 'mergediff "$LOCAL" "$REMOTE"'
```

## Versioning and releases

Details (Makefile targets, `make release` steps, the release workflow):
`docs/release.md`. The rules:

- Version `YYYY-MM-DD (short-commit)`, e.g. `2026-11-19 (a1b2c3d)`, injected
  as two ldflags (`main.versionDate`, `main.commit`); release builds take the
  date from the tag, local builds today's UTC date and `HEAD` plus `-dirty`
  when `git status --porcelain` prints anything (untracked files count);
  `unknown` before the first commit; `dev (unknown)` without ldflags. Shown
  by `--version` and at the right of every status bar.
- `.gitignore` must cover everything dev and build steps produce, so a
  normal build never marks the tree dirty.
- Release tags are annotated `vYYYY-MM-DD` on a commit pushed to `main`: one
  release per day, and an existing tag is never moved or overwritten.
  Pushing the tag is the only thing that triggers the release workflow.
- Every third-party action is pinned to a major version; code signing /
  notarization is out of scope.

## Text handling

- Treat input as UTF-8. If a file contains a NUL byte in its first 8 KB, treat it as binary: show an error and exit `2`. Invalid UTF-8 is also an error (exit `2`), because it cannot round-trip through the UI without being corrupted.
- Detect line endings (LF vs CRLF) from LOCAL (fall back to BASE). Normalize to LF internally; write MERGED using the detected style.
- Preserve whether the file ends with a trailing newline.
- A 2-way diff saves each pane in **that file's own** line endings
  (`SaveSide`), via `textio.WriteFileAtomic`: a temporary file in the same
  directory, synced, given the old mode and renamed over the target; a
  symlink is resolved first, so the link stays and its target changes. A
  file changed on disk since it was read or saved (size, then always
  SHA-256: `textio.Stamp`) is not overwritten without `force`.
- Every write of a user's file goes through `textio.ReplaceFile` (the
  temporary-file-and-rename above): diff panes (`WriteFileAtomic`), MERGED
  and a resolve merge's working-tree file (`WriteFile`, which also creates
  a missing file) and `settings set` / `unset` (a symlinked `config.toml`
  stays a link).
- Files opened in a diff window (the command line, a directory entry when
  it opens, Load: `session.readText`) are limited to `textio.MaxOpenSize`
  (5 MB). Merges are not, so a mergetool run never refuses a file.
- A missing BASE (Git passes an empty/nonexistent file for add/add conflicts) is treated as empty.
- `mergediff resolve` lists binary and invalid-UTF-8 files (and symlinks, submodules) instead of failing: they can only be accepted whole. Stage texts are read with `git cat-file --filters`, so they carry the checkout's line endings; a merge window writes the working-tree file in that style.

## Error handling

Use the standard library only (`errors`, `fmt`). No error or stack-trace
libraries; adding one needs approval like any other dependency.

### Returning errors

- Wrap errors when they cross a function or package boundary, saying what was
  being done and with which input:
  `fmt.Errorf("read LOCAL %s: %w", path, err)`. Always use `%w`, never `%v`,
  so `errors.Is` / `errors.As` keep working.
- Don't repeat what the wrapped error already says (`os` errors already
  include the path). Don't start messages with a capital letter or end them
  with punctuation, and don't use words like "failed to" or "error:".
- Name an error (`var ErrBinary = errors.New(...)`) when a caller needs to
  react to it; only then. Callers check it with `errors.Is`, never by matching
  message text.
- Handle each error once: return it **or** log it, not both.
- `internal/` packages return errors and never print, log, call `os.Exit`, or
  panic on bad input. (Exception: `internal/command` writes a command's
  normal output, such as help text or the settings table, to `Env.Stdout`.) Panics are only for programmer bugs (broken invariants).

### Exit codes and user-facing messages

- Commands return `(code, err)`. Only the root `main` package (`report`)
  turns errors into output and exit code `2`:
  - usage errors (`*cliargs.UsageError`, `*command.UsageError`) →
    `mergediff: <message>`, a blank line and the usage text (the command's
    own, e.g. the settings usage, or the general one) + exit `2`
  - I/O, binary (`textio.ErrBinary`), invalid UTF-8 (`textio.ErrNotUTF8`)
    → `mergediff: <wrapped message>` on stderr, exit `2`
- Errors from bound methods reach the frontend as rejected promises.
  The frontend shows the message in a dialog and never fails silently.
  A failed `Save` keeps the window open with the result untouched, so the
  user can retry or cancel. A failure may be only logged when its effect
  is cosmetic (character highlights, the language, the title, the file
  order or next-file notice, the side panel's extra details); the
  `.catch` then says why in a comment. Three failures show in place,
  in the status bar, instead of a dialog: comparing the texts again
  (while typing, `F5`), refreshing a saved file's row in the directory
  diff (`DirRecheck`) and switching to the next file (`SwitchFile`, also
  in its notice; spec 08). When the frontend cannot tell whether
  something is unsaved or edited (a failed `UnsavedEntries`,
  `OpenChildren`, `Edited`), it asks, as if it were.

### Panics

- `main()` defers a recover handler, and `gui.Run` sets
  `application.Options.PanicHandler` (panics in bound methods) and
  `ErrorHandler` (fatal Wails errors) to call `gui.Options.OnPanic` /
  `OnFatal`, which `main` sets. (Wails v3.1.0 recovers bound-method panics
  itself and turns them into a rejected promise, and exits with `1` after a
  fatal error; without the hooks the app would keep running, or look
  "cancelled" to Git.) They write the panic value and stack trace to stderr **and** to a
  crash log (`<os.UserCacheDir()>/mergediff/crash-<timestamp>-<pid>.log`,
  never overwritten, because a GUI app may have no visible stderr), then
  exit `2`. Only the first crash is reported (`crashes` in `crash.go`); a
  panic in another goroutine meanwhile waits for that exit.
- Goroutines we start (the directory comparison, worker pools) use
  `crash.Go` or `defer crash.Guard()` (`internal/crash`): their panics go
  to the handler `main` installs, with the same report and exit `2`.
- Never recover a panic just to continue; it always ends the program after
  reporting.

### Tests

- Test error paths with `errors.Is` / `errors.As`, not message strings,
  except where the message itself is the contract (e.g. that it includes the
  file path).

## Merge engine (Go)

Data model, serialized to the frontend as JSON:

```go
type ChunkKind string

const (
	Unchanged  ChunkKind = "unchanged"
	LocalOnly  ChunkKind = "local"
	RemoteOnly ChunkKind = "remote"
	BothSame   ChunkKind = "both"
	Conflict   ChunkKind = "conflict"
)

type Range struct {
	Start int `json:"start"` // 0-based line index
	End   int `json:"end"`   // exclusive
}

type Chunk struct {
	Kind   ChunkKind `json:"kind"`
	Base   Range     `json:"base"`
	Local  Range     `json:"local"`
	Remote Range     `json:"remote"`
}
```

Algorithm (classic diff3):

1. Compute line diffs base→local and base→remote.
2. Walk the base and find stable regions where neither side changed the base lines.
3. Between stable regions, classify the unstable region:
   - only local changed → `LocalOnly`
   - only remote changed → `RemoteOnly`
   - both changed to identical text → `BothSame`
   - otherwise → `Conflict`
4. Return chunks covering all three files completely and in order (no gaps, no overlaps).

Initial result text: the **base** text, with nothing applied (as in JetBrains). Non-conflicting changes are applied by the user with the "Apply non-conflicting changes" button (see UI specification), or automatically at startup when `--auto-apply` is passed. Conflict regions always start with the base text.

The engine also exposes a helper that returns the text produced by applying every `LocalOnly`, `RemoteOnly` and `BothSame` chunk (optionally only one side's), used by tests and by `--auto-apply`.

Character-level diff: for paired changed lines, return spans of inserted/deleted characters; merge tiny spans (< 3 chars apart) to avoid noisy highlighting.

## Settings (`internal/config`)

- One registry, `config.Registry`: each `Setting` has a key, a one-line doc,
  a default, its allowed values and whether it is also a command-line flag.
  Loading, validation, `mergediff settings`, the flags, the usage text and
  the bound `Settings` all follow it. **Adding a setting = adding a registry entry**
  (plus a typed accessor on `Config` if Go code reads it).
- Current settings: `theme` (`system` | `light` | `dark`) and `window-state`
  (`normal` | `maximized`).
- Config file: TOML (`github.com/BurntSushi/toml`) at
  `<os.UserConfigDir()>/mergediff/config.toml`, flat top-level keys equal to
  the flag names. A missing file means defaults. Unknown keys, bad values and
  syntax errors are errors (exit `2`, message names the file).
- Precedence: flag, then file, then default. The config is read only when a
  window opens, so `--help` / `--version` work with a broken file.
- `settings set` / `unset` edit the file line by line (comments and other
  lines are kept), validate the result, and write atomically.
- Theme: the frontend sets `data-theme` on `<html>` (`theme.ts`); `styles.css`
  keys dark colours on `:root[data-theme="dark"]`. The native title bar
  follows on Windows and macOS; Wails v3.1.0 has no Linux option.

## Bound API (`internal/gui`)

Every bound method, the sessions' behaviour (next file, copy path, saving
and loading, resolve, directory diff, editable diffs, scratch) and the close
guard are in `docs/architecture.md`, "Bound API". The invariants:

- `Windows` (`registry.go`) is the Wails service; its exported methods are in
  `api.go` (shared), `api_dir.go`, `api_resolve.go`, `api_history.go` and
  `nav.go` (next file). Each one that acts on a window takes
  `ctx context.Context` first and acts on the **calling window's** session
  (`ctx.Value(application.WindowKey)`), never another window's (only
  `CharDiffs`, `Compare` and `Version` take none). A window is registered before it is created.
- `internal/gui` imports no Git package (`gitexec`, `gitconflict`,
  `githistory`): the Git windows' sessions live in `session/history` and
  `session/conflicts`, and the generic layer (registry, nav, children,
  close) reaches them only through `session` interfaces (`Parent`, the
  capability table in `docs/architecture.md`).
- The **main window** decides the exit code (`sess.ExitCode(code, quit)`) and
  closing it ends the app. **Child windows** (`openChild(parent, key, sess)`)
  are one per key and parent, their exit code is ignored, and closing a
  window closes the windows it opened. A list's file window can switch to
  another file (`SwitchFile`): its session and key change under its lock.
- Wails delivers custom events to every window, so per-window events carry
  the window name (`events.go`, e.g. `mergediff:close-requested:<name>`).
- A call the window's kind of session does not serve returns an error
  wrapping `errWrongMode` (`as[T]`); the frontend never makes one.
- `internal/session`: the `Session` interface (`View`, `ExitCode`) and one
  type per kind of window; `View` (`view.go`) is the JSON `LoadSession`
  returns. Adding a bound method means regenerating the bindings
  (`wails3 generate bindings`) and listing it in `docs/architecture.md`.
- Git runs only through `gitexec.Run`: `git -C <top> -c core.quotepath=off
  -c log.showSignature=false -c log.follow=false --literal-pathspecs …` with
  `LC_ALL=C` (user settings that would change parsed output are pinned).
  `internal/gitconflict`'s only writes:
  `checkout --ours|--theirs`, `add`, `rm`, and writing a merged file. `Sides`
  is the only place that knows the rebase swap.
- Close guard: merge, file diff and every list window (directory diff,
  Conflicts, Show, Log, Compare) call `GuardClose(true)` and run their own close flow; an unacknowledged close
  request lets the next close through after 2 s, so a window never gets
  stuck behind a broken frontend.

## UI specification

### Design reference

`docs/mockups/mergediff-mockup-light.png` and `docs/mockups/mergediff-mockup-dark.png` are a **visual reference** for the first version of the 3-way merge window (newer parts, such as the status-bar language picker, the search bar and the diff panes' header buttons, are not in them; the copy-path control has its own `mergediff-copy-path-*` mockups, and the 2-way diff's connectors `mergediff-diff-connectors-*`), not a pixel-exact implementation target: follow their overall layout and colour scheme, but the text in this file is authoritative wherever they differ. The mockups show:

- **Title bar:** `<subject> · <Kind> — mergediff`, e.g. `main.go · Merge — mergediff` (the mockups still show the old `mergediff — <file name>`; `docs/architecture.md`, "Window titles").
- **Toolbar**, left to right: "✦ Apply non-conflicting changes" with a `▾` dropdown in the same control, `↑` / `↓` previous / next change, previous / next conflict buttons (**required**, though not drawn in the mockup), a red "N conflict(s) left" pill; on the far right, `Cancel` (outlined) and `Save` (filled, primary).
- **Pane headers:** `Local (yours) · <label>`, `Result · editable`, `Remote (theirs) · <label>`. The branch names in the mockup are illustrative: Git's mergetool does not pass branch names, so `<label>` is the file name. A merge window opened from `mergediff resolve` knows them and shows the branch names.
- **Gutter strips** between the panes hold the chunk buttons, aligned with the chunk's first line: `× »` on the Local→Result strip, `« ×` on the Result→Remote strip. The same strips host the SVG connectors (Phase 5).
- **Highlighting:** whole-line background in the chunk colour (blue = modified, red = conflict) in all three panes, with character-level changes in a stronger shade of the same colour. Line numbers in every pane.
- **Status bar:** left `N changes · N non-conflicting · N conflict(s)`; right `<Language> · <LF|CRLF> · UTF-8 · mergediff <version>`.
- **Themes:** light (warm off-white chrome, white editors) and dark (near-black chrome and editors), selected from the system theme unless the `theme` setting overrides it.

### Layout and behaviour

Layout (merge mode): **Local (read-only) | Result (editable) | Remote (read-only)**, with titles showing file names. Diff mode and scratch mode: two editable panes (docs/architecture.md, "Editable diffs"); Show changes: two read-only panes.

Colors (light and dark variants, follow the system theme or the `theme` setting):

- added: green, modified: blue, deleted: gray, conflict: red
- character-level changes: a stronger shade of the chunk color
- resolved chunks: faded

Gutter actions on each non-unchanged chunk:

- Local pane: `>>` apply local change to result, `×` ignore
- Remote pane: `<<` apply remote change to result, `×` ignore
- For conflicts, applying one side then the other inserts both (local first)
- Once a chunk is applied or ignored on both sides, it is resolved and its buttons disappear

Toolbar:

- **"Apply non-conflicting changes"** button (merge mode only), shown prominently at the left of the toolbar:
  - Main click applies every unresolved `LocalOnly`, `RemoteOnly` and `BothSame` chunk to the result in one step.
  - A small dropdown arrow beside it offers "From Local only" and "From Remote only", which apply just that side's non-conflicting chunks.
  - Conflicts are never touched. Chunks the user already applied or ignored are skipped.
  - The whole action is a **single undo step** (one CodeMirror transaction), so `Ctrl/Cmd+Z` reverts it at once.
  - Applied chunks become resolved: highlights fade and their gutter buttons disappear.
  - The button is disabled when no unresolved non-conflicting chunks remain, and its tooltip shows how many it would apply (e.g. "Apply 12 non-conflicting changes").
  - Applying chunks must use their **current** mapped positions in the result, so it works correctly after the user has edited the result.
- Previous / next change, previous / next conflict
- Counter: "N conflicts left"
- Save, Cancel

Keyboard shortcuts:

- `Ctrl/Cmd+S` save (diff: the focused pane)
- `F7` / `Shift+F7` next / previous change; at the last / first change of a file opened from a list, a notice names the list's next / previous file for 3 s, and pressing again while it is shown switches the window to it (below). A held key's repeats move through changes and search matches only: they never offer or switch to the next file, open list files, or repeat other shortcuts
- `Ctrl/Cmd+Shift+A` apply all non-conflicting changes
- `Esc` cancel (with confirmation if there are unsaved edits); not in scratch mode; yields to an open search bar, go-to-line dialog, language menu or copy-path menu
- `F5` compare again (diff, scratch) or read the list again (Conflicts, Log, Compare); `Ctrl/Cmd+Enter` does the same where it has no action of its own (the Log window opens the selected commit)
- `Ctrl+Shift+C` / `Cmd+Shift+C` copy the target pane's file name (merge: Result); `Ctrl+Alt+Shift+C` / `Cmd+Option+Shift+C` open its copy-path menu (`↑` / `↓` / `Home` / `End` over enabled rows, `Enter` or `1`–`9` copy, `Esc` closes). `Ctrl/Cmd+C` stays the editor's copy.
- Search, by OS (`keys.ts` `keyAction`, the platform injected): find `Ctrl+F` / `Cmd+F`; replace `Ctrl+H`, `Ctrl+R` / `Cmd+R`, `Cmd+Option+F`; next / previous `F3` / `Shift+F3` / `Cmd+G` / `Cmd+Shift+G`; go to line `Ctrl+G` / `Cmd+L`. They act on the focused pane, or the last one clicked. In the list windows `Ctrl/Cmd+F` focuses the filter (Log: the focused side's).

Behavior:

- **Chunk tracking:** store chunk positions in the Result editor in a CodeMirror `StateField` and map them through every transaction (`ChangeSet.mapPos` / `RangeSet.map`) so they stay correct while the user types.
- **Scroll sync:** chunk-aligned. Inside an unchanged region scroll 1:1; inside a changed region scroll proportionally to each side's chunk height, so matching chunks stay aligned.
- **Connectors:** an SVG draws a filled curve from each chunk to its place in the other pane: in a merge, from each side's chunk to its position in the Result (in the strips between the panes); in a 2-way diff, from each left chunk to its place on the right (in the right pane's line-number gutter, under its numbers, no strip; only while the panes show their comparison: an edit clears them until the next one). Redraw on scroll, resize and edit, throttled with `requestAnimationFrame` (`connectorlayer.ts`).
- Saving with unresolved conflicts asks for confirmation. Closing with unsaved changes asks for confirmation.
- Syntax highlighting chosen by `session.DetectLanguage` (file name, names without extension such as `Dockerfile`, then the first line: shebang, `<?xml`, `<?php`, `<!DOCTYPE html`); plain text if unknown. The status bar's language picker overrides it for the window.
- **Opening lands on the first change:** a diff (files, directory-diff child, Show changes) puts the caret and focus in the right pane at the first change, scrolled to the centre (also after Load, where focus stays in the loaded pane; never after comparing again); a merge puts the caret in Result at the first unresolved conflict, else the first change (`nav.ts` `landing`). `F7` continues with the next change.
- **Next / previous file** (`fileedge.ts`, `nextfile.ts`, `listnav.ts`): in a file window opened from a list (a directory-diff child, a merge from the Conflicts window, a Show or Compare file window), `F7` / `↓` with no change left (`Shift+F7` / `↑` before the first) shows "Press F7 again to go to the next file: <name>" under the button (`notice.ts`, 3 s; any other key, click or edit closes it, a modifier alone does not). A second press while it is shown settles unsaved edits (Save / Discard / Cancel; a merge's Save keeps its confirmations), calls `SwitchFile` and reloads the page, landing on the first change (the last with `?land=last`: `diffnav.ts` `land`, a merge's `nav.ts` `landingLast`). The ↑ / ↓ buttons stay enabled without changes in such a window.
- **Copy path:** a `⧉` / `▾` control right after the title of both diff panes (not scratch) and of a merge's Result (`copymenu.ts`): `⧉` copies the file name, `▾` opens the menu of `CopyChoices`, each row with its label and the text it copies (shortened in the middle) or its reason. A copy shows a `Copied: …` notice for 1.5 s (`notice.ts`). Every pane header is at least 31 px tall (as one with buttons), so a merge's Result lines stay aligned with its sides.
- Must stay responsive for files up to ~10,000 lines.

### List windows

The directory diff (`dirview.ts`), the Conflicts window (`resolveview.ts`)
and the Show, Log and Compare windows (`changelist.ts`, `logview.ts`) build
their file list with `listwindow.ts` (`makeListPanel`: `filelist.ts` /
`filelist-core.ts` for virtual rows, grouping and keys, `filterbar.ts`, the
filter keys, Esc and closing); the Log window's commits are a
`commitlist.ts`. Their behaviour is in `docs/architecture.md`, "List
windows", and specs 01 / 02 / 09–11, with the mockups
`docs/mockups/mergediff-dir-{diff,merge}{,-grouped}-*.png` as visual
reference (colours follow the theme tokens).

## Features

Phases 1–6 built the merge engine, the 2-way diff and 3-pane merge
windows, navigation, polish and packaging; then, one spec each (all done;
`docs/history.md` has every step):

- Feature 1 — Directory diff (`docs/specs/01-directory-diff.md`)
- Feature 2 — Resolve conflicts (`docs/specs/02-resolve-conflicts.md`)
- Refactor 1 — Command line (`docs/specs/03-refactor.md`)
- Refactor 2 — GUI and typed sessions (`docs/specs/04-refactor-gui.md`)
- Feature 3 — Editing and search (`docs/specs/05-editing-and-search.md`)
- Feature 4 — First change and copy path (`docs/specs/06-first-change-and-copy-path.md`)
- Feature 5 — Copy path in lists (`docs/specs/07-copy-path-in-lists.md`)
- Feature 6 — Next / previous file (`docs/specs/08-next-file.md`)
- Feature 7 — Show a commit (`docs/specs/09-git-show.md`)
- Feature 8 — Browse history (`docs/specs/10-git-log.md`)
- Feature 9 — Compare two revisions (`docs/specs/11-git-compare.md`)
- Fixes 1 — Bug fixes from the 2026-12-07 review (`docs/specs/12-bug-fixes.md`)
- Refactor 3 — Boundaries (`docs/specs/13-refactor-boundaries.md`)
- Feature 10 — Connectors in 2-way diffs (`docs/specs/14-connectors-in-diffs.md`)
- Feature 11 — Readable window titles (`docs/specs/15-window-titles.md`)
- Feature 12 — Shell completion (`docs/specs/16-shell-completion.md`)

## Useful commands

```
make dev                 # run with hot reload
make dev-resolve         # the Conflicts window on a fresh conflicted sample repository
make dev-dirdiff         # the directory diff of testdata/dev/dirdiff
make dev-difftool        # a real git difftool -d (wails3 dev) on a fresh sample repository
make dev-show            # mergediff show on a fresh sample repository with history (REV=v1)
make dev-log             # mergediff log on a fresh repository of ~300 commits (RANGE=…)
make dev-compare         # mergediff compare main...feature/checkout-session on it (A=… B=… DOTS=..)
make build               # production binary in bin/
make check               # vet + gofmt + type-check + Go and frontend tests
make test                # clean, check (uncached), then e2e — the full run
make version             # show the version string that would be embedded
make release-dry-run     # verify everything is ready for today's release
make release             # tag vYYYY-MM-DD and push → triggers the release workflow
```

## Out of scope (for now)

mergediff is a diff and merge tool that reads Git directly to make everyday code review easier. Its Git features only read: they never create, change or rewrite commits, refs, the index or the working tree. The exception is `resolve`, which is part of merging: it writes the resolved files and runs only `checkout --ours/--theirs`, `add` and `rm`, and it never commits. A feature that writes to the repository in any other way is out of scope.

Also out of scope: binary/image diff, ignore-whitespace options, encodings other than UTF-8, editing a merge's Local and Remote panes, Save As for scratch text. `resolve` never continues or aborts a merge and never resolves submodules. In the directory diff: copying between sides, ignore patterns, a nested tree view, three-way directory merge. `mergediff show`, `log` and `compare` run only Git's read commands (`rev-parse`, `log`, `rev-list`, `merge-base`, `symbolic-ref`, `diff-tree`, `cat-file`, `hash-object` on stdin); they do not show combined diffs of merges, the working tree or index as a side, or a bare repository.

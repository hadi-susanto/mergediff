# Feature 11 — Readable window titles

> **Status: DONE (2026-12-09).** Split from the combined connectors-and-titles spec on 2026-12-09 (the connectors are `14-connectors-in-diffs.md`). The title scheme and kind names were approved 2026-12-07; D4 was confirmed 2026-12-09. See "As built" at the end.

Instructions for Claude Code. Read this file together with `CLAUDE.md` and `docs/architecture.md`; everything in them (working rules, error handling, tests, versioning) still applies. Where this file and they disagree, this file wins, and you update them to match as part of the work (Phase 2).

## Goal

Window titles that start with what the window shows. Today every title starts with `mergediff — `, so taskbars, Alt+Tab and window lists (which cut titles at the end) show a row of identical prefixes. The new format puts the subject first and the app name last: `<subject> · <Kind> — mergediff`.

## Before you start

1. **Use the Task tool to track progress.** At the start of each phase, break it into tasks; mark each task in progress when you start it and completed when it is done and verified.
2. **Branch:** `feature/window-titles`, from an up-to-date `main`. The first commit adds this spec. Do not merge the branch yourself.
3. **Commits:** one small commit per step. The **last commit of each phase** is `gofmt`-clean with `make check` green; `make e2e` runs only when the maintainer says so (it opens windows).
4. **No new dependency.**
5. One phase at a time; stop at the end of each with a short summary.
6. This spec and `14-connectors-in-diffs.md` are independent and may merge in either order. Whichever merges second rebases onto the other: if the connectors' new e2e check is already on `main`, convert its title matches to the new format with the rest; if this spec merged first, the connectors' check is written with the new titles.

## Phase 1 — Window titles

**Format:** `<subject> · <Kind> — mergediff`. The subject names what the window shows, most specific first; the kind is one word; ` — mergediff` ends every title. Scratch mode has no subject: `Scratch — mergediff`.

| Window | Title |
|---|---|
| Merge (mergetool, command line) | `<MERGED base name> · Merge` |
| Diff, both base names equal | `<name> · Diff` |
| Diff, base names differ | `<left> ↔ <right> · Diff` |
| Scratch | `Scratch` |
| Directory diff | `<left dir base> ↔ <right dir base> · Folders` (one name when both bases are equal) |
| Directory-diff child | `<relative path> · Diff` |
| Conflicts (`resolve`) | `<repo> · Conflicts` |
| Conflicts → merge window | `<path> · Merge` |
| Conflicts → changes window | `<path> · Changes` |
| Show | `<short> · <repo> · Commit` |
| Log | `<repo> · History`, or `<range> · <repo> · History` when a range other than the default `HEAD` was given |
| Compare | `<A> ↔ <B> · <repo> · Compare` (names as typed, shortened in the middle as today) |
| A file window of Show / Log / Compare | `<path> @ <rev> · Diff` (`<rev>` as today's title part: the short hash, or `<A> ↔ <B>` for Compare) |

(All rows end with ` — mergediff`.)

1. **One place for the format.** Each session's `View.Title` becomes `<subject> · <Kind>` (scratch: `Scratch`); `gui.windowTitle` appends ` — mergediff` (`internal/gui/options.go`). The frontend gets the same suffix from one DOM-free helper (e.g. `windowTitle(title)` in `util.ts`) used by `main.ts` for `document.title` and by the directory diff's `setTitle`. Kind names are constants in `internal/session` (one list), not repeated string literals.
2. **Titles that change.** `SwitchFile` already sets the new title through `windowTitle` (`gui/nav.go`): it follows. After Load, `diffview` sets `<left> ↔ <right>` today even when the names are equal: it builds the subject with the same rule as Go's `diffTitle` (one name when equal) plus ` · Diff`; a `node --test` case pins the rule, and a Go test pins `diffTitle`, so the two stay in step.
3. **e2e.** Every script matches titles by their `mergediff — ` prefix (`ui.py` `require_focus`, `lib.sh` `app_windows`, `focus` / `titled` calls; about 110 places in about 25 scripts). Change `require_focus` and `app_windows` to the ` — mergediff` suffix, and the titles in the scripts to the new format. Keep `app_windows`' process check: a browser tab can end with ` — mergediff` too.
4. **Tests.** Go: a table test over every session constructor's `View.Title` (the table above, by kind); `windowTitle`. Frontend: the helper and the Load title.

**Acceptance:** `make check` green; every window in the table shows its new title (`make dev`, `dev-dirdiff`, `dev-resolve`, `dev-show`, `dev-log`, `dev-compare`, scratch); a directory-diff child that switches file with F7 shows the new file's title.

## Phase 2 — Docs

- `CLAUDE.md`: "Design reference" title bar line (`<subject> · <Kind> — mergediff`; the mockups still show the old format); Goal and Features (Feature 11).
- `docs/architecture.md`: every `Title …` line (directory diff, Show, Log, Compare, Conflicts), the e2e title convention.
- `scripts/e2e/README.md`: titles end with ` — mergediff`.
- `docs/history.md`: a "Feature 11" entry. This file's status and "As built".

**Acceptance:** `make check` green; docs updated as above.

## Decisions (all confirmed)

- **D4 (Git's difftool names, confirmed 2026-12-09):** `git difftool -d` passes temporary folders named `left` and `right`, so its title reads `left ↔ right · Folders`, and a plain `git difftool` shows Git's temporary file name on the left. Accept both as they are (the subject still comes first), rather than guessing names from Git's environment.
- **D5 (window kind names, approved 2026-12-07):** as in the table: Merge, Diff, Scratch, Folders, Conflicts, Changes, Commit, History, Compare.

(The numbering continues from the combined spec's D1–D6: D1–D3 and D6 belong to `14-connectors-in-diffs.md`.)

## Finishing

1. Before the PR: `git fetch && git rebase origin/main`, `make check`; `make e2e` when the maintainer says so.
2. Push and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed), with the summary of both phases as its description.
3. **Stop.** Do not merge the PR yourself.

## As built

- Go: `internal/session/title.go` holds `Title(kind, subject...)`, the `Kind*` constants and `PairName`, which replaces `diffTitle` (the directory diff uses it too). `PairName` makes a relative path absolute first, so `mergediff . ../other` names the real folder, not `.`. `gui.windowTitle` appends ` — mergediff`.
- The directory diff's title comes from Go (`StartDirDiff`); the frontend never sets it, so only the diff's title after Load goes through `util.ts` (`diffTitle`, `pairName`); `main.ts` uses `windowTitle` for `document.title`.
- Log: `mergediff log HEAD` is titled like `mergediff log` (`<repo> · History`); a long range is shortened in the middle, as Compare's names are.
- e2e: `lib.sh` `app_windows` and `ui.py` `require_focus` match the ` — mergediff` ending (the process check stays); `ui.py`'s `window_origin` / `find_window` match a part of the title, as `wmctrl` does, so the Conflicts window is found by `· Conflicts — mergediff`. The connectors' check (already on `main`) was converted with the rest. `make e2e` green on WebKitGTK (X11).

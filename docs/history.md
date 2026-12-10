<!-- Moved from CLAUDE.md. -->

# History: phases and features

How mergediff was built, phase by phase, then one feature or refactor at a
time (each with its spec in docs/specs/). Moved from CLAUDE.md; kept as a
record, not as instructions. Each phase ended with its acceptance criteria
met, tests green, and a summary.

## Phase 1 — Merge engine (Go only, no GUI)

- `internal/textio`, `internal/diff`, `internal/merge` with table-driven tests.
- At least 15 test cases in `testdata/`: no changes, one-side edits, identical edits on both sides, overlapping conflicts, adjacent edits, insert at start/end, delete everything, empty base, CRLF input, no trailing newline.
- A comparison test that runs `git merge-file -p --diff3` on each case and checks the conflict regions agree with our chunk classification (skip the test if `git` is not installed).
- **Accept:** `go test ./...` and `go vet ./...` pass.

## Phase 2 — Wails skeleton, CLI and 2-way diff

- Wails v3 project in the root layout described in docs/architecture.md, "Wails v3 setup", with the vanilla-ts template's frontend setup; CLI parsing and exit codes as specified.
- 2-way read-only diff view with line highlighting.
- Basic Makefile (`help`, `deps`, `dev`, `build`, `test`, `vet`, `typecheck`, `check`, `version`, `clean`) and `version.go` with ldflags injection, so `--version` works from the start.
- **Accept:** `mergediff a.txt b.txt` opens a window showing highlighted differences; bad arguments print usage and exit `2`; `make dev` and `make build` both work; `go test ./...` and `go vet ./...` pass from the repo root, including on a fresh clone before the frontend is built.

## Phase 3 — 3-pane merge view

- Three panes, chunk highlighting, gutter accept/ignore, chunk tracking through edits, conflict counter, save and cancel with correct exit codes, line ending preservation.
- "Apply non-conflicting changes" button with its Local-only / Remote-only dropdown, and the `--auto-apply` flag.
- **Accept:** works end-to-end as a Git mergetool on a real conflicting merge; the result file is correct and Git sees the right exit code. Clicking "Apply non-conflicting changes" produces the same text as the engine's helper, leaves conflicts as base text, and is fully reverted by a single undo — including after the user has edited the result first.

## Phase 4 — Navigation and precision

- Chunk-aligned scroll sync, character-level highlights, previous/next navigation, keyboard shortcuts.
- Character spans are widened to whole words when they cut through a word (e.g. `[sampl]e` → `[sample]`, `[aft]er` → `[after]`), in `internal/diff`, with tests.
- **Accept:** scrolling keeps matching chunks aligned on a file with chunks of very different heights; all shortcuts work.

## Phase 5 — Polish

- SVG connectors, light/dark themes, syntax highlighting by extension, confirmation dialogs, performance check on a 10,000-line file.
- **Accept:** no visible lag when scrolling or editing the large file.

## Phase 6 — Packaging and docs

- `version.go` and ldflags injection as described in docs/release.md.
- Makefile with all required targets, and the release workflow as specified.
- README with installation, usage, Git configuration, the release process (`make release`), and a screenshots placeholder (the mockups can stand in until real screenshots exist). License: MIT (`LICENSE` at the repo root); mention it in the README.
- **Accept:** `make build` produces a binary whose `--version` prints `YYYY-MM-DD (short-commit)`; `make release-dry-run` passes on a clean `main` and fails with clear messages on a dirty tree, another branch, or an existing tag; the workflow file passes `actionlint` (if available) and its tag filter matches `v2026-11-19` but not `v1.0.0`.

Note: the Makefile's `build`, `test`, `check` and `version` targets are useful earlier, so create a basic Makefile in Phase 2 and extend it here.

## Feature 1 — Directory diff (docs/specs/01-directory-diff.md, done)

1. Per-window sessions (`Windows`, child windows), no visible change.
2. `internal/dirdiff` and the CLI (`mergediff LEFTDIR RIGHTDIR`).
3. Directory window (flat list), opening files in child windows, background
   comparison with progress, line counts after the list.
4. Filter, chips, Show unchanged, Group by directory, keys, virtual
   scrolling, the 20,000-file budget.
5. e2e (`scripts/e2e/dirdiff.sh`, including `git difftool -d`; the
   20,000-file timing in `perf.sh`), README, GIT.md, this file.

## Feature 2 — Resolve conflicts (docs/specs/02-resolve-conflicts.md, done)

1. `internal/gitconflict`: repository, unmerged list, kinds and states,
   stages, accept, operation and labels, the rebase swap.
2. `mergediff resolve`, the resolve session and the Conflicts window (list,
   filter, grouping, multi-select, Accept with confirmation), `make
   dev-resolve`, `scripts/e2e/resolve.sh`.
3. Merge… and Show changes in child windows, locks, the unsaved-edits
   guard, "edited since Git stopped", the all-resolved banner.
4. Full e2e, README / SCREENSHOT.md, GIT.md, this file.

## Refactor 1 — Command line (docs/specs/03-refactor.md, done)

1. `scripts/e2e/cli.sh` pinning the command line before the change;
   `internal/cliargs` (tokenizer, immutable `Option`).
2. `internal/command`: `Command`, `Env`, `UsageError`, exit codes; Help,
   Version, Settings, Diff (files or directories), Scratch, Merge, Resolve;
   `Select`. `internal/testrepo`.
3. `main.go` runs through cliargs and command; `cli.go` and
   `settings_cmd.go` removed; `help` / `version` subcommands and reserved
   words in cli.sh, README, the usage text and this file.

## Refactor 2 — GUI and typed sessions (docs/specs/04-refactor-gui.md, done)

1. `app.go` / `windows.go` / `runGUI` moved to `internal/gui` (`Run`,
   `Options` crash hooks, files by role); bound methods use the session
   directly, the per-window state is the unexported `window`.
2. `internal/session`: `View` (`Text`, `Merge` parts, general names), the
   `Session` interface (`View`, `ExitCode`) and one type per kind of
   window; `command` opens them, `gui` type-checks bound calls
   (`errWrongMode`).
3. This file. (Also: `settings.sh`'s startup-flash checks match the exact
   toolbar colours, so they no longer depend on the GTK theme.)

## Feature 3 — Editing and search (docs/specs/05-editing-and-search.md, done)

1. Find / replace and go to line (`@codemirror/search`, per-OS keys in
   `keys.ts`), `search.sh`.
2. `session.DetectLanguage`, the status-bar language picker
   (`langnames.ts`, `langmenu.ts`), `language.sh`.
3. Editable diff panes: `textio.WriteFileAtomic` / `Stamp`, `SaveSide`
   with error codes, per-pane Save and `●`, compare while typing
   (`recompare.ts`), Save / Discard / Cancel on close, the directory list
   row refreshed after a save (`DirRecheck`) and its close guard
   (`UnsavedEntries`), `diffedit.sh`.
4. Load per pane (`OpenSide`, `OpenFile` with the system dialog,
   `docload.ts`), `load.sh`.
5. README, GIT.md, this file.

## Feature 4 — First change and copy path (docs/specs/06-first-change-and-copy-path.md, done)

1. Windows open on their first change (`nav.ts` `landing`, `diffview.ts`
   `land`, `merge.ts`), `firstchange.sh`.
2. Copy path: `session.CopyChoices` (`copypath.go`), the bound
   `CopyChoices`, `notice.ts`, `copymenu.ts` / `copypath.ts`, the copy
   shortcuts in `keys.ts`, `copypath.sh`.
3. README, SCREENSHOT.md (new copy-path screenshots), this file.

## Feature 5 — Copy path in lists (docs/specs/07-copy-path-in-lists.md, done)

1. `make dev-dirdiff`, `make dev-difftool` (`scripts/dev/difftool-repo.sh`),
   `RowCopyChoices` (`copypath.go`: `entryChoices`, `conflictChoices`) and
   its binding.
2. `copymenu.ts` floating menu, `FileList` `afterName`, `rowcopy.ts` in
   `dirview.ts` and `resolveview.ts`, `copylists.sh`.
3. README, SCREENSHOT.md, this file.

## Feature 6 — Next / previous file (docs/specs/08-next-file.md, done)

1. `nav.go`: `SetNavOrder`, `adjacent`, `AdjacentFile`, `SwitchFile`
   (directory entries and merges), the window's session behind a lock,
   `child-switched`, events with data, bindings.
2. `nextfile.ts`, `notice.ts` close on input, `listnav.ts` in both lists,
   `fileedge.ts` in `diffview.ts` and `merge.ts` (`saveResult` without
   quitting, `landingLast`), `nextfile.sh`.
3. README, GIT.md, this file.

## Feature 7 — Show a commit (docs/specs/09-git-show.md, done)

1. `internal/gitexec` out of `gitconflict` (runner, errors, version,
   working tree; `gitconflict` keeps its names and tests), `testrepo.History`.
2. `internal/githistory`: `Resolve`, `Message`, `Changes`, `RootChanges`,
   `Content`, `Sizes`, with a test that the repository is unchanged.
3. `ShowSession`, the `revision` copy kind, `command.Show`, the bound
   methods (`ShowCommit`, `CommitChanges`, `OpenCommitFile`), `commit:`
   child windows in the close flow and next file, bindings.
4. `show-core.ts`, `showview.ts`, the renamed and tag tokens,
   `history-repo.sh`, `make dev-show`.
5. `show.sh`, cli.sh cases; README, GIT.md, CLAUDE.md, this file.

## Feature 8 — Browse history (docs/specs/10-git-log.md, done)

1. `githistory`: `ParseRange` (`REF`, `A..B`, `A...B`, an unborn `HEAD`),
   `Commits` (a page), `Count`; `testrepo.Empty`, `testrepo.Linear`.
2. `LogSession` (pages, background count, a `ShowSession` per listed commit,
   `ShowFor`, `Refresh`); `StartShow` split into `newShowSession`.
3. Bound methods (`LogInfo`, `Commits`, `LogCount`, `LogCommit`,
   `LogChanges`, `OpenLogFile`, `OpenLogShow`, `LogRowCopyChoices`,
   `RefreshLog`), `logfile:` and `show:` child windows, bindings.
4. `showview.ts` split into `commitpanel.ts` and `changelist.ts`.
5. `-n` / `--max-count` in `cliargs` (log only), `command.Log` with
   `logUsage`; `keys.ts`: Ctrl/Cmd+Enter is `submit`.
6. `log-core.ts`, `commitlist.ts`, `logview.ts`, styles; `log-repo.sh`,
   `make dev-log`.
7. `log.sh`, cli.sh cases; README, GIT.md, CLAUDE.md, architecture, this
   file, screenshots.

## Feature 9 — Compare two revisions (docs/specs/11-git-compare.md, done)

1. `testrepo.CrissCross` (two merge bases, an unrelated root).
2. `githistory`: `ParseCompare` (`ErrNoMergeBase`, the first of several
   merge bases), `Ahead`; `tip` shares `side` with it.
3. `ShowSession`'s list and file opening split into `describeChanges` and
   `openGitFile`; `StartLog` into `newLogSession`; `RevCompareSession`.
4. Bound methods (`RevCompareInfo`, `RevCounts`, `RevChanges`,
   `OpenRevFile`, `OpenRevLog`, `ReloadRevCompare`), `compare:` (next file)
   and `log:` child windows, bindings.
5. `command.Compare` with `compareUsage`, the reserved word.
6. `compare-core.ts`, `compareview.ts` (the counts a live region), styles;
   `changelist.ts` takes the empty text.
7. `log-repo.sh`'s `feature/checkout-session`, `make dev-compare`.
8. `compare.sh`, cli.sh cases; README, GIT.md, CLAUDE.md, architecture,
   this file, screenshots.

## Closing a list asks while its windows are open (no spec)

Closing the directory diff or the Conflicts window (Close, `Esc`, the
window's close button) used to ask only when a child window had unsaved
edits, so one stray `Esc` closed every open file. It now also asks while
any child window is open.

1. `OpenChildren` (`api.go`, `Windows.openWindows`) and its binding.
2. `listClose` (`listwindow.ts`) asks with `openWindowsText` (`util.ts`)
   when nothing is unsaved but a child is open; `dirview.ts`,
   `resolveview.ts`, `main.ts` wiring.
3. `dirdiff.sh`, `nextfile.sh`; this file, docs/architecture.md, README,
   GIT.md.

## Fixes 1 — Bug fixes from the 2026-12-07 review (docs/specs/12-bug-fixes.md, done)

One commit per item, each with a test that failed first:

1. Git boundary and file safety: `gitexec.Run` pins `log.showSignature`
   and `log.follow` (B1, B2); a half-written new file is removed (B3);
   `Stamp.Unchanged` always hashes (B4); short hashes are Git's `%h` / `%p`
   (B5); `mergeBases` tells "none" from a failure (B6); one revision check
   for `show`, `log`, `compare` (`show ""` / `log ""` are usage errors, B7).
2. Lifecycle: `Quit` keeps the first exit code (B8); a child created after
   its parent closed is closed (B9); `gitexec.Run` takes a context and
   sessions with background counts implement `Close` (B10); a failed Log
   reload keeps the list, reads run outside the lock (B11); only the first
   crash is reported (B12); `Operation` cached by state files, `Edited`
   reads stages once (B13).
3. Closing and saving: `closeflow.ts` (`CloseFlow`: Cancel after Save
   keeps exit 0, B14; `mayCloseList`: asks when the backend cannot tell,
   B16); accept asks when edits could not be checked (B15); failures shown
   or commented, `errorMessage` in dialogs (B17); a diff pane saves one at
   a time (`exclusive`, B18).
4. Stale replies: `ListedFiles` (Log and Show open the listed commit's
   file, B19); `loadAllCount` and End without repeats (B20); `newestWins`
   for the language (B21); `Recompare.now` waits for its run (B22);
   `PathCache` and a select delay in the Conflicts panel (B23); the bound
   `CharDiffs` replaces `CharDiff` (B24); strip buttons kept across draws
   (B25); the commit list's menu, frames and kept selection (B26).
5. CLAUDE.md, docs/architecture.md, this file; `mergetool.sh` and
   `log.sh` checks.

## Refactor 3 — Boundaries (docs/specs/13-refactor-boundaries.md, done)

1. Commands and Git: one flag check (`rejectFlags`), one Git runner and
   repository (`gitexec.Repo`, `BatchCheck`, `Filtered`), errors and
   sizes in one place.
2. Sessions and gui: `internal/gui` imports no Git package; the Git
   windows' sessions moved to `session/history` and `session/conflicts`;
   child windows from one table (`childKinds`, `session.Parent`); bound
   methods split by window (`api.go`, `api_dir.go`, `api_resolve.go`,
   `api_history.go`).
3. Diff and merge frontend: shared save, file-edge, menu and dialog code
   (`diffedit.ts`, `fileedge.ts`, `menu.ts`, `dialogs.ts`), the diff view
   split (`diffcompare.ts`, `diffnav.ts`, `toolbar.ts`), `backend.ts`;
   merge+diffview+main 25 % shorter.
4. List windows: `statuscols.ts`, one filter pipeline, `makeListPanel`,
   `changeListWindow`, `statusBar`, `CommitPager`; dead code removed; the
   five list windows 23 % shorter.
5. Prettier (pinned 3.10.1, 120 columns, `make format` / `format-check`),
   stale comments.
6. Docs and positioning: a diff and merge tool for everyday code review
   that reads Git and never changes commits (README, GIT.md, CLAUDE.md's
   Goal and scope rule).

## Feature 10 — Connectors in 2-way diffs (docs/specs/14-connectors-in-diffs.md, done)

1. Spec and mockups: the connectors live in the right pane's line-number
   gutter, under its numbers, not in a strip between the panes (D6).
2. Gutter check in headless Chrome: an SVG behind transparent gutters
   failed (sideways-scrolled text showed through); an SVG inside
   `.cm-gutters` works.
3. `connectorlayer.ts` (`ConnectorLayer`): the drawing split from the
   merge-only parts; `ButtonStrip` uses it, unchanged; `isVisible` takes
   the top of the visible part.
4. `diffBands` / `shownBands` (`highlight.ts`), with tests.
5. `diffconnectors.ts`, `Comparison`'s `redraw` hook, `pane-connected`
   styles; a hidden "N connectors" status.
6. `scripts/e2e/connectors.sh`; CLAUDE.md, architecture, this file.

## Feature 11 — Readable window titles (docs/specs/15-window-titles.md, done)

1. Spec, split from the connectors (spec 14).
2. Go: `session.Title` and the `Kind*` names build every `View.Title` as
   `<subject> · <Kind>`; `session.PairName` (was `diffTitle`) names a pair
   of files or folders once when equal; `gui.windowTitle` appends
   ` — mergediff`. Table tests per window kind.
3. Frontend: `windowTitle`, `pairName`, `diffTitle` (`util.ts`) for
   `document.title` and the title after Load.
4. e2e: windows matched by the ` — mergediff` ending; every script's
   titles converted.
5. CLAUDE.md, architecture, the e2e README, this file.

## Feature 12 — Shell completion (docs/specs/16-shell-completion.md, done)

1. Spec (revision 3, decisions D1–D10; D10 revised: no `-o nospace`).
2. `cliargs`: one flag table, `Flags()` lists it.
3. `command`: each subcommand's `flags` is a package variable and also says
   what `--help` / `--version` do (`checkFlags`, `accepts`);
   `help --version` became a usage error.
4. `mergediff completion bash`: reserved word, help topic, embedded
   template filled from the commands' own data; bash script (bash 3.2+,
   no bash-completion needed, unsafe ref names quoted).
5. bash behaviour tests (93 cases, bash 4+ and 3.2 paths); CI job
   `completion-macos` with macOS's `/bin/bash` 3.2.
6. zsh script (`#compdef`, `$fpath` or sourced after compinit) and its
   tests through a pseudo-terminal (`zsh/zpty`), in CI with Ubuntu's zsh
   and macOS's `/bin/zsh`.
7. README "Shell completion", the Git aliases' completion hint (D2) in
   README and GIT.md, CLAUDE.md, architecture, docs/release.md, this file.

## Fixes 2 — Pre-release review (2026-12-10, no spec)

A read-only review of docs vs code, redundancy, complexity and data
structures before the first release; its bugs and doc gaps fixed here, the
refactoring suggestions left for later.

1. An IME Enter in a list filter stays in the filter (`filterToList`
   checks `isComposing`; the Log window uses it instead of its own copy).
2. `Windows.closed` lists a window's children and forgets it in one
   critical section, so a child created meanwhile is never left open.
3. `DirDiffSession.Rechecks` drops a saved file's line counts still
   waiting for `DirStats`, which overwrote the fresh ones in the list.
4. A failed commit count in the Log window is logged; CLAUDE.md names the
   three failures shown in the status bar instead of a dialog.
5. Docs match the code: CLAUDE.md, architecture.md (file map, bound API,
   close guard, next file, list windows), README and usage exit codes,
   release.md (`UNIVERSAL=1`), spec status lines, code comments.

# Fixes 1 — Bug fixes from the 2026-12-07 review

> **Status: DONE (revision 2, 2026-12-07; see "As built"). `make check`, `make e2e` and the manual checks of Phases 2–4 pass.** First of two specs from the code review of 2026-12-07 (branch `feature/git-compare` @ `714eea7`); the second is `docs/specs/13-refactor-boundaries.md`, which starts after this one is merged.

Instructions for Claude Code. Read this file together with `CLAUDE.md` and `docs/architecture.md`; everything in `CLAUDE.md` still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match (Phase 5).

## Goal

Fix the defects the review found: the ones that change what Git or the user sees (a wrong exit code, an edit overwritten without asking, a window that opens the wrong file, history commands failing on common Git settings), and the stability gaps behind them (failure paths that fall open, races between a slow reply and a newer action, Git processes that cannot be stopped).

No new features and no refactoring beyond what a fix needs; duplication and structure are spec 13's.

## Rules for this spec

- **Test first.** Each item starts with a test that fails on the current code: Go test, `node --test` on a DOM-free module, or an `scripts/e2e` check where only the real window shows it. If an item cannot be reproduced, do not fix it blind: drop it and say why under "As built".
- A fix that needs logic out of a DOM module (`logview.ts`, `merge.ts`, …) to test it moves only that logic into the matching `-core.ts` / DOM-free module; the wider extraction waits for spec 13.
- Item numbers (B1 …) are referenced in commit messages: `fix(B14): merge Cancel after Save keeps exit 0`.

## Behaviour changes

Visible to users, all deliberate:

- `mergediff show ""` and `mergediff log ""` are usage errors (they silently meant `HEAD`), as `compare ""` already is (B7).
- When the app cannot tell whether there are unsaved edits (a backend call failed), it asks instead of closing or overwriting (B15, B16).
- Failures that were only logged to the console show a dialog or a status-bar message (B17).
- The Log window shows "Loading…" in the file list between selecting a commit and its files arriving (B19).

Everything else only removes wrong behaviour.

## Items

### Go — Git boundary and file safety (Phase 1)

**B1. History commands break on `log.showSignature=true`.** `githistory` parses `git log` output; with that setting Git prints a signature line before each record (`history.go:92,128`, `log.go:109`), so `show`, `log` and `compare` fail with `unexpected commit record` and a commit message can start with the signature text. Only `gitconflict.commitSummary` passes `--no-show-signature`.
Fix: `gitexec.Run` (`git.go:79`) adds `-c log.showSignature=false` to its fixed options, next to `core.quotepath=off`; the per-call `--no-show-signature` in `gitconflict/operation.go:209` goes.
Test: a `githistory` test that sets `log.showSignature=true` in the repository's config, with an SSH-signed commit if `ssh-keygen` is available (skip otherwise) and an unsigned one ("No signature"); `Resolve`, `ParseRange`, `Log`, `Message` all clean.

**B2. `log.follow=true` makes the Log count disagree with its list.** With one PATH, `git log` follows renames but `rev-list --count` does not.
Fix: `-c log.follow=false` in `gitexec.Run`'s fixed options. Document both pinned settings in the `gitexec` package doc and in `docs/architecture.md`.
Test: a repository with a renamed file, `log.follow=true`, one PATH: `Count` equals `len(Log)`.

**B3. A new file can be left half-written.** `textio/write.go:197` `createFile` (used when MERGED or a resolve merge's working-tree file does not exist) leaves the file behind when Write, Sync or Close fails, though `ReplaceFile`'s doc promises nothing is left.
Fix: on any error after `OpenFile`, close and `os.Remove(path)`. Make the doc say what happens for both paths.
Test: a seam (an unexported `writeData` func variable, or a writer that fails) makes the write fail; the path does not exist afterwards.

**B4. An outside edit can be missed and overwritten.** `Stamp.Unchanged` (`write.go:94`) treats equal size and mtime as unchanged without hashing. On filesystems with coarse timestamps (FAT/exFAT 2 s, HFS+ 1 s, some network mounts) a same-size edit within one tick is missed, and Save overwrites it without `force`. The comment at `:54` says "the change cannot be missed".
Fix (decision D1): always compare the SHA-256. Diff files are at most 5 MB (`MaxOpenSize`), so this costs milliseconds. Merges have no limit but check once per Save. Fix the comments.
Test: write the same size with the mtime set back to the stamp's (`os.Chtimes`); `Unchanged` reports false.

**B5. Seven-character short hashes can be ambiguous.** `githistory/history.go:118` cuts the hash to 7. The copied `<short>:<path>` ("Path at revision"), titles and tooltips can then name two objects in a large repository. `gitconflict` already uses `rev-parse --short`.
Fix: add `%h` to `commitFormat`; `Commit.Short` is Git's abbreviation. Every other hand-cut short hash uses it or `rev-parse --short`: `session/show.go:333`, `gui/registry.go:642`, `gitconflict/operation.go:218`.
Test: with `core.abbrev=12`, `Commit.Short` has 12 characters.

**B6. `merge-base` errors are swallowed.** `githistory/log.go:59` (`ParseRange`) ignores any error, so a real failure turns `A...B` into the union of both histories. `compare.go:52-57` reports every failure with empty output as `ErrNoMergeBase`.
Fix: one `mergeBases(a, b)` helper. Exit status 1 with no output means no merge base, found with `errors.As` to `*exec.ExitError` through `gitexec.Error`. Every other error is returned, wrapped.
Test: unrelated histories still give `ErrNoMergeBase`; a forced failure (a corrupt object, or a fake git executable from `gitexec` tests) gives a wrapped error, not an empty base.

**B7. Revision arguments are checked differently per command.** `show` rejects a range with `strings.Contains(rev, "..")` (`command/show.go:79`), while `compare` uses `githistory.SplitRange`. `show ""` and `log ""` silently become `HEAD` (`show.go:82`, `log.go:91`); `compare ""` is a usage error.
Fix: one validator in `internal/command` used by `show`, `log` and `compare`. It rejects an empty revision and `^REV`, and recognises ranges with `SplitRange`. The messages stay as they are, plus "empty revision".
Test: command tests for `show ""`, `log ""`, `show A..B`, `show A...B`.

### Go — lifecycle and concurrency (Phase 2)

**B8. A Save can end with exit 1 (Go side of B14).** `window.Quit` (`gui/window.go:55`) overwrites `exitCode` on every call. A second `Quit(1)` after `Quit(0)` therefore turns a saved, resolved merge into "cancelled" for Git (`trustExitCode`).
Fix: once `quitted` is set, `Quit` keeps the first code and only closes again.
Test: `gui` test: `Quit(0)` then `Quit(1)` gives `ExitCode` 0.

**B9. A child window can outlive its parent.** `openChild` registers the child, unlocks, then `create()` sets its handle (`registry.go:140-142`). `closed(parent)` skips children whose handle is still nil (`:601-607`). If a non-main parent closes in that gap (a Show window opened from a Log, a Log opened from a Compare), the child stays open with no parent.
Fix: in `create()`, after setting the handle and under the lock, check that the parent is still registered. If it is not, close the new window.
Test: registry test with fake handles. Register a child, close its parent before `create`, then run `create`; the child is closed.

**B10. Git calls cannot be stopped.** `gitexec.Run` uses `exec.Command` with no context.
- Every `Refresh` / `Reload` (`F5`) of a Log or Compare window starts another background `rev-list --count` without stopping the last one (`session/log.go:158`, `revcompare.go:134`).
- Closing a child Log window leaves its count running.

Fix:
- `gitexec.Run` takes a `context.Context` and uses `exec.CommandContext`, with `cmd.WaitDelay` so a killed git cannot hang on its pipes.
- Sessions that start background git work get a per-session context. They implement an optional `interface{ Close() }`, which `Windows.closed` calls after removing the window.
- A reload cancels the previous count before starting the next.
- Callers without a lifecycle pass `context.Background()`.

Test: `session` tests. Reload twice: the first count's context is cancelled. `Close` cancels a running count. `gui` test: `closed` calls `Close` once.

**B11. A failed Log reload leaves mixed state, and `Commits` blocks the window.** `LogSession.reload` (`session/log.go:142-154`) clears the list and caches before loading. If loading fails, the window keeps the new range, an empty list and the old range's count. `Commits` (`:201`) holds `s.mu` while reading up to 20,000 commits, which blocks `LogCommit`, `LogChanges` and `Count`.
Fix: build the new state in local variables and swap it in under the lock, as `RevCompareSession.Reload` does; on error nothing changes. Read pages outside the lock and append under it, with a generation check so a page read before a reload is dropped.
Test: a reload that fails (an unknown range) leaves the old list, count and range. A `Commits` in flight does not block `LogCommit` (race detector on).

**B12. Crash reports can interleave or overwrite each other.** `reportCrash` (`crash.go:24`) is not serialised. When several dirdiff workers panic together, their stderr reports interleave, and logs written in the same millisecond share a name.
Fix: the handler `main` installs reports the first panic only (`sync.Once`) and then exits. Later panics block until the exit. The log file name gets the PID and the nanosecond time, opened with `O_EXCL`.
Test: a root-package test. Two goroutines call the handler (exit stubbed): one report, one file.

**B13. The resolve window runs many git processes per click.**
- `rs.repo.Operation()` (`gitconflict/operation.go:59`: `rev-parse --git-path`, `symbolic-ref`, `name-rev`, the last slow on large repositories) runs on every `Conflicts`, `MergeCounts` (each row selection), `Merge`, `Changes`, `Edited` and `Accept`.
- `Edited` reads each stage twice (`edited.go:46` and `:114`) and runs `git config` (`conflictStyle`, `:148`) once per file.
- `classify` / `readBlobs` (`conflicts.go:156,239`) read every stage blob whole only to sniff it for binary content.

Fix:
- `ResolveSession` caches the operation's labels: branch names and short hashes cannot change while Git is stopped. Only the kind is detected again, which needs file stats alone.
- `remerge` takes the stage bytes it was given.
- `Repo` reads `merge.conflictStyle` once.
- `classify` keeps reading whole blobs. Merges have no size limit (CLAUDE.md), so a large text conflict must still open a merge window. Measure it on `make dev-resolve` with a 5 MB conflicted file, and stream only the first `SniffLen` bytes if the cost shows (decision D4).

Test:
- The existing `gitconflict` scenario tests stay green.
- A counting fake git executable, or a `gitexec` hook, shows `MergeCounts` runs no `name-rev` after the first call, and `Edited([p])` reads each stage once.

### Frontend — closing, saving and exit codes (Phase 3)

**B14. Cancel after Save can make Git see "cancelled" (frontend side of B8).** In `merge.ts:280`, `cancel()` checks neither `closing` nor `saving`. `Esc` or Cancel right after a successful Save, or while a Save is still in flight, calls `quit(EXIT_CANCEL)`.
Fix: `cancel()` returns at once while `closing` or `saving`. A failed `quit` resets `closing` and shows an error, so Save is not stuck (B17).
Test: `merge.sh`-style e2e check: Save then `Esc` immediately, exit 0. The guard logic moves into a DOM-free `closeflow.ts` with `node --test` tests (Save then Cancel, Cancel during Save, Quit rejected).

**B15. Accept can overwrite hand edits without asking.** In `resolveview.ts:326`, a failed `backend.edited()` becomes `[]`. For one file `confirmText(1, side, 0)` returns `null`, so the accept goes ahead with no question even if the file was edited.
Fix: when `edited()` fails, treat every target as edited (`touched = paths`), so the question is always asked.
Test: `resolve-core` test of the decision: failed check → question shown. Move the "touched" decision into `resolve-core.ts`.

**B16. Closing a list can close unsaved child windows.** `listClose` (`listwindow.ts:34,40`) turns a failed `unsaved()` or `open()` into `[]` and quits. Child diff or merge windows with unsaved edits then close without a question. This affects all five list windows.
Fix (decision D2): when either call fails, ask "Windows opened from this list may have unsaved edits. Close anyway?" (Close / Keep open).
Test: `node --test` on `listClose` with stub backends: rejection → question, Keep open → no quit.

**B17. Silent failures.** CLAUDE.md says a rejected bound call shows a dialog and never fails silently. These only log to the console:

| Where | Call | Fix |
|---|---|---|
| `main.ts:73-77` | `Window.Name` / `GuardClose` | dialog: the close button would skip the unsaved prompt |
| `main.ts:80` / `merge.ts:384` | `Quit` | dialog; reset `closing` (B14) |
| `dirview.ts:363` | `DirRecheck` | status-bar message "Could not refresh <name>" |
| `dirview.ts:434` | `DirStats` | the Lines column shows `?` with the error as its tooltip, instead of `…` forever |
| `fileedge.ts:82`, `diffview.ts:465` | `AdjacentFile`, `CharDiff` | stay console-only; add a comment saying why (cosmetic) |
| `main.ts:57,62` | `onChildSwitched`, `SetDirty` | stay console-only, commented |

Also: `${err}` in user-facing messages (`merge.ts:242`, `main.ts:140`, `showview.ts:76,130`) becomes `errorMessage(err)`, so dialogs do not start with `Error:`.
Test: e2e where reachable; otherwise review.

**B18. A double-clicked Save in a diff sends two `SaveSide` calls.** The per-pane `save` in `diffview.ts` has no re-entrancy guard; the merge window's `saveResult` has one.
Fix: a per-pane `saving` flag, as in merge.
Test: covered by the `closeflow.ts` / diffedit test, or an e2e double `Ctrl+S`.

### Frontend — stale replies and races (Phase 4)

**B19. The Log window can open or copy the wrong commit's file.** `choose()` (`logview.ts:295`) sets `selected` at once. The file list keeps the old commit's files until the new ones arrive (120 ms delay + two calls, or forever if one fails). Meanwhile `open` / `rowCopyChoices` (`:136-139`) send the new hash with an old path. `parentChosen` (`:318`) sets `parent` without checking the ticket. `showview.ts:257,317-320` has the same `parent` problem.
Fix:
- `setChanges` stores the `{hash, parent}` the rows belong to. `open` and `rowCopyChoices` use that, not `selected` / `parent`.
- `choose()` clears the list to "Loading…".
- `parentChosen` returns when its ticket is stale.
- If loading fails, the list says so, not the old files.

Test: move the "which commit do these rows belong to" state into `log-core.ts`; `node --test` for select-then-open before the reply, a failed load, and a stale parent click.

**B20. Holding End repeats "load all".** `loadAll` (`logview.ts:257-266`) does not re-check `done` after waiting for `busy`. End (`commitlist.ts:371`) has no `e.repeat` guard, so each repeat queues a request with a count that can be ≤ 0.
Fix: `if (done) return` after the wait and in each step; End ignores repeats; never request a count ≤ 0.
Test: `node --test` on the paging logic (moved into `log-core.ts` as far as this fix needs).

**B21. The language picker can apply a stale choice.** `setLanguage` (`panes.ts:98-106`) has no sequencing. Picking Python (dynamic import pending) then Plain text applies Python last. The startup `apply(text.language)` (`main.ts:91-107`) can likewise override a quick user pick or Load's detected language.
Fix: a generation counter in `setLanguage`; a result for an older request is dropped.
Test: `node --test` with a delayed loader.

**B22. After Load, the window may not land on the first change.** `RecompareScheduler.now()` (`recompare.ts:70-104`) only sets `asked` and returns when a run is already going. So `await recompare.now()` in `load()` (`diffview.ts:293`) can return before the loaded text is compared: no landing, and the status says "Loaded X" with no summary.
Fix: `now()` returns a promise that settles when a run started after the call finishes.
Test: extend `recompare.test.ts`: `now()` during a run resolves only after the follow-up run.

**B23. Moving through the Conflicts list sends a burst of backend calls.** `updatePanel` (`resolveview.ts:218-243`) calls `edited([path])` and `counts(path)` (a full merge) on every selection change. Holding ↓ sends one pair per row, and a path whose reply is still in flight is asked again.
Fix: debounce with the Log window's `SELECT_DELAY_MS`, and record a pending entry in the caches before the call.
Test: `node --test` on the cache/debounce helper in `resolve-core.ts`.

**B24. Character highlights: one IPC call per chunk, all or nothing.** `merge.ts:85-105` and `diffview.ts:480-500` call `CharDiff` once per chunk with `Promise.all`, again after every automatic recompare (300 ms after typing). Stale calls are not cancelled, and one failure leaves the whole pane without marks.
Fix (decision D3): a bound `CharDiffs(pairs) [][]diff.Span` that diffs a batch in one call. The frontend sends one batch per pane and generation, and drops the result if the generation moved on. Keep `CharDiff` while anything uses it, then remove it.
Test: Go test for `CharDiffs`. Frontend: an existing `perf` / chunk test, or a new one, for one call per pane.

**B25. Strip buttons are rebuilt on every scroll frame.** `gutter.ts:206-246` recreates every button and its listeners on each draw. A click whose mousedown and mouseup straddle a redraw is lost, and keyboard focus on a strip button is dropped.
Fix: keep buttons keyed by chunk index and side, reposition them, and add or remove only the ones that change.
Test: e2e: a button keeps focus while scrolling (AT-SPI focused name before/after). A `node --test` on the keyed diff of button sets if it is split out.

**B26. Commit list: menu, render and scroll.**
- The commit copy menu is not closed on scroll (`commitlist.ts:189`).
- `render()` runs on every scroll event with no `requestAnimationFrame`, and every `paint()` rebuilds `.cl-extra` (`:189,318-325`).
- `setRows` (`:196`) does not bring the kept selection into view after the filter clears.

Fix: close the menu on scroll; throttle with rAF as `filelist.ts:291` does; reveal the selection in `setRows`.
Test: e2e `log.sh`: filter, select, clear the filter; the selected row is showing.

### Docs and end-to-end (Phase 5)

- `scripts/e2e`: the checks named above. `make e2e` steals focus: ask the maintainer before running it.
- `docs/architecture.md`:
  - `gitexec`'s pinned config and contexts;
  - `Session.Close`;
  - `Quit` keeps the first code;
  - the resolve caches;
  - `CharDiffs` in "Bound API".
- `CLAUDE.md`: the bound API invariants (`Quit` keeps the first code) and Error handling (which failures are console-only and why).
- `docs/history.md`: a "Fixes 1" entry. This file's status and "As built".

## Phases

Each item is one commit (test + fix), unless two items share a test. Intermediate commits may fail. The **last commit of each phase** is `gofmt`-clean with `make check` green.

### Phase 1 — Go: Git boundary and file safety

B1–B7. **Acceptance:** `make check` green; `show`, `log` and `compare` work on `make dev-log`'s repository with `log.showSignature=true` and `log.follow=true` set in it (a manual check).

### Phase 2 — Go: lifecycle and concurrency

B8–B13. **Acceptance:**
- `make check` green, `go test -race ./internal/...` green.
- Pressing `F5` ten times in `make dev-log` leaves at most one `git rev-list` running (`pgrep -c -f 'rev-list --count'`).
- Selecting rows in `make dev-resolve` runs no `name-rev` after the first.

### Phase 3 — Frontend: closing, saving and exit codes

B14–B18 (and B8's e2e check). **Acceptance:** `make check` green; `make e2e` green (with permission); Save-then-Esc exits 0 in a real `git mergetool` run.

### Phase 4 — Frontend: stale replies and races

B19–B26. **Acceptance:** `make check` and `make e2e` green; manual check in `make dev-log` (fast ↑/↓ then Enter opens the selected commit's file), `make dev-resolve` (holding ↓ stays smooth) and a 10,000-line `make dev` diff (strip buttons clickable while scrolling).

### Phase 5 — Docs

**Acceptance:** `make check` green; docs updated as above.

## As built

Differences from the text above:

- **B5:** `gui`'s `shortHash` stays. It only names windows in a close question ("3f2a1b9:src/a.go is still open") and is never copied; the hash is not at hand there without a git call. Everything that is copied or shown as a label uses Git's `%h` / `%p` (`Commit.ParentShorts` is new).
- **B6:** git merge-base also exits 1 when it cannot read an object, but then says so on stderr. So "no merge base" is exit 1 with nothing on stdout or stderr. The test deletes the merge base's parent object: the tips still resolve, but merge-base cannot finish.
- **B10:** `gitexec.Run` takes the context, as the spec says. `Repo.Git` / `GitIn` keep their signatures and use `context.Background()`, and `Repo.GitContext` is new. Only `Count` / `Ahead` take a context, because they are the only long background calls. A Log `Count` waiting across a reload follows the new count instead of returning the cancelled one. The manual check found one gap: closing the **main** Log window left its count's git running. `Quit` ends Wails without a closing event per window, and the process exited before `exec.CommandContext` killed git. `gui.Run` now closes the open sessions after `wails.Run` returns (`Windows.shutdown`), and `Close` waits for the count to return.
- **B11:** the "Commits does not block LogCommit" half is covered by the race detector, not by a dedicated test. The spec's "unknown range" failure already left the old state alone, because the range was resolved before anything was cleared. The test instead makes `git log` fail half way (a missing object).
- **B12:** a `crasher` type in `crash.go` (`crashes`) is the one path for main's recover, the crash handler and the GUI hooks. Its `wait` blocks later callers until the exit.
- **B13:** the operation is cached on `gitconflict.Repo`, not on `ResolveSession`. It is the same lifetime (one Repo per session), and Repo is where `Operation` lives. The cache key is the contents of `HEAD`, `MERGE_HEAD`, `CHERRY_PICK_HEAD`, `REVERT_HEAD`, `REBASE_HEAD` and a rebase directory's `head-name`, `onto`, `orig-head` and `applying`. D4, measured: listing a conflict of a ~5 MB file took 40–70 ms, so blobs are still read whole.
- **B14 / B16:** both close flows are in a new DOM-free `closeflow.ts`. `quit` (main.ts) now returns whether it worked, and shows the error itself.
- **B15:** with `edited` unknown, `confirmText` asks with its own wording ("Could not check whether this file was edited…"). Claiming the file was edited could be false.
- **B17:** `DirRecheck` failures go to the status bar's left side; `DirStats` failures show `?` with a tooltip. The console-only `.catch`es carry a comment saying why. `ENTRY_SAVED` / `CONFLICTS_CHANGED` listeners fail only when `Window.Name` fails, and `guardClose` already reports that.
- **B19:** `ListedFiles` (show-core.ts) serves both the Log and the Show window. A failed load also puts its message in the list.
- **B23:** the cache is `PathCache` (resolve-core.ts). The delay reuses the Log window's `SELECT_DELAY_MS`.
- **B24:** no frontend test counts calls (painting lives in the DOM modules). There is one `charDiffs` call per pane by construction, and the Go test covers `CharDiffs`.
- **B25:** no e2e check. AT-SPI cannot tell a moved button from a rebuilt one, and focusing a strip button by clicking also applies or ignores its change. The manual check covered it instead.
- **Manual checks:** scripted with the e2e helpers (a git wrapper on `PATH` that logs and slows chosen commands; not committed). All passed:
  - F5 ×10 leaves one count running, and closing the window leaves none (B10).
  - A fast ↓ then → Enter shows "Loading…" and opens nothing; once the files arrive, Enter opens the selected commit's file (B19).
  - Rows selected after the first run no `name-rev` (B13).
  - Eight quick ↓ read one row's stages (B23).
  - In a 10,000-line merge, a press on a strip button, a scroll of Result and back, then the release still applies the change (B25).
- **e2e:** `make e2e` passed, including the new `mergetool.sh` (Save then Esc exits 0) and `log.sh` (the kept selection is in view after the filter is cleared) checks.

## Finishing

1. Branch `fix/review-2026-12`, created from an up-to-date `main` after Feature 9 is merged. Before the PR: `git fetch && git rebase origin/main`, `make check`.
2. Push and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed), with the summary of all phases as its description.
3. **Stop.** Do not merge the PR yourself.

## Decisions (confirmed 2026-12-07)

- **D1 (B4):** `Stamp.Unchanged` always compares the SHA-256. Git's "racy" rule was rejected as more code for a weaker guarantee.
- **D2 (B16):** when a list cannot tell whether a child has unsaved edits, it asks a generic question (Close / Keep open). It does not refuse to close.
- **D3 (B24):** a new bound method `CharDiffs` (batch), one call per pane per comparison. `CharDiff` is removed once nothing uses it.
- **D4 (B13):** stage blobs are still read whole to sniff for binary content. Measure first, and stream only the first `SniffLen` bytes if listing a 5 MB conflict takes over 200 ms.
- **D5 (B7):** `show ""` and `log ""` are usage errors (exit `2`), as `compare ""` is.

## Out of scope

Refactoring beyond what a fix needs (spec 13), new features, Prettier or other new tooling, changing `make e2e` itself, the Wails window leak workaround (`release_linux.go`).

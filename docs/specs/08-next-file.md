# Feature 6 — Next / previous file with F7 / Shift+F7

> **Status: DRAFT (revision 2, 2026-12-03).** Revision 2: the maintainer
> confirmed the open decisions (Show changes stays out, the notice lasts
> 3 s, files open elsewhere are skipped, switching reloads the page).
> Builds on Feature 4 (docs/specs/06-first-change-and-copy-path.md, #9:
> `notice.ts`, landing on the first change) and Feature 5
> (docs/specs/07-copy-path-in-lists.md, #10: the list windows' copy control,
> which must keep working after a switch).

Instructions for Claude Code. Read this file together with `CLAUDE.md`; everything in `CLAUDE.md` (working rules, error handling, tests, versioning) still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match as part of the work (see Phase 3).

## Goal

As in JetBrains: in a file window opened from a list, pressing `F7` at the **last** change shows a short floating notice, "Press F7 again to go to the next file: `<name>`". Pressing `F7` again **while the notice is shown** replaces the window's content with the next file from the list, landing on its first change. `Shift+F7` at the first change does the same backwards.

"The list" is the directory diff's file list or the Conflicts window's list, **in the order the user currently sees it** (filter, chips, grouping, folded groups).

## Before you start

1. **Use the Task tool to track progress.** At the start of each phase below, break it into tasks; mark each task in progress when you start it and completed when it is done and verified. Never work on something that is not tracked as a task.
2. **Branch:** work only on `feature/next-file`, created from an up-to-date `main` that already has Feature 4:
   ```
   git checkout main && git pull --ff-only
   git checkout -b feature/next-file
   ```
   Never commit to `main` directly, and do not merge the branch yourself (see "Finishing"). The first commit adds this spec.
3. **Commits:** one small commit per step. Intermediate commits may fail to build or test; the **last commit of each phase** must be `gofmt`-clean with `make check` and `make e2e` green.
4. **No new dependency.** Regenerate `frontend/bindings/` with `wails3 task common:generate:bindings`; never edit it by hand.
5. Work one phase at a time. At the end of each phase, stop and give a short summary.

## Which windows

| Window | Next / previous file | Files it visits |
|---|---|---|
| Directory-diff child (key `entry:<path>`) | ✓ | rows of the parent list that can be opened (`blockedReason` is null: the same rows the list's own `F7` opens) |
| Merge window from the Conflicts window (key `merge:<path>`) | ✓ | rows of the parent list that open in a merge window (`mergeBlocked` is null: unresolved text conflicts) |
| A directory-diff child after **Load** (untied from its entry) | ✗ | — it no longer shows a list entry |
| Show changes (Conflicts window) | ✗ | — a read-only side view for deciding Keep / Delete, not part of the merge sequence; taking part would mean turning a diff window into a merge window |
| `mergediff LEFT RIGHT`, `git difftool`, `git mergetool`, scratch | ✗ | — one file per process, there is no list |

Where the feature does not apply, `F7` / `Shift+F7` at the ends do nothing, as today.

## Behaviour

### The notice and the second press

- `F7` at the last change (or in a file with no changes) does not move. It shows the floating notice (`notice.ts` from Feature 4), under the toolbar's `↓` button (the toolbar is at the window's top: "above" would be off-screen):
  - `Press F7 again to go to the next file: <name>` — `<name>` is the file name only (the notice ignores the mouse, so it has no tooltip);
  - `No next file in the list` when there is none.
- `Shift+F7` at the first change: the same with `Shift+F7`, "previous file".
- The toolbar's `↓` / `↑` buttons behave exactly like `F7` / `Shift+F7` (clicking `↓` twice at the last change goes to the next file).
- In a merge window the boundary is the change navigation (`F7`, `↑` / `↓`). The "↑ Conflict" / "↓ Conflict" buttons never leave the file.
- **The second press only works while the notice is shown.** The notice closes after **3 s** (long enough to read a file name and press again; Feature 4's 1.5 s is for a confirmation nobody acts on), or at once on any other key, a click or an edit; after that, `F7` at the last change shows a fresh notice instead of switching. The notice is shown only for the direction pressed: `Shift+F7` while the "next file" notice is open moves to the previous change as usual and closes the notice.
- **Which file:** the parent sends its current order to the backend (see Design). The next file is the first row **after the current file** in that order that can be opened and is **not open in another window**: a file already in its own window is skipped, not focused (`F7` twice means "keep going in this window"; one window per file, so it cannot load here either). The notice names the file, so the skip is never silent. If the current file is no longer in the list's order (filtered out, or a folded group), there is no next file.
- **The order is read when the notice is shown** and the file named in it is the file the second press opens. If that file can no longer be opened by then (it was opened elsewhere, resolved, or its comparison changed), the second press shows the error in the notice / status bar and stays.

### Switching

1. **Unsaved edits first.** A diff with modified panes asks Save / Discard / Cancel per pane (the close flow's dialog); a merge with unsaved Result edits asks Save / Discard / Cancel (Save runs the normal save, including its "unresolved conflicts" and "edited since Git stopped" confirmations). Cancel, or a failed save, stays on the current file.
2. The backend swaps the window's session for the new file's (`DirDiffSession.Entry` / `ResolveSession.Merge`, exactly as opening from the list) and re-keys the child (`entry:a` → `entry:b`, `merge:a` → `merge:b`). The window keeps its name, size and position.
3. The page restarts on the new session: `location.reload()`. It reuses the startup every window goes through (nothing of the old file can leak into the new one), and the theme is applied before the first paint (`settings.sh` checks it). Unsaved edits are settled before the switch, and the backend lets a close through when the page does not acknowledge it within 2 s, so the reload cannot lose work or get the window stuck. If reloading visibly flashes or loses the close guard in practice, rebuild in place instead and say why in the commit.
4. It lands like a freshly opened window (Feature 4): next file → its **first** change / first unresolved conflict; previous file → its **last** change (the direction is carried across the reload in the URL, `?land=last`).
5. The parent list **selects and scrolls to** the new file's row (new event `mergediff:child-switched:<parent>` with the path). The Conflicts list also refreshes, so the lock moves from the old row to the new one; a directory list re-checks nothing (no save happened).
6. The window title, pane titles, language, EOL and the copy control follow the new file. The language picked by hand in the previous file does not carry over.

## Design

### Backend (`internal/gui`, `internal/session`)

- Per parent window, the **navigation order** the list last sent: `[]NavRow{Path string, Openable bool}` in visible order. Rows that cannot be opened stay in it (so "after the current file" works when the current file itself has become unopenable, e.g. resolved after saving its merge) but are never chosen.
- Bound methods (`ctx` first; the list's call is checked against `*DirDiffSession` / `*ResolveSession`, the child's against its parent's kind and its key; anything else is `errWrongMode`):

```go
SetNavOrder(ctx, rows []NavRow) error          // dirdiff, resolve: the list's visible order (debounced by the list)
AdjacentFile(ctx, dir int) (string, error)     // entry / merge child: the next (1) or previous (-1) path, "" = none
SwitchFile(ctx, path string) error             // entry / merge child: swap session, re-key, emit events
```

- `SwitchFile` refuses (wrapped `errWrongMode` or a named error the frontend shows) when: the window is not a tied child, the path is not in the order or not openable, or another window has it open. It resets the window's dirty flag; the close guard is set again by the reloaded page.
- A pure `adjacent(order []NavRow, current string, dir int, open func(string) bool) string` with table tests (ends, unopenable current, current missing, skipping open files, empty order).
- `events.go`: `childSwitchedEvent(parent)`; `conflicts-changed` is emitted to a Conflicts window after a merge child switches.
- `registry_test.go`: switching re-keys the child (opening the new path from the list now focuses this window; the old path opens a new one), a closed parent ends switching, concurrent `openEntry` of the same path cannot create two windows.

### Frontend

- `dirview.ts`, `resolveview.ts`: send `SetNavOrder` whenever the visible rows change (entries / conflicts loaded, filter, chips, Show unchanged, grouping, folding, a recheck), debounced 200 ms, only paths and openable flags (20,000 rows stay well under a second). Listen for `child-switched` and select the row.
- `nextfile.ts` (new, DOM-free): the two-press state machine with an injected clock — `edge(dir)` → "show notice for path" / "switch to path" / "none"; any other input clears it; the notice's timeout clears it. Tests in `nextfile.test.ts` (second press within / after 3 s, other key in between, opposite direction, no next file).
- `diffview.ts`, `merge.ts`: `F7` / `↓` at the last change (and the reverse) call into `nextfile.ts`; the unsaved-edits step reuses the close flow's dialogs; then `SwitchFile` and reload.
- `notice.ts`: closes on the next key / click / edit when asked (`show(anchor, text, ms, {closeOnInput: true})`).
- `main.ts`: reads `?land=last` once at startup and passes it to the view.

## Phases

### Phase 1 — Backend

1. `gui: navigation order per list window` (`NavRow`, `SetNavOrder`, `adjacent` + table tests).
2. `gui: AdjacentFile and SwitchFile for directory-diff children` (+ registry tests).
3. `gui: SwitchFile for merge windows of the Conflicts window` (+ lock moves, `conflicts-changed`, tests with `internal/testrepo`).
4. `gui: child-switched event`; bindings.

**Accept:** `make check` green (no UI yet).

### Phase 2 — Frontend

5. `nextfile: two-press state machine` (`nextfile.ts` + tests).
6. `dirview, resolveview: send the visible order; select the switched row`.
7. `diffview: next / previous file at the ends` (unsaved edits, switch, reload, landing on the first / last change).
8. `merge: next / previous file at the ends`.
9. e2e (`scripts/e2e/nextfile.sh`):
   - directory diff with three changed files `a`, `b`, `c`: open `a`, `F7` past its last change → notice names `b`; `F7` → title is `b`, the list selects `b`; `Shift+F7` at `b`'s first change twice → back on `a`, landed on its last change (type + save proves where);
   - wait 4 s after the notice → `F7` shows the notice again instead of switching;
   - a key between the two presses cancels the switch;
   - filter the list to `c` only → from `c`, "No next file in the list";
   - grouped and folded: files in a folded group are skipped;
   - unsaved edit in a pane → Save / Discard / Cancel; Cancel stays, Discard switches and the file is unchanged on disk;
   - `b` already open in its own window → `F7` from `a` names `c`;
   - Conflicts window with three conflicted files: resolve `x` in its merge window (Save), `F7` at the end → `y` opens in the same window, the row lock moves, the list selects `y`; exit codes unchanged;
   - a diff after Load and a plain `mergediff L R`: `F7` at the end shows no notice.

**Accept:** `make check` and `make e2e` green.

### Phase 3 — Docs

10. README (moving between files), GIT.md (`difftool -d` and `mergediff resolve`: `F7` twice moves to the next file).
11. `CLAUDE.md`: Bound API (`SetNavOrder`, `AdjacentFile`, `SwitchFile`, `child-switched` event; a child's key can change), keyboard shortcuts (`F7` / `Shift+F7` at the ends), the directory-diff and Conflicts window descriptions, the frontend file list (`nextfile.ts`), a "Feature 6" entry in Phases, this file in the layout.

## Finishing

1. Make sure the branch is up to date with `main` (`git fetch && git rebase origin/main`), and `make check` passes.
2. Push the branch and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed). Use the summary of all phases as the description.
3. **Stop.** Do not merge the PR yourself; the maintainer reviews and merges it.

## Out of scope

Next / previous file across processes (`git difftool` and `git mergetool` without `-d` / `resolve`), a setting for the notice's duration, switching without the second press, closing a merge window automatically after its file is resolved, next file from Show changes, opening the next file in a new window instead of the same one.

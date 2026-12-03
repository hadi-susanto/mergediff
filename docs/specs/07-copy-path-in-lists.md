# Feature 5 — Copy path in the directory diff and the Conflicts window

> **Status: DRAFT (revision 2, 2026-12-03).** Revision 2: one file at a
> time (no copying several paths), the control on the
> selected row in both windows (not the toolbar or the side panel), mockups, `make dev-dirdiff` /
> `make dev-difftool`. Builds on Feature 4
> (docs/specs/06-first-change-and-copy-path.md: `copymenu.ts`, `notice.ts`,
> `copypath.go`, the copy shortcuts), merged in #9.

Instructions for Claude Code. Read this file together with `CLAUDE.md`; everything in `CLAUDE.md` (working rules, error handling, tests, versioning) still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match as part of the work (see Phase 3).

## Goal

Feature 4 put a copy-path control (`⧉` copies the file name, `▾` opens a menu of every form) in the panes of diff and merge windows. The two list windows get the same control for **the selected file**, so its path can be copied without opening it:

- the directory diff (`mergediff LEFTDIR RIGHTDIR`, `git difftool -d`);
- the Conflicts window (`mergediff resolve`).

Same look, same menu, same shortcuts (`Ctrl/Cmd+Shift+C`, `Ctrl+Alt+Shift+C` / `Cmd+Option+Shift+C`), same `Copied: …` notice. It always copies **one** path: there is no copying of several files at once.

## Before you start

1. **Use the Task tool to track progress.** At the start of each phase below, break it into tasks; mark each task in progress when you start it and completed when it is done and verified. Never work on something that is not tracked as a task.
2. **Branch:** `feature/copy-path-in-lists`, already created from `main` after #9 (its first commit points spec 06 to spec 08). Never commit to `main` directly, and do not merge the branch yourself (see "Finishing"). Spec 08 (next file) is committed later, not on this branch.
3. **Commits:** one small commit per step. Intermediate commits may fail to build or test; the **last commit of each phase** must be `gofmt`-clean with `make check` and `make e2e` green.
4. **No new dependency.** Regenerate `frontend/bindings/` with `wails3 task common:generate:bindings`; never edit it by hand.
5. Work one phase at a time. At the end of each phase, stop and give a short summary.

## Design reference

`docs/mockups/mergediff-copy-path-{dirdiff,resolve}-{light,dark}.png`: the real directory and Conflicts views (stub data) with the proposed control and its menu open. A first reference only; the text below wins where they differ.

## Behaviour

### 1. Where the control is

In both windows the control is in the **selected row**, right after the file name (`src/…/CheckoutService.java ⧉ ▾`), and acts on that row's file. The Conflicts window's side panel is unchanged.

- The control is the one from `copymenu.ts` (`⧉` and `▾` joined, the menu opening downward under the control).
- To copy another file's path, select its row (click, `↑` / `↓`, `F7`): the control moves with the selection. Clicking `⧉` or `▾` on the row selects nothing else and opens nothing (the click must not start the row's double-click-to-open).
- **Directory diff:** only a **file** row has the control; with nothing selected, or a directory header selected in a grouped list, there is none and the shortcuts do nothing. A row that cannot be opened (Error, binary…) still has it.
- **Conflicts window:** shown only when exactly **one** row is selected. With several rows selected (`Ctrl` / `Shift`+click) no row has it and the shortcuts do nothing. A resolved row, or one open in a merge window (locked), still has it.
- **The menu lives in a fixed layer** (`position: fixed`, placed under the control and kept inside the window): list rows clip their content, and the list re-renders rows while it scrolls. The menu closes when the list scrolls, the selection changes or the filter changes.
- No right-click menu on rows.

### 2. The choices

**Directory diff** (`dirdiff.Entry`):

| Choice | Copies | Disabled when |
|---|---|---|
| **File name** (default: `⧉`, `Ctrl/Cmd+Shift+C`) | `CheckoutService.java` | never |
| **Path in the comparison** | the entry's path, `src/main/java/…/CheckoutService.java` (what "common folder" copies in its file window) | never |
| **Path from repository root** | from the real file of the **right** side, else the left one (symlinks resolved, so `git difftool -d`'s right side — the working tree — gives its repository path) | neither side is in a working tree: "not in a Git repository" |
| **Full path (left)** | the left file's absolute path (symlinks resolved) | the file is not on the left: "the file does not exist on this side" |
| **Full path (right)** | the right file's | the file is not on the right: same reason |

**Conflicts window**:

| Choice | Copies | Disabled when |
|---|---|---|
| **File name** (default) | `CheckoutService.java` | never |
| **Path from repository root** | the path the list shows (`src/main/…/CheckoutService.java`) | never |
| **Full path** | the working-tree file's absolute path (`Repo.Abs`), even when the file is deleted on disk (a modify/delete conflict) | never |

No "common folder" choice in the Conflicts window (one file; hidden, as in a merge window).

### 3. Keys

- `Ctrl+Shift+C` / `Cmd+Shift+C` copy the selected file's name; `Ctrl+Alt+Shift+C` / `Cmd+Option+Shift+C` open its menu (Feature 4's menu keys: `↑` / `↓` / `Home` / `End`, `Enter`, `1`–`9`, `Esc`).
- They work while the focus is in the list **or** in the filter box. `Ctrl/Cmd+C` in the filter box keeps copying its text.
- `Esc` with the menu open closes the menu only: it neither clears the filter nor closes the window (`OPEN_POPUP` already covers `.copy-menu`; the menu in its fixed layer must still match it).
- After the menu closes, focus returns to where it was (the list or the filter box).

## Design

### Backend

- `internal/session/copypath.go`:
  - `(*DirDiffSession).RowCopyChoices(path string) ([]CopyChoice, error)`: the entry by path (waiting for the comparison like `Entry`; an unknown path is an error); kinds `name`, `entry`, `repo`, `left`, `right` (`entry`, `left`, `right` are new besides Feature 4's).
  - `(*ResolveSession).RowCopyChoices(path string) ([]CopyChoice, error)`: the row by path (an unknown path is an error); kinds `name`, `repo`, `full`.
  - Reuse `realPath` and `repoRel`; the per-row rules (`entryChoices`, `conflictChoices`) next to `copyChoices`, with table tests.
- `internal/gui`: bound method, typed with `as[T]` through an interface `rowCopyChooser` implemented by `*DirDiffSession` and `*ResolveSession`; any other window gets `errWrongMode`:

```go
RowCopyChoices(ctx, path string) ([]session.CopyChoice, error) // dirdiff, resolve: one listed file
```

### Frontend

- `copymenu.ts`: an option `floating: true` puts the menu in a fixed layer under the control (appended to `document.body`, kept inside the window), plus `close()` on the returned control so a list can close it on scroll / selection / filter changes.
- `filelist.ts`: a hook for extra content after the selected row's file name (`afterName(row): HTMLElement | null`), re-attached when the selected row is rendered again; clicks inside it do not count as row clicks.
- `dirview.ts`: the control in the selected file row; choices from `RowCopyChoices(path)`; the shortcuts.
- `resolveview.ts`: the control in the selected row when exactly one is selected; choices from `RowCopyChoices(path)`; the shortcuts.
- `keys.ts`: nothing new (the actions exist); `installShortcuts` in both list windows binds `copyDefault` / `copyMenu`.

### Dev targets

To try the directory diff by hand with hot reload:

- `make dev-dirdiff`: `testdata/dev/dirdiff/left` against `right` (as `make dev ARGS=…`).
- `make dev-difftool`: a real `git difftool -d` on a fresh sample repository with uncommitted changes (`scripts/dev/difftool-repo.sh DIR`, created afresh in `bin/dev-difftool`), whose tool command runs `wails3 dev` with `MERGEDIFF_DEV_ARGS="$LOCAL $REMOTE"` from the project folder. Git's temporary left / right folders and the working-tree symlinks are then the real ones.

## Phases

### Phase 1 — Backend and dev targets

0. `docs: spec 07 (copy path in lists)` + the mockups.
1. `make dev-dirdiff`, `make dev-difftool` (+ `scripts/dev/difftool-repo.sh`).
2. `session: copy choices for directory entries and conflicts` (+ table tests: entry path, right side preferred for the repository, left side when the right is missing, a missing side's full path disabled, the symlinked working-tree side of `git difftool -d`, a modify/delete file deleted on disk, unknown paths are errors).
3. `gui: RowCopyChoices` + bindings (+ wrong-mode test from diff, merge and scratch windows).

**Accept:** `make check` green.

### Phase 2 — Frontend

4. `copymenu: floating menu` (`floating`, `close()`).
5. `filelist: content after the selected row's name`.
6. `dirview: copy path of the selected file`.
7. `resolveview: copy path of the selected file`.
8. e2e (`scripts/e2e/copylists.sh`, in `run.sh`):
   - directory diff on `testdata/dev/dirdiff`: no selection → no control; select a row → `⧉` copies its name (pasted into a diff pane and saved, as in `copypath.sh`); the menu shows the path in the comparison and both full paths; an added file's left full path is disabled with its reason; `Ctrl+Shift+C` from the filter box; `Esc` closes the menu, then clears the filter, then closes the window; `↓` moves the control to the next row;
   - `git difftool -d`: the repository path comes from the right side (the working tree);
   - Conflicts window (`scripts/dev/conflict-repo.sh`): one row → the control in its row, repository path and full path; `Ctrl`+click a second row → no control, `Ctrl+Shift+C` copies nothing; a modify/delete row deleted on disk still copies its full path.

**Accept:** `make check` and `make e2e` green.

### Phase 3 — Docs

9. README (copy path in the directory diff and the Conflicts window), SCREENSHOT.md (a directory diff screenshot with the menu open; re-take the Conflicts window screenshots, whose selected row now has the control).
10. `CLAUDE.md`: Bound API (`RowCopyChoices`, the new kinds), the directory diff and Conflicts window sections (the control, keys, `Esc` order), `make dev-dirdiff` / `dev-difftool` in "Useful commands", `scripts/dev/difftool-repo.sh` and the mockups in the layout, a "Feature 5" entry in Phases, this file in the layout. `scripts/e2e/README.md`.

## Finishing

1. Make sure the branch is up to date with `main` (`git fetch && git rebase origin/main`), and `make check` passes.
2. Push the branch and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed). Use the summary of all phases as the description.
3. **Stop.** Do not merge the PR yourself; the maintainer reviews and merges it.

## Out of scope

Copying several files' paths at once, a right-click menu on rows, copying directory (group header) paths, copying the Conflicts window's operation or branch names, copying file contents, a setting for the default choice.

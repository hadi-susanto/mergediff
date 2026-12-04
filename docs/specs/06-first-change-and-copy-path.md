# Feature 4 — Jump to the first change, copy the file path

> **Status: DRAFT (revision 2).** Every review answer (2026-12-03) is folded
> in; no decisions are left to the maintainer. Two details are checked during
> implementation, with a fallback given here: whether `Ctrl+Alt+Shift+C`
> reaches the window on Linux desktops, and whether WebKitGTK takes
> `Ctrl+Shift+C` (see "Shortcuts").

Instructions for Claude Code. Read this file together with `CLAUDE.md`; everything in `CLAUDE.md` (working rules, error handling, tests, versioning) still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match as part of the work (see Phase 3).

## Goal

Two small things the JetBrains merge tool has and mergediff lacks:

1. **Jump to the first change on open.** A diff or merge window opens scrolled to its first change (a merge: its first unresolved conflict), not at line 1.
2. **Copy the file path** from a pane header or with a shortcut: the default copies the file name; a small menu offers the other forms (path from the common folder, path from the repository root, full path).

Moving to the next / previous file with `F7` / `Shift+F7` is a separate feature (docs/specs/08-next-file.md, its own PR). This feature adds the floating notice (`notice.ts`) that 08 reuses.

## Design reference

`docs/mockups/mergediff-copy-path-{diff,difftool,merge}-{light,dark}.png`. As with every mockup, they are a first visual reference, not a pixel target: follow their layout and colours; this text wins where they differ, and the implementation may differ in detail.

- `diff`: the control after the file name on both panes (before Load / Save); the right pane's menu open with all four choices (long paths shortened in the middle); the `Copied: …` notice under the left pane's control; the window landed on the first change, caret in the right pane.
- `difftool`: the left pane is Git's temporary copy: "common folder" and "repository" are disabled with their reasons.
- `merge`: the control on Result only; three choices (no common folder); the window landed on the first conflict, caret in Result.

## Before you start

1. **Use the Task tool to track progress.** At the start of each phase below, break it into tasks; mark each task in progress when you start it and completed when it is done and verified. Never work on something that is not tracked as a task.
2. **Branch:** work only on `feature/first-change-and-copy-path`, created from an up-to-date `main`:
   ```
   git checkout main && git pull --ff-only
   git checkout -b feature/first-change-and-copy-path
   ```
   Never commit to `main` directly, and do not merge the branch yourself (see "Finishing"). The first commit adds this spec and the mockups.
3. **Commits:** one small commit per step. Intermediate commits may fail to build or test; the **last commit of each phase** must be `gofmt`-clean with `make check` and `make e2e` green.
4. **No new dependency.** The clipboard is Wails' `Clipboard.SetText` (already used by the Conflicts window). Regenerate `frontend/bindings/` with `wails3 generate bindings` (as `make build` does); never edit it by hand.
5. Work one phase at a time. At the end of each phase, stop and give a short summary.

## Behaviour

### 1. Jump to the first change on open

| Window | Lands on | Caret and focus |
|---|---|---|
| Diff of files, directory-diff child, Show changes | the first change | right pane, at the first line of the change; **right pane focused** |
| Merge (mergetool or Conflicts window) | the first **unresolved conflict**; with none (all non-conflicting, or `--auto-apply` left none), the first change | Result, at the start of that chunk; Result focused (as today) |
| Scratch | nothing (it starts empty) | left pane focused (as today) |

- "Lands on" means what `F7` does today: the chunk is scrolled to the vertical centre (a chunk near the top cannot be centred and stays where it is), and the other panes follow through scroll sync, so the chunk is aligned in every pane.
- Done once, after the first layout (the editors are measured and scroll sync is installed), so the alignment is right. With no changes, the window stays at line 1 (the caret and focus rules still apply).
- The next `F7` goes to the **second** change, and `Shift+F7` finds nothing before the first (the landing counts as a visit, like `F7` does: `visited` in `diffview.ts`, the caret position in `merge.ts`).
- **Load** in a file pane lands on the first change of the new comparison, like opening, but focus stays in the loaded pane (so `Ctrl+S` and the copy keys still act on it). Comparing again while typing, `F5` and Refresh never move the view.

### 2. Copy the file path

**Where:** a copy control right after the title in a pane header, in the style of the header's other buttons: **`⧉`** copies the default (the file name), **`▾`** next to it opens the menu. The title still shrinks first; the control never wraps or hides.

| Window | Panes with the control |
|---|---|
| Diff of files (`mergediff LEFT RIGHT`, `git difftool`) | both |
| Directory-diff child | both (a side missing from the comparison too: see below) |
| Show changes (Conflicts window) | both (the same file) |
| Merge | **Result only** (it is MERGED, the real file). Local and Remote are Git's temporary files under `git mergetool` (`file_LOCAL_1234.go`) and Git stages under `mergediff resolve`, so they have no control. |
| Scratch, directory list, Conflicts list | none |

**The menu** lists the choices in this order, each as two lines: the label, and under it the exact text it copies (monospace, muted, shortened in the middle with `…` when long, full text in a tooltip). The default row is marked `⧉ click`.

| Choice | Copies | Example |
|---|---|---|
| **File name** (default: the `⧉` click and `Ctrl/Cmd+Shift+C`) | the base name | `file-a.txt` |
| **Path from common folder** | the path below the deepest folder both panes' files share | `/mnt/data/temp/path-a/file-a.txt` vs `/mnt/data/temp/path-b/other-file.txt` → `path-a/file-a.txt` / `path-b/other-file.txt` |
| **Path from repository root** | the path relative to the top of the Git working tree that contains the file, **without** the repository folder's name (Git's own form) | `/mnt/data/go/mergediff/internal/gui/api.go` → `internal/gui/api.go` |
| **Full path** | the absolute path | `/mnt/data/go/mergediff/internal/gui/api.go` |

**Hidden or disabled:**

- A choice that can **never** apply in that kind of window is **hidden**: "common folder" in a merge window (one real file; the repository path covers it) and in Show changes (both panes are the same file).
- A choice that depends on the file is **disabled, with its reason in place of the text** (italic):
  - common folder, when the only folder the two files share is the filesystem root (or they are on different drives on Windows): `no common folder`;
  - repository, when the file is not inside a working tree: `not in a Git repository`;
  - repository and full path, for a side missing from a directory comparison: `the file does not exist on this side`.

Rules:

- **Separators:** relative forms (common folder, repository) use `/` on every OS, like Git and the directory list. The full path uses the OS's own (`C:\…` on Windows).
- **Symlinks are resolved:** the full and repository paths are those of the real file (`filepath.EvalSymlinks`; if that fails, the absolute path as given). This makes `git difftool -d` useful: its right side is a link into the working tree, so its repository path is the real one, while its left side is a temporary copy (no repository).
- **Directory-diff child:** "Path from common folder" is the entry's path in the comparison (relative to the two compared directories), not computed from the two file paths. With `git difftool -d` both sides live under `/tmp/git-difftool.XXXX/{left,right}/`, and the general rule would give `left/sub/f.go`; the entry path `sub/f.go` is what the user means. A side missing from the comparison still offers the file name and this path. After Load the pane is no longer the entry (untied), and the general rule applies.
- **Repository root:** found by walking up from the file's folder to the first one holding a `.git` entry — a directory, or a file (worktrees, submodules). No `git` process is run, so `git` stays a runtime dependency of `mergediff resolve` only. A submodule's file therefore gets its path inside the submodule. Bare repositories and `GIT_DIR` / `GIT_WORK_TREE` are not considered.
- **After Load**, the pane copies the newly loaded file's path; the common folder is computed from the two current files. The choices are computed each time they are used, never cached.
- **Feedback:** after a copy, a small floating notice under the pane's control says `Copied: <text>` (primary-button colours, a small arrow towards the control) and closes after 1.5 s (`notice.ts`). A clipboard error shows the error dialog (never silent).

### 3. Shortcuts

| Action | Windows / Linux | macOS |
|---|---|---|
| Copy the default (file name) | `Ctrl+Shift+C` | `Cmd+Shift+C` |
| Open the copy menu | `Ctrl+Alt+Shift+C` | `Cmd+Option+Shift+C` |

(JetBrains' pair for Copy Path / Copy Reference.) `Ctrl/Cmd+C` is unchanged: it copies the selection, or the current line when nothing is selected (CodeMirror).

- **Target pane:** the focused pane, or the last one clicked (`targetView` in `panes.ts`, as the search keys); in a merge window always Result. In a window without the control (scratch, lists) the keys do nothing.
- **The menu opened by key** opens under the target pane's `▾` with the first row (File name) highlighted. Opened by a click it behaves the same.
- **Keys in the menu:** `↑` / `↓` move (skipping disabled rows), `Home` / `End` the first / last enabled row, `Enter` copies the highlighted row and closes, `1`–`4` copy that row directly (by position among the shown rows; a disabled row does nothing), `Esc` closes the menu only and returns focus to the pane (never closes or cancels the window: the menu counts as an open popup, like the language menu). Clicking outside closes it.
- **Checks during implementation** (Phase 2, step 11), each with a fallback:
  - If `Ctrl+Alt+Shift+C` does not reach the window on a common Linux desktop (GNOME / KDE global bindings), use `Alt+Shift+C` on Linux and Windows instead, and say so in the commit and README.
  - If WebKitGTK takes `Ctrl+Shift+C` (its inspector), it is expected only in dev builds (`wails3 dev`); `make e2e` runs the production build and must see the copy. If the production build loses it too, stop and report.

## Design

### Backend

- `internal/session`:
  - `CopyChoice` = `{Kind, Label, Text, Reason}` (`json:"kind"` …): `Kind` is `"name" | "common" | "repo" | "full"`; `Text` is what is copied (empty when disabled), `Reason` why not (empty when enabled). Hidden kinds are left out of the list.
  - `CopyChoices(pane string) ([]CopyChoice, error)` on `*DiffSession` (`pane` = `"left" | "right"`) and on `*MergeSession` (`pane` = `"result"` only; other panes are an error).
  - `DiffSession` uses each side's **current** path (`sides[i].path`, under `s.mu`, so Load is followed). A session without sides (Show changes) uses its `View.Paths`. A directory-diff child keeps its entry path (`entry`, set by `DirDiffSession.Entry`) for "common" while not untied. A missing side (empty path) takes its name from the entry.
  - Pure helpers with table tests, in a new `internal/session/copypath.go`: `realPath(path) string` (`filepath.Abs` + `EvalSymlinks`, falling back to the absolute path), `commonRel(a, b string) (string, string, bool)` (by path elements, never by characters: `/a/bc` and `/a/b` share `/a`; false for root-only, different volumes, or the same file), `repoRel(path string) (string, bool)` (walk up with `os.Lstat` for `.git`, directory or file).
- `internal/gui`: bound method (typed with `as[T]` through an interface `copyChooser` embedding `session.Session`, implemented by `*DiffSession` and `*MergeSession`; a scratch, directory or Conflicts window gets `errWrongMode`):

```go
CopyChoices(ctx, pane string) ([]session.CopyChoice, error) // diff: "left" | "right"; merge: "result"
```

### Frontend

- `nav.ts`: `landing(tracked)` — the index of the first unresolved conflict, else the first chunk, else `-1` (uses `targets`); tests in `nav.test.ts`.
- `diffview.ts`: `land(focus)` beside `go()`: caret in the right pane at the first change, scrolled to the centre, `visited = 0`, and on opening the right pane focused. Called once after the first layout and after Load, where focus stays in the loaded pane; never from a recompare.
- `merge.ts`: after the first layout, the same caret + scroll dispatch as `goTo` at `landing(tracked)`.
- `keys.ts`: actions `copyDefault` (`cmd && shift && !alt && key === "c"`) and `copyMenu` (`cmd && shift && alt && key === "c"`; `keyName` already uses the physical key with Option held); `OPEN_POPUP` includes `.copy-menu:not([hidden])`. Table tests for both platforms and no collisions.
- `notice.ts` (new): `showNotice(anchor, text, ms)` — one floating `role="status"` element under `anchor` (replacing a previous one), removed after `ms`. 07 reuses it (and may add "close on the next key / click").
- `copypath.ts` (new, DOM-free): middle-shortening the preview, the default choice, menu movement over enabled rows (`↑` / `↓` / `Home` / `End`, digits by position); tests in `copypath.test.ts`.
- `copymenu.ts` (new): the `⧉` / `▾` control and its menu (built like `langmenu.ts`, opening downward), `role="menu"`. It takes `choices: () => Promise<CopyChoice[]>` and `copy: (text) => Promise<void>`, and exposes `copyDefault()` and `open()` for the shortcuts.
- `panes.ts`: the header gets a slot right after the title for the control (`.pane-title` no longer grows; a spacer before `.pane-actions` does).
- `styles.css`: the control, the menu (two-line rows, disabled rows italic and muted) and the notice in both themes (existing tokens).

## Phases

### Phase 1 — Jump to the first change

0. `docs: spec 06 and the copy-path mockups` (this file, `docs/mockups/mergediff-copy-path-*.png`).
1. `nav: landing target` (+ tests: a conflict after non-conflicting chunks, a chunk at line 0, only resolved conflicts → the first change, no chunks → -1).
2. `diffview: open on the first change` (right pane focused; also after Load, where the loaded pane keeps focus; never after a recompare).
3. `merge: open on the first unresolved conflict`.
4. e2e (`scripts/e2e/firstchange.sh`, added to `run.sh`; generated files whose first change is around line 200 of 400). The caret proves where the window landed: type `X`, save, check the file bytes.
   - merge: the `X` is at the first conflict's start;
   - merge with `--auto-apply` and no conflicts left: at the first change;
   - diff: the right file has `X` at the first change's line; then `F7`, `X`, save → the second change;
   - identical files: `X` lands on line 1.

**Accept:** `make check` and `make e2e` green.

### Phase 2 — Copy the file path

5. `session: copy choices for diff and merge panes` (`copypath.go` + table tests: common folder by elements, root-only and different-volume cases, same file, `.git` directory and `.git` file, no repository, symlink resolved, `/` separators, directory-diff entry path, missing side, Load switches the path and unties the entry, hidden kinds for merge and Show changes).
6. `gui: CopyChoices` + bindings (+ wrong-mode test from scratch, directory and Conflicts windows; a merge pane other than `result` is an error).
7. `notice: floating notice` (`notice.ts`).
8. `panes: copy control in the pane header` (`copymenu.ts`, `copypath.ts` + tests, styles).
9. `keys: copy shortcuts` (`copyDefault`, `copyMenu`, `OPEN_POPUP` + table tests).
10. e2e (`scripts/e2e/copypath.sh`, added to `run.sh`): a temporary Git repository with `path-a/file-a.txt` and `path-b/other-file.txt`. The clipboard is checked without extra tools: copy, click into the editable right pane, `Ctrl+V`, `Ctrl+S`, check the file bytes.
    - `⧉` → notice `Copied: file-a.txt`; pasted text is `file-a.txt`;
    - the menu rows show `path-a/file-a.txt`, the repository path without the folder name, the full path; `Enter` on a row and `2` copy the right text;
    - `Ctrl+Shift+C` in the right pane copies `other-file.txt`; `Ctrl+Alt+Shift+C` opens the menu with File name highlighted, `↓` `Enter` copies the common-folder path;
    - `Esc` closes the menu and the window stays open;
    - after Load the choices follow the new file;
    - a merge window has the control on Result only, without the common-folder row;
    - outside a repository the repository row is disabled with its reason;
    - `git difftool -d`: the right side's repository path is the working-tree file's, and its common-folder row is the entry path.
11. Check the two shortcut risks (see "Shortcuts") on the e2e desktop and in `wails3 dev`; apply the fallback if needed.

**Accept:** `make check` and `make e2e` green.

### Phase 3 — Docs

12. README (opening on the first change, the copy control and its shortcuts), SCREENSHOT.md only if the headers look visibly different in the screenshots (re-take them if so).
13. `CLAUDE.md`: Bound API (`CopyChoices`), keyboard shortcuts (`Ctrl/Cmd+Shift+C`, `Ctrl/Cmd+Alt/Option+Shift+C`, `Esc` yields to the copy menu), "Layout and behaviour" (landing on the first change; the copy control in pane headers), the design reference (the copy-path mockups), the frontend file list (`notice.ts`, `copymenu.ts`, `copypath.ts`), a "Feature 4" entry in Phases, this file and the mockups in the layout. `scripts/e2e/README.md`: the new scripts.

## Finishing

1. Make sure the branch is up to date with `main` (`git fetch && git rebase origin/main`), and `make check` passes.
2. Push the branch and open a pull request into `main` (`gh pr create` if `gh` is available; otherwise print the compare URL). Use the summary of all phases as the description.
3. **Stop.** Do not merge the PR yourself; the maintainer reviews and merges it.

## Out of scope

Copying paths from the directory list or the Conflicts list (rows), copying the Local / Remote panes of a merge, copying a line or a range with its line number, `GIT_DIR` / bare repositories, remembering the last-used copy choice, a setting for the default choice.

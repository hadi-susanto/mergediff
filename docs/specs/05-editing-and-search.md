# Feature 3 — Search, editable diff panes, language picker and Open file

> **Status: DRAFT (revision 4).** Every review answer is folded in; no
> decisions are left to the user. One detail is settled during
> implementation: how the frontend tells `ErrNotSaveable` apart (step 11).

Instructions for Claude Code. Read this file together with `CLAUDE.md`; everything in `CLAUDE.md` (working rules, error handling, tests, versioning) still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match as part of the work (see Phase 5).

## Goal

A few small improvements, chosen from a feature comparison with Meld. mergediff stays small and lightweight: everything else Meld has (text filters, ignore whitespace, 3-way directory diff, file operations in the directory diff, a VC browser, tabs) stays out of scope.

1. **Find / replace and go to line** in every text pane (merge, diff, scratch).
2. **Editable diff panes:** both panes of a 2-way diff are **always editable**, whether the file came from the command line, the directory list or Load. Each pane has its own **Save**; in scratch it is a placeholder the backend refuses ("not supported yet"). The diff is compared again automatically while you type (scratch too).
3. **Load file per pane** in every 2-way diff. The command-line files are just the files a diff starts with; the scratch window starts empty.
4. **Language picker** in every text window (diffs and merge), plus better detection for files without an extension.

The mockups were the reference for the first version only; the toolbar and pane headers may change as described here.

## Before you start

1. **Use the Task tool to track progress.** At the start of each phase below, break it into tasks; mark each task in progress when you start it and completed when it is done and verified. Never work on something that is not tracked as a task.
2. **Branch:** work only on `feature/editing-and-search`, created from an up-to-date `main`:
   ```
   git checkout main && git pull --ff-only
   git checkout -b feature/editing-and-search
   ```
   Never commit to `main` directly, and do not merge the branch yourself (see "Finishing").
3. **Commits:** one small commit per step. Intermediate commits may fail to build or test; the **last commit of each phase** must be `gofmt`-clean with `make check` and `make e2e` green.
4. **One new dependency, approved by the maintainer for the search feature:** `@codemirror/search` (6.7.x; depends only on `@codemirror/state`, `@codemirror/view` and `crelt`). Nothing else. Regenerate `frontend/bindings/` with `wails3 generate bindings` (as `make build` does); never edit it by hand.
5. Work one phase at a time. At the end of each phase, stop and give a short summary.

## Which windows change

| Window | Panes | Load | Save | Language picker |
|---|---|---|---|---|
| Scratch (`mergediff`) | editable, start empty | ✓ loads text | enabled, refused by the backend (placeholder for a future Save As) | ✓ |
| File diff (`mergediff LEFT RIGHT`, `git difftool`) | editable, start with the files | ✓ switches the pane's file | ✓ per pane | ✓ |
| Directory diff child (a file opened from the list) | editable (it is the same diff window, so it follows automatically) | ✓ switches the pane's file | ✓ per pane; the list row refreshes | ✓ |
| Show changes (Conflicts window: Git stages, not files) | read-only, as today | ✗ | ✗ | ✓ |
| Merge (Local / Result / Remote) | Result editable, sides read-only, as today | ✗ | as today (toolbar) | ✓ |

Search (find, go to line) works in every pane; replace only in editable ones.

## Behaviour

### 1. Find / replace and go to line

`@codemirror/search` (checked against 6.7.3): `search()` config, `openSearchPanel`, `findNext` / `findPrevious`, `gotoLine`, `highlightSelectionMatches`. Its panel **hides the replace fields when `EditorState.readOnly` is true**, so read-only panes get find only, with no extra code.

- **Every pane** gets the search extension (in `panes.ts` `common()`).
- **Keys follow each OS's convention.** Our own keymap, not `searchKeymap` as is (there `Mod-g` is "find next" on every OS):

  | Action | Windows / Linux | macOS |
  |---|---|---|
  | Find: open the search panel in the **focused** pane (the last focused one if focus is on the toolbar; Result in a merge, Right in a diff by default); a selection on one line becomes the query | `Ctrl+F` | `Cmd+F` |
  | Replace: the panel with the replace field focused (editable panes; in a read-only pane, find) | `Ctrl+H`, `Ctrl+R` | `Cmd+R`, `Cmd+Option+F` (`Cmd+H` is the system's Hide, never bound) |
  | Next / previous match (also `Enter` / `Shift+Enter` in the field) | `F3` / `Shift+F3` | `Cmd+G` / `Cmd+Shift+G` |
  | Go to line (CodeMirror's `gotoLine` dialog: `42`, `42:7`, `+10`, `50%`) | `Ctrl+G` | `Cmd+L` |
  | Close the search panel / go-to-line dialog; only with none open does `Esc` cancel / close the window as today | `Esc` | `Esc` |

  The platform comes from `navigator.platform` / `userAgent` once at startup. The key table is DOM-free (`keys.ts` takes the platform as a parameter), so a `node --test` test checks both tables and that no binding collides with the existing shortcuts (`Ctrl/Cmd+S`, `Ctrl/Cmd+Shift+A`, `Ctrl/Cmd+Shift+Y` / `T`, `F5`, `Ctrl/Cmd+Enter`, `F7`). Tooltips and README show the keys of the running OS.

  `keys.ts` handles window-wide shortcuts in the capture phase, so it must defer to the editor: `Esc` does nothing window-wide while a `.cm-panel` / `.cm-dialog` is open in any pane; the search keys in a text window open the panel on the target pane and call `preventDefault` (`Ctrl+R` / `Cmd+R` would otherwise reload the webview). In dirview / resolveview `Ctrl/Cmd+F` still focuses the filter.
- **Replace all** is one transaction, so one `Ctrl/Cmd+Z` reverts it. In the merge Result it maps chunk ranges like typing does (test it).
- **Scroll sync:** go to line and "next match" scroll one pane; the others follow through `ScrollSync`. Opening / closing a panel changes the pane's height: invalidate and re-align the sync then.
- **Colours:** match highlights (`.cm-searchMatch`, `.cm-searchMatch-selected`) use new theme tokens (amber) that differ from every chunk colour in both themes; the panel and dialog use the toolbar tokens, not CodeMirror's default look.
- Search options (case, regexp, whole word) are the panel's checkboxes, kept for the window only.

### 2. Editable diff panes

Both panes are always editable (one pane factory for scratch and file diffs; the read-only factory stays for merge sides and Show changes). This is simpler than an Edit toggle: no read-only compartment to switch, no search panel to rebuild when replace becomes available, no button states. An accidental keystroke is harmless: nothing is written without Save, the pane shows it is modified, and closing asks.

**Pane header** (diff windows): `● name` on the left, `Load` and `Save` buttons on the right (in every diff pane, scratch included).

**Per-pane state.** A pane is **modified** while its text differs from the text last loaded or saved. Keep that `Text` (CodeMirror documents are immutable, so this is free) and check `doc.eq(saved)` after each document change; it returns at once when the lengths differ. Undoing back to the saved text, or retyping it by hand, clears the state. Don't use the undo depth: it is wrong after undo-then-type and after retyping. The header shows `●` before the name; Save is enabled and closing asks only while it is shown.

**Save.**

- Each pane header has a `Save` button. In a file pane it is enabled while that pane is modified; in scratch it is always enabled. `Ctrl/Cmd+S` saves the **focused** pane (the last focused one if focus is on the toolbar). There is no "save all".
- **The backend decides what can be saved.** Every Save, scratch included, calls `SaveSide`; the frontend never refuses on its own. So a future Save As for scratch only changes `ScratchSession.SaveSide`, not the frontend.
- **Scratch:** `ScratchSession.SaveSide` writes nothing and returns an error wrapping `session.ErrNotSaveable`: "saving scratch text is not supported yet". The pane stays as it is (still modified).
- **Showing save errors** (every diff window, one code path):
  - Refused (`ErrNotSaveable`, matched by the error's name, not its message: the binding exposes it as a typed error or the frontend checks a stable `code` field, decided when implementing `gui.SaveSide`): the **status bar** shows "*Left pane*: saving scratch text is not supported yet" until the next edit or comparison (like the Conflicts window's "cannot be merged: it is a binary file"). A **click on Save** also shows it in a dialog (`showError`); `Ctrl/Cmd+S` shows only the status bar, so the keyboard isn't interrupted.
  - Any other failure (permissions, disk full, …): dialog **and** status bar, for click and key alike; the window and the edits stay, as for a failed merge Save.
- Each file is written in **its own** line-ending style (LEFT may be CRLF and RIGHT LF), with the trailing newline as the editor text has it. The status bar shows the focused pane's style.
- **Atomic write through symlinks, always:** resolve the path (`filepath.EvalSymlinks`), write a temporary file in the target's directory, `fsync` it, rename it over the target, keep its permission bits. A reader sees the old file or the new one, never half of it. Without resolving first, the rename would replace a symlink (as `git difftool -d` creates for working-tree files) with a regular file. There is no fallback to writing in place:
  - a folder that is not writable (the file itself may be) fails the save with the OS error in the dialog; the edits stay;
  - a hard-linked file becomes a separate file (its other links keep the old content), and the file's owner becomes the current user. Both are documented in the README.
- **Changed on disk:** the session keeps each file's size, modification time and SHA-256 from load / last save. `SaveSide` checks them; a changed file returns `session.ErrChangedOnDisk`, and the frontend asks "*name* changed on disk since it was opened. Overwrite it?" → Overwrite (`force`) / Cancel.
- A failed save keeps the window open with the edits (error dialog, as in merge).
- A directory-diff side that does not exist (`(missing)`) uses the same **enabled but refused** pattern as scratch: Save is enabled while the pane is modified, and `DiffSession.SaveSide` returns `ErrNotSaveable` ("this file does not exist on this side"), shown like the scratch refusal. (Creating it would be copying between sides, still out of scope.)
- **Directory list row:** after a directory-diff child saves, `Windows` emits `mergediff:entry-saved:<parent>` with the entry's path; the list calls `DirRecheck(path)`, which compares that one entry again (status, then `+N −N`) and redraws its row (filter counts and the status bar follow). If the comparison or line counting is still running, the recheck waits for it. A child whose pane was switched to another file with Load is no longer tied to its entry and does not emit the event.

**Closing** (Close, `Esc`, the window's close button) with a modified file pane asks "Save changes to *name*?" → Save / Discard / Cancel (one dialog per modified pane, left first). The close guard (`GuardClose`) is on for every file diff. The scratch window closes without asking, as today. Exit code stays `0` (`git difftool` ignores it unless `--trust-exit-code`).

**Comparing while editing** (scratch and file diffs alike):

- Highlights map through edits (decorations mapped like the merge Result's), so they don't flash away while you type.
- The texts are compared again **300 ms after the last edit**. One comparison at a time: edits during one schedule the next when it returns; the existing `generation` check drops stale results. Character highlights follow each comparison.
- **Speed:** `Compare` on 10,000-line files takes ~10 ms with one change, ~23 ms with 1,000 changed lines, ~330 ms with every other line changed and ~580 ms for completely different files (measured on the dev machine, plus the IPC round trip). So after a comparison that took more than **250 ms** the delay becomes 2× that time, and after one over **1 s** automatic comparison stops for that window: the status bar says "Large diff: press F5 to compare", and F5 / `Ctrl/Cmd+Enter` / Refresh compare once.
- `F5`, `Ctrl/Cmd+Enter` and the Refresh button stay in both windows to compare immediately.

### 3. Load file per pane

- Each pane header of a diff (scratch, file diff, directory-diff child) has `Load`. It shows the system file dialog (Wails `app.Dialog.OpenFile().AttachToWindow(win).SetTitle("Open left file").PromptForSingleSelection()`, `""` when cancelled), starting in the pane's current file's directory.
- Reading uses `textio` like every file: binary, invalid UTF-8 and files over 5 MB (`dirdiff.MaxOpenSize`, moved to `textio` as the shared limit) are refused with their usual errors in a dialog; the pane is unchanged. CRLF becomes LF.
- **Scratch:** the file's text replaces the pane's in **one transaction** (`Ctrl/Cmd+Z` brings the old text back); the header shows the file name (full path in the tooltip). It stays scratch text: no file tracking, and Save is still refused.
- **File diff / directory-diff child:** if the pane is modified, first ask Save / Discard / Cancel. Then the pane **switches to the new file**: its text, header, line-ending style and disk check come from it, Save writes to it, and its undo history starts fresh (the old file's edits are gone). The window title follows (`left ↔ right`). In a directory-diff child the window is no longer tied to its list entry, so a later save does not update the list for that entry.
- After loading, if the language picker was not set by hand it follows the new file (below), and the texts are compared.

### 4. Language

**Detection** (`session.Language`, also for merge windows):

1. File name: the extension table as today, plus names without extension: `Makefile` / `GNUmakefile` (no loader → plain text, see below), `Dockerfile`, `Containerfile`, `Jenkinsfile`, `Vagrantfile`, `Gemfile`, `Rakefile`, `.bashrc`, `.zshrc`, `.profile` and similar.
2. If the name says nothing: the **first line**: a shebang (`#!/bin/sh`, `#!/usr/bin/env bash` / `python3` / `node` / `ruby` / `php` / `deno` → shell / python / javascript / ruby / php / typescript), `<?xml` → xml, `<?php` → php, `<!DOCTYPE html` / `<html` → html.
3. Otherwise plain text.

It becomes `session.DetectLanguage(path, text string) string` (table-driven Go tests). Git's temporary mergetool and difftool files keep the extension, so they keep working.

**Picker:** the language name in the **status bar** of every text window (scratch, file diff, directory-diff child, Show changes, merge) is a text-style button (no border or padding, so the status bar keeps its height; underlined on hover, tooltip "Change syntax highlighting"). It opens a menu upward: `Plain text` and every language the frontend can load, by display name, sorted (C/C++, C#, CSS, Dockerfile, Go, Groovy, HTML, Java, JavaScript, JSON, Kotlin, Markdown, PHP, Python, Ruby, Rust, Shell, SQL, Swift, TOML, TypeScript, XML, YAML), the current one ticked. `↑` / `↓` / `Home` / `End` move, `Enter` picks, `Esc` or a click outside closes it (Esc never reaches the window while it is open). A native `<select>` is not used: WebKitGTK draws it as a GTK combo box taller than the toolbar buttons and the status bar.

- It starts at the detected language (Plain text in scratch until a file is loaded) and applies to every pane of the window.
- Once the user picks one by hand, opening a file no longer changes it. The choice lasts for the window only (no setting).
- `setLanguage` must also switch **back** to plain text (today an unknown id returns early and keeps the old parser).
- The id → display-name table lives in a DOM-free module (`langnames.ts`); a frontend test checks it lists exactly the ids `languages.ts` can load, and a Go test that every id `DetectLanguage` returns is in it, or is `""`. `makefile` has no loader (`@codemirror/legacy-modes` has none), so detection returns `""` for it.

## Design

### Backend

- `internal/textio`: `MaxOpenSize` (moved from dirdiff), `WriteFileAtomic(path, text, eol)` (resolves symlinks, temp file + rename, keeps mode), `Stamp` (size, mod time, SHA-256) and `StampOf(path)`.
- `internal/session`:
  - `DiffSession` gains `sides [2]*diffSide` = `{path, eol, stamp, saveable}`; `LoadDiff` and `LoadPair` fill them (a missing side is not saveable); `ResolveSession.Changes` has none (read-only window).
  - `(*DiffSession).SaveSide(side, text, force)`, `(*DiffSession).OpenSide(side, path) (PaneFile, error)` (switches the side's file), `(*ScratchSession).OpenSide(side, path) (PaneFile, error)` (reads only), `(*ScratchSession).SaveSide(side, text, force)` (always `ErrNotSaveable`).
  - `PaneFile` = `{Path, Name, Text, Language, EOL, Saveable}`.
  - `Texts` gains `Editable bool` (`json:"editable"`: diff and scratch, not Show changes), `LeftEOL` / `RightEOL`, `LeftSaveable` / `RightSaveable`.
  - `ErrChangedOnDisk`, `ErrNotSaveable` (named because the frontend / tests react to them).
  - `DetectLanguage(path, text)`.
  - `(*DirDiffSession).Recheck(path) (EntryUpdate, error)`: compares one entry again (`dirdiff.Recheck(Entry) Entry` + `dirdiff.Stats`), replaces it in the session's list under its lock, waiting for the background comparison first. `EntryUpdate` = the entry and its stat.
- `internal/gui`: the dialog (only `gui` imports Wails). New bound methods, `ctx` first, typed with `as[T]` (interfaces `sideOpener` for `OpenFile` and `sideSaver` for `SaveSide`, both implemented by diff and scratch):

```go
OpenFile(ctx, side string) (session.PaneFile, error)        // diff, scratch: dialog + read; empty Path = cancelled
SaveSide(ctx, side string, text string, force bool) error   // diff, scratch (refused): "left" | "right"
DirRecheck(ctx, path string) (session.EntryUpdate, error)   // dirdiff: one entry again, after a child saved it
```

A directory-diff child keeps its parent's name and entry path in its window state, so `SaveSide` can emit `mergediff:entry-saved:<parent>` (`events.go`).

### Frontend

- `panes.ts`: `createDiffPane(…)` (editable, with header slots for `●`, the name, `Load`, `Save`); `search(…)` and our search keymap in `common()`.
- `keys.ts`: per-OS key tables (platform injected), `find`, `replace`, `findNext` / `findPrevious`, `goToLine`; `Esc` defers to an open panel / dialog; `save` targets the focused pane in diffs.
- `diffview.ts`: one view for scratch and file diffs: per-pane modified state, Save, Load, the debounced compare with its speed fallback, the close guard, the language picker. Logic worth testing goes into DOM-free modules with `node --test` tests: `diffedit.ts` (modified state per side by text comparison with the saved text: edit → modified, undo back → clean, save / load → new saved text; which buttons are shown / enabled per window kind, the save-before-close order, how a save error is shown: refused + click → status + dialog, refused + key → status only, other errors → both) and `recompare.ts` (debounce, one in flight, the 250 ms / 1 s fallback, with an injected clock).
- `dialogs.ts`: a three-button choice (Save / Discard / Cancel).

## Phases

### Phase 1 — Find / replace and go to line

1. `deps: add @codemirror/search` (package.json, lock file).
2. `keys: per-OS key tables` (DOM-free, platform injected; tests for both tables and no collisions).
3. `search: find and replace in every pane` — extension, keymap, focused-pane target, `Esc` precedence, theme tokens, scroll-sync re-align.
4. `search: go to line (Ctrl+G, Cmd+L on macOS)`.
5. Tests: frontend — replace all in the merge Result keeps chunk ranges right and is one undo step (DOM-free `EditorState` test); e2e (Linux keys) — `Ctrl+F` in a read-only pane has no replace field, `Ctrl+H` and `Ctrl+R` replace in Result, `F3` moves to the next match, `Ctrl+G 120` scrolls all panes, `Esc` closes the panel without cancelling the merge. macOS keys are covered by the table test only (e2e runs on Linux).

**Accept:** `make check` and `make e2e` green; search works in all text windows; `Esc` with a panel open never closes or cancels the window.

### Phase 2 — Language detection and picker

6. `session: DetectLanguage (names, shebang, first line)` (+ table tests).
7. `languages: id → name table, plain text again` (`langnames.ts`, `setLanguage` reset, tests).
8. `statusbar: language picker` (`langmenu.ts`; + e2e: an extension-less shell script is highlighted as Shell; picking Go from the status bar; Esc closes the menu, not the window; the merge window has it).

### Phase 3 — Editable diff panes and Save

9. `textio: shared open limit, Stamp, WriteFileAtomic` (+ tests: symlink kept and target written, mode kept, no temporary file left after success or failure, read-only folder fails with an error and leaves the file unchanged).
10. `session: file sides, SaveSide, changed-on-disk check` (+ tests: per-side EOL and trailing newline round-trip, `ErrChangedOnDisk`, `force`, `ErrNotSaveable` for a missing side and for every scratch save, checked with `errors.Is`; Show changes has no sides).
11. `gui: SaveSide` for diff and scratch, bindings; the refusal reaches the frontend in a form it can tell apart without matching the message (+ wrong-mode test from a merge window).
12. `diffview: editable panes, modified mark, per-pane Save` (`diffedit.ts` + tests).
13. `diffview: compare while editing` (`recompare.ts` + tests; scratch switches from "edited — press Refresh" to automatic too).
14. `diffview: close guard and Save / Discard / Cancel`.
15. `dirdiff: recheck one entry; refresh the row after a child saves` (`dirdiff.Recheck`, `DirDiffSession.Recheck`, `DirRecheck`, the event; Go tests: Modified → Unchanged after saving equal bytes, stats updated, recheck during the background comparison waits).
16. e2e (`scripts/e2e/diffedit.sh`): type in the right pane, `Ctrl+S` → exact file bytes (a CRLF file without a trailing newline stays so); type then undo → `●` goes, Save disabled, closing does not ask; close with edits → Discard leaves the file unchanged, Save writes it; file changed on disk → Overwrite prompt; a directory-diff child saves through `git difftool -d`'s symlink into the working tree and its row's `+N −N` changes; exit code `0`. Scratch: clicking Save shows the "not supported yet" dialog and status text, `Ctrl+S` only the status text, and no file is written.

**Accept:** `make check` and `make e2e` green.

### Phase 4 — Load file per pane

17. `session: OpenSide for diff and scratch` (+ tests: switching the file resets EOL / stamp / saveable and unties a directory-diff child from its entry; errors with `errors.Is`).
18. `gui: OpenFile with the system dialog` (+ wrong-mode test).
19. `diffview: Load buttons` — scratch loads text (one undo step); file panes ask about unsaved edits, then switch file; title, language, compare.
20. e2e: the GTK file chooser is driven through AT-SPI (type the path, Enter); a binary file shows the error dialog and leaves the pane; load in a file diff, edit, save → the new file is written, the old one untouched.

### Phase 5 — Docs

21. README (editing and saving in diffs, Load, search keys, language picker), GIT.md (difftool: the working-tree side is the one worth saving; `difftool -d` saves through its links), SCREENSHOT.md if the toolbar changed visibly.
22. `CLAUDE.md`: Stack (`@codemirror/search`), keyboard shortcuts, the mockups note (first-version reference; the status-bar language picker and pane-header buttons are newer), Bound API (`OpenFile`, `SaveSide`, `DirRecheck`, `entry-saved` event, the new `Texts` fields), the diff / scratch / directory-diff descriptions ("Diff mode: two read-only panes" → editable), Text handling (per-side EOL on save, atomic write through symlinks), "Out of scope" (drop "editing the side panes (except scratch mode)" for diffs, keep it for merge sides; in the directory diff, drop "editing files"), the frontend file list (`langnames.ts`, `diffedit.ts`, `recompare.ts`), a "Feature 3" entry in Phases, and this file in the layout.

## Finishing

1. Make sure the branch is up to date with `main` (`git fetch && git rebase origin/main`), and `make check` passes.
2. Push the branch and open a pull request into `main` (`gh pr create` if `gh` is available; otherwise print the compare URL). Use the summary of all phases as the description.
3. **Stop.** Do not merge the PR yourself; the maintainer reviews and merges it.

## Out of scope

Ignore whitespace / blank lines, text filters, copying chunks between diff panes (Meld's arrows), editing Local / Remote in a merge, actually saving scratch text (the Save button is only a refused placeholder), Save As, creating a missing directory-diff side, drag-and-drop of files, searching both panes at once, encodings other than UTF-8.

# End-to-end tests

These scripts drive the real mergediff window, so they catch behaviour that
unit tests cannot: Git integration, exit codes, line endings on disk,
keyboard handling in the webview (e.g. WebKitGTK sending Ctrl+Z twice) and
dialogs. Run them after UI changes and before upgrading Wails, CodeMirror or
other dependencies.

```
make e2e        # builds, then runs scripts/e2e/run.sh
```

## Requirements

Linux with an X11 session (they open real windows on your desktop), plus:

- `python3-pyatspi` — finds and clicks buttons through the accessibility tree
- `python3-xlib` — XTest key presses and mouse wheel (real modifier keys)
- `wmctrl` — raises the window so key presses reach it
- `xprop` (x11-utils) — reads the window state (maximized)
- `git`

`run.sh` checks these first and exits 2 if something is missing. The
scripts are not part of `make check` or CI, which have no display.

### X11 only, no Wayland yet

Log in to an **X11 session** to run them (tested on Linux Mint 22.3 / X11).
In a Wayland session GTK4 opens mergediff as a native Wayland window, which
`wmctrl`, `xprop`, XTest and the screen-pixel checks cannot see. The scripts
then fail with "window not found" or ui.py's "refusing to send input"; they
never type into another window. Only the AT-SPI parts (finding and clicking
buttons, reading text) work on Wayland.

Probable fix, not yet tried: start the app with `GDK_BACKEND=x11` when
`WAYLAND_DISPLAY` is set (in `start_app`, `lib.sh`), so it runs through
XWayland where the X11 tools work. Whether screen pixels can be read under
XWayland is unverified. The app itself is not X11-specific.

## Files

- `run.sh` — preflight checks, runs every script, overall status
- `cli.sh` — the command line through the real binary: the version its
  build embeds, a usage error's exit code and streams, the real config
  path, reserved words as file names (`-- help version`, `./resolve`, not
  first) opening a diff, and `-o M -- help L R` opening a merge. Every help
  text and usage error is checked in Go instead (`TestCommandLine` in
  `cli_test.go`), so `make check` and CI catch a changed message
- `mergetool.sh` — `git mergetool` on a real conflicting merge (LF and CRLF
  files): resolve and save (exit 0, file staged), "From Remote only",
  cancel and save-with-conflicts (Git keeps the conflict), `--auto-apply`
  output equals the engine's
- `shortcuts.sh` — F7 / Shift+F7, Ctrl+Shift+A and its single-step undo,
  Ctrl+S with and without conflicts, Esc in dialogs and windows, undo not
  touching earlier typing, the diff window
- `firstchange.sh` — windows open on their first change: a merge on its
  first unresolved conflict (or first change with `--auto-apply` and none
  left), a diff on its first change with the caret in the right pane (F7
  goes on to the second), identical files at line 1; typing right after
  opening and saving proves where the caret landed
- `settings.sh` — `mergediff settings` (set keeps comments, bad values
  leave the file alone), a dark theme and maximized window from the config
  file, `--theme` / `--window-state` overriding it, no frame painted in the
  wrong theme at startup (the other theme's exact toolbar colour, so the GTK
  theme's background before the first paint does not count), a broken
  config (exit 2)
- `search.sh` — find / replace and go to line with the Linux keys: no
  replace field in a read-only pane, Ctrl+H / Ctrl+R, replace all reaching
  the saved file, F3 / Shift+F3, Ctrl+G scrolling all panes, Esc closing a
  panel before it would cancel or close the window
- `language.sh` — language detection from a shebang and the status bar's
  language menu in diff, scratch and merge windows (Esc closes the menu
  only)
- `diffedit.sh` — editing and saving in a diff of files: a Save per pane
  and Ctrl+S, each file's own line endings, undo back to the saved text,
  Save / Discard / Cancel on close, a file changed on disk, and saving a
  file opened from `git difftool -d` into the working tree (its row
  follows; closing the list first asks while it has unsaved edits)
- `connectors.sh` — connectors in 2-way diffs: one band per change in a diff
  of files (modified, deleted, added) and in scratch mode, following the
  comparison shown (typing compares again, undo, F5, identical texts). The
  bands are SVG, which AT-SPI does not expose: a visually hidden status
  ("3 connectors") is read instead
- `load.sh` — Load per pane through the GTK file dialog: a file pane
  switches to the file (title, compare, Save in its line endings, no undo
  back), a binary file is refused, unsaved edits are asked about first,
  scratch takes the text in one undo step and the language follows
- `copypath.sh` — copy path: `⧉` and the `▾` menu in a diff inside a
  temporary repository (common folder, repository path without its folder
  name, full path; Enter, digits, Esc closing only the menu), Ctrl+Shift+C
  and Ctrl+Alt+Shift+C, the choices after Load, a merge's Result-only
  control without a common-folder row, and `git difftool -d` (entry path,
  the working-tree side's real path, the temporary left side). The
  clipboard is checked by pasting into an editable pane and saving it
- `copylists.sh` — copy path in the list windows: the control in the
  selected row only (directory diff and Conflicts window), the menu's
  choices (path in the comparison, both full paths, a missing side's
  reason, the repository path from the right side), Ctrl+Shift+C and the
  menu from the list and the filter box, `↓` moving the control, Esc
  closing the menu before clearing the filter and closing the window,
  `git difftool -d`'s working-tree side, no control with two rows
  selected, and a conflicted file deleted on disk. The clipboard is checked
  by pasting into the filter box
- `nextfile.sh` — F7 twice at a file's last change: in a directory-diff
  file (the notice, the switch in the same window, back with Shift+F7
  landing on the last change, the notice timing out, a key in between,
  unsaved edits asked about, a file open elsewhere skipped, a filtered
  list, a folded group) and in merge windows of the Conflicts window; no
  notice in a plain diff
- `scratch.sh` — `mergediff` without arguments: typing into both panes
  compares them, Refresh by F5, Ctrl+Enter and the button, Save refused (a
  dialog on a click, the status bar for Ctrl+S), Esc not closing, Close
  exiting 0
- `dirdiff.sh` — the directory diff on `testdata/dev/dirdiff`: double-click
  and End + Enter open files in their own windows, a file that cannot be
  opened says why, Esc closes the list and its windows (exit 0); then
  `git difftool -d` on a temporary repository (modified, added, deleted)
  opens the list, a file opens, and Git exits 0 when the list closes
- `resolve.sh` — `mergediff resolve` on the mockups' conflicted repository
  (`scripts/dev/conflict-repo.sh`): rows selected by real clicks (also in
  the grouped list), Accept Theirs on a binary file (bytes checked), Ctrl+click
  multi-select and its confirmation, modify/delete buttons (`git rm`), F5
  after resolving in a terminal, Ctrl+Shift+T; Show changes opens a diff
  window; a file edited since Git stopped is flagged and accepting it asks
  first; double-click opens the merge window (branch names in its headers,
  row locked, a second double-click focuses it), closing the list with an
  unsaved merge asks, Save stages the file and refreshes the list; the
  all-resolved banner and Copy; exit 0 from the window's close button when
  all are resolved, exit 1 with conflicts left, exit 2 outside a
  repository, "no conflicts" with exit 0
- `show.sh` — `mergediff show` on `scripts/dev/history-repo.sh`'s repository:
  exit 2 outside a repository, for an unknown revision, a path outside the
  tree and a tree; the header, chips, rename and Lines labels; a file opens
  in a read-only window with the revisions in its pane headers; F7 twice
  moves to the next file (a binary one is skipped); a blocked row says why;
  closing asks while a file is open; a merge's parent picker; a path limit;
  an empty commit
- `log.sh` — `mergediff log` on `scripts/dev/log-repo.sh`'s repository: exit
  codes and usage errors (no commits yet, an empty range, `-n`, Git's log
  options), the commit list and the selected commit's panel, a file window,
  a commit in its own Show window where F7 twice moves to the next file,
  closing the log closes them all, `-n 5`, a range, a path limit, paging to
  the end, and a generated 5,000-commit history opened and scrolled to its
  end within 10 s each; Enter in its filter moving to the commits
- `compare.sh` — `mergediff compare` on `scripts/dev/log-repo.sh`'s
  repository: exit codes and usage errors (outside a repository, an unborn
  HEAD, no merge base, an unknown revision, no or three revisions, `-n`),
  identical revisions, one revision against HEAD, the `A...B` window (names,
  merge base, counts, every status), a file window with the merge base and B
  in its pane headers and F7 twice to the next file it can open, a count's
  log window and a Show window from it, F5 after the branch moved, and
  closing (it asks, then closes all four windows)
- `perf.sh` — a 10,000-line merge with ~430 changes: time to interactive,
  responsiveness right after fast scrolling, typing and "apply all", saving;
  and a 20,000-file directory diff (500 changed) shown within 3 s of starting
- `gen-large.py` — generates that merge (`gen-large.py DIR [LINES]`), also
  handy for manual checks
- `gen-dirs.py` — generates two directory trees for the directory diff
  (`gen-dirs.py DIR [FILES] [CHANGED]`, default 20,000 and 500)
- `lib.sh` — shared helpers (`check`, `ui`, `start_app`, …)
- `ui.py` — the driver: `wait`, `dump`, `click NAME[#N]`, `key COMBO`,
  `type TEXT`, `scroll X Y N`, `clickat X Y`, `clickin TITLE X Y`,
  `modclickin ctrl|shift TITLE X Y`, `dblclickin TITLE X Y`,
  `pixel X Y`, `find TEXT`, `samples TITLE SECS`

The scripts use their own config file (`XDG_CONFIG_HOME` points into a
temporary directory), so your settings never affect them. `ui.py` refuses
to send keys, clicks or wheel events unless a mergediff window is active,
so input can never land in another application. mergediff's window
titles end with ` — mergediff` (`<subject> · <Kind> — mergediff`, e.g.
`a.txt ↔ b.txt · Diff — mergediff`); scripts match a window by its full
title or a part of it (`wmctrl` matches substrings), and `app_windows`
counts the titles with that ending whose process is mergediff.

Every app run and UI step is time-limited (`APP_TIMEOUT`, default 60 s), so
a step that fails reports `FAIL` instead of leaving a window open. Ctrl+C stops a script, or the whole `run.sh`, at
once and closes its window.

## Writing checks

Buttons (and the directory view's filter chips and checkboxes) are found by
their accessible name, which is their visible label
(`Save`, `↓ Conflict`) or, for symbol-only buttons, their tooltip
(`Next change (F7)`, `Ignore this change`). Several buttons can share a
name; `NAME#N` picks the N-th in page order: toolbar, then the Local→Result
strip, then the Result→Remote strip. `ui.py dump` lists them. While a
dialog is open only its buttons are listed (the page behind it is inert). Keep the
windows on screen and avoid typing while the scripts run.

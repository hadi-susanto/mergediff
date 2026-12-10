# mergediff

A lightweight, cross-platform **diff and merge tool for everyday code review**,
inspired by the JetBrains merge tool. Besides a **3-way merge** and editable
**2-way** and **directory** diffs, it reads Git directly: `mergediff show`,
`log` and `compare` open a commit, a range of history or two branches with the
files they changed, and `mergediff resolve` lists all of a merge's conflicts in
one window. It never changes your commits. One small binary for Windows, macOS
and Linux that also works as a Git `mergetool` and `difftool` (see
[Git integration](GIT.md)).

- Three panes, **Local | Result | Remote**, with an editable Result in the middle
- Non-conflicting changes applied in one click (and undone in one step)
- Per-change `»` / `«` apply and `×` ignore buttons; applying both sides of a
  conflict inserts both (local first)
- Line and word-level highlighting, connectors between matching changes,
  chunk-aligned scrolling
- Syntax highlighting by file name or shebang; light and dark themes that follow the
  system or a setting
- A directory diff: every changed file of two directories (or of
  `git difftool -d`) in one list, each opening in its own diff window
- A Conflicts window for a merge, rebase, cherry-pick or revert that stopped
  with conflicts (`mergediff resolve`): every conflicted file with what each
  branch did to it, *Accept Yours* / *Accept Theirs* for several files at once,
  or *Merge…* one in the 3-way view
- A Git commit window (`mergediff show`): the commit's message and refs, the
  files it changed (renames included), each opening in a read-only diff of the
  file before and after the commit
- A history window (`mergediff log`): a branch's or a range's commits on the
  left, the selected one's message and files on the right, more loaded as you
  scroll; a commit opens in a show window of its own
- A comparison of two revisions (`mergediff compare`): every file that
  differs between two branches, tags or commits (or what a branch changed
  since it left another, `A...B`), with the commit counts each way opening
  the log
- Editable 2-way diffs: each pane has its own *Load* and *Save*, and the
  texts are compared again as you type
- Windows open on the first change (a merge on its first unresolved conflict)
- `F7` twice at the last change moves to the list's next file in the same
  window (a directory diff's files, the Conflicts window's merges), as in
  JetBrains IDEs
- Copy a pane's file name, or its path from the common folder, the
  repository root or in full, from the pane header (`⧉` / `▾`) or the keyboard;
  the same for the selected file of a directory diff or the Conflicts window
- A scratch mode for comparing pasted text (`mergediff` without arguments)
- Find / replace and go to line in every text pane, and a language picker
  in the status bar (detected from the file name or a shebang)
- Keeps the file's line endings (LF / CRLF) and trailing newline
- Handles files of 10,000+ lines without lag

![mergediff, light theme](docs/screenshots/mergediff-light.png)

More in [SCREENSHOT.md](SCREENSHOT.md): the dark theme, copying a file's path,
the Conflicts window and the directory diff.

## Installation

### Download a release

Download the file for your platform from the
[Releases](https://github.com/hadi-susanto/mergediff/releases) page and make
`mergediff` available on your `PATH` (see the notes below):

| Platform                        | File                                                      |
|---------------------------------|-----------------------------------------------------------|
| Windows (x64)                   | `mergediff_<date>_windows_amd64.zip` (`mergediff.exe`)    |
| macOS (Apple silicon and Intel) | `mergediff_<date>_darwin_universal.zip` (`mergediff.app`) |
| Linux (x64)                     | `mergediff_<date>_linux_amd64.tar.gz` (`mergediff`)       |
| Debian / Ubuntu (x64)           | `mergediff_<date>_linux_amd64.deb`                        |

Check a download against `SHA256SUMS.txt` with `sha256sum -c --ignore-missing SHA256SUMS.txt`.

Platform notes:

- **Windows:** put `mergediff.exe` in a folder on your `PATH`. It needs the
  Microsoft Edge WebView2 runtime, which Windows 10 and 11 normally include.
- **macOS:** move `mergediff.app` to `/Applications` and link its binary
  onto your `PATH` for the command line and Git:
  `sudo ln -sf /Applications/mergediff.app/Contents/MacOS/mergediff /usr/local/bin/mergediff`.
  The app is not signed or notarized yet. If macOS blocks the first run,
  allow it under *System Settings → Privacy & Security* ("Open Anyway"), or
  run `xattr -dr com.apple.quarantine /Applications/mergediff.app`.
- **Linux:** put `mergediff` in a folder on your `PATH`. It needs GTK 4 and
  WebKitGTK 6.0 at runtime, e.g. on Ubuntu 24.04 or later:
  `sudo apt install libgtk-4-1 libwebkitgtk-6.0-4`.
- **Debian / Ubuntu:** `sudo apt install ./mergediff_<date>_linux_amd64.deb`
  installs the binary to `/usr/bin`, a desktop entry and icon, and pulls in the
  GTK 4 and WebKitGTK 6.0 runtime libraries (Ubuntu 24.04 or later).

### Build from source

Prerequisites: Go (latest stable), Node.js LTS with npm, the Wails v3 CLI at the
version in `go.mod`, and on macOS/Linux a C toolchain (Xcode command-line
tools; gcc + pkg-config). Linux also needs `libgtk-4-dev libwebkitgtk-6.0-dev`.

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
git clone https://github.com/hadi-susanto/mergediff.git
cd mergediff
make deps     # Go modules, npm packages, wails3 doctor
make build    # → bin/mergediff (bin/mergediff.exe on Windows)
```

On macOS, `make build UNIVERSAL=1` builds one binary for arm64 and amd64, and
`wails3 task darwin:create:app:bundle` then wraps it in `bin/mergediff.app`
(as the release does).

## Usage

```
mergediff BASE LOCAL REMOTE -o MERGED [--auto-apply]    3-way merge
mergediff LEFT RIGHT                                    2-way diff (editable)
mergediff LEFTDIR RIGHTDIR                              directory diff (git difftool -d)
mergediff resolve [--auto-apply] [--] [PATH...]         conflicts of a stopped merge, in this repository
mergediff show [REV] [-- PATH...]                       one Git commit and the files it changed
mergediff log [RANGE] [-n N] [-- PATH...]               Git history, a commit at a time
mergediff compare A [B] [-- PATH...]                    the files that differ between two Git revisions
mergediff                                               scratch diff of pasted text
mergediff settings [list | get KEY | set KEY VALUE | unset KEY | path]
mergediff completion bash|zsh                           print a shell completion script
mergediff help [COMMAND]                                this help, or one command's help
mergediff version                                       same as --version
mergediff --help | --version
```

Any window can also take `--theme system|light|dark` and
`--window-state normal|maximized` (see [Settings](#settings)).

`help`, `version`, `settings`, `resolve`, `show`, `log`, `compare` and
`completion` are **reserved words**: as the first path they name a command, not a file. To use a file with one of these
names, put `--` before the paths (preferred) or write `./help`:

```sh
mergediff -- help other.txt              # diff of the files "help" and "other.txt"
mergediff -o MERGED -- help local remote # options go before "--"
```

Everything after `--` is a path, so options such as `-o` must come before it.
Git's `mergetool` / `difftool` commands pass temporary file names, so they
are not affected.

- **Merge:** the Result pane starts with the BASE text. Apply changes with the
  gutter buttons, or all non-conflicting ones with *✦ Apply non-conflicting
  changes* (its `▾` menu limits it to Local or Remote). `--auto-apply` applies
  them at startup. Conflicts always start as the base text, and you can edit
  the Result freely. `↑` / `↓` move between changes, *↑ Conflict* / *↓ Conflict* between conflicts. *Save* writes
  MERGED.
- **Diff:** two editable panes with the differences highlighted, compared
  again 300 ms after you stop typing (very large diffs fall back to `F5`).
  The files on the command line are just the ones the window starts with:
  - **Save** (in each pane's header, or `Ctrl+S` for the focused pane) writes
    that file in its own line endings, through a temporary file renamed over
    it (symlinks are followed). A `●` before the file name marks unsaved
    edits; undoing back to the saved text clears it. If the file changed on
    disk since it was opened, Save asks before overwriting it.
  - **Load** opens another file into the pane (asking first about unsaved
    edits). The pane then shows, compares and saves that file; its undo
    history starts fresh.
  - Closing with unsaved edits asks *Save*, *Discard* or *Cancel* per file.
- **Directory diff:** when both arguments are directories, one window lists
  the files that differ, sorted by path, with their status (**M**odified,
  **A**dded, **D**eleted, or **!** when a file cannot be read) and the lines
  added and removed. Double-click a file or press `Enter` to open it in a
  diff window of its own; added and deleted files open with the missing side
  empty. Filter by path, pick a status with the chips, *Show unchanged*
  files, or *Group by directory*. Binary files, invalid UTF-8 and files over
  5 MB are listed but cannot be opened. Large directories show a
  "Comparing…" count while they are read. Files opened from the list can be
  edited and saved like any diff; saving updates the file's row. Closing the
  list closes the files opened from it, asking first while one is open
  (about its unsaved edits, if it has any). A directory and a file together are a usage error.
- **Show:** `mergediff show [REV] [-- PATH...]`, run inside a Git working
  tree, opens `REV` (default `HEAD`: a hash, branch, tag, `HEAD~3`, ...). The
  header has the subject, refs, author, date and message; the list has the
  files the commit changed, with their status (**M**odified, **A**dded,
  **D**eleted, **R**enamed) and lines, the filters of the directory diff and
  `Group by directory`. `PATH...` (relative to the current directory) limits
  the files. Double-click a file or press `Enter` to open it in a read-only
  diff window of the file before and after the commit; `F7` twice at its last
  change loads the next file. A merge commit is compared with its first
  parent; *Changes against* picks another. Binary files, symlinks,
  submodules and files over 5 MB are listed but cannot be opened. It reads
  the repository and never changes it. Closing the list closes the files
  opened from it, asking first while one is open.
- **Log:** `mergediff log [RANGE] [-n N] [-- PATH...]`, run inside a Git
  working tree, lists `HEAD`'s history, a branch's (`log main`), or a range:
  `A..B` (in B, not in A) or `A...B` (in either, not both); `-n N` stops at N
  commits and `PATH...` keeps the commits that change those paths. The
  commits are on the left, loaded as you scroll, with a filter (subject,
  author, hash, refs) over those loaded; the selected commit's header and
  files are on the right, exactly as in *Show*. `Enter` or `→` moves to the
  files, `←` back; a file opens in a read-only diff window; double-click a
  commit (or `Ctrl+Enter`) to open it in a show window of its own, where
  `F7` twice moves between its files. `F5` reloads. A range with no commits
  prints `mergediff: no commits to show` and exits `0`.
- **Compare:** `mergediff compare A [B] [-- PATH...]` (or `A..B`, the same)
  lists every file that differs between revisions A (left) and B (right;
  `HEAD` when left out), in the list of *Show*; `A...B` starts from their
  merge base, as `git diff A...B`: what B changed since it left A. The header
  shows both commits (and the merge base) and counts the commits in B not in
  A and the other way round; click a count to open them in a log window. A
  file opens in a read-only diff labelled with the names (`main (3f2a1b9)`),
  and `F7` twice moves between files; `F5` resolves the names again. Two
  revisions with the same files open an empty list (`No differences`).
- **Resolve:** run inside a Git working tree stopped by conflicts (a merge,
  rebase, cherry-pick, revert or `git stash pop`). The window names the
  operation ("Merging origin/main into feature/checkout") and lists every
  conflicted file, or those under `PATH...`, with what *Yours* and *Theirs*
  (labelled with the branch names) did to it. Select files (`Ctrl`/`Shift`+click
  for several) and:
  - **Merge…** (double-click or `Enter`): opens the file in the 3-way merge
    view in a window of its own, with base / yours / theirs from Git.
    *Save* writes the file and `git add`s it. `--auto-apply` applies to these
    windows. While it is open the file cannot be accepted.
  - **Accept Yours / Accept Theirs**: takes that side's whole file
    (`git checkout --ours|--theirs` and `git add`, or `git rm` when that side
    deleted it). Several files ask first. For a modify/delete conflict the
    buttons say what they do ("Keep modified (yours)", "Delete (theirs)") and
    *Show changes* compares the original with the side that kept the file.
  - Binary files, symlinks and files that are not valid UTF-8 can only be
    accepted; submodules are left to Git.

  While rebasing, *Yours* is your commit being replayed and *Theirs* is the
  branch you rebase onto (Git's "ours" and "theirs" are the other way round).
  A file you edited by hand since Git stopped is flagged, and accepting or
  saving over it asks first. Files resolved meanwhile in a terminal show as
  resolved after `F5`. When none are left, a banner shows the command that
  finishes the operation (e.g. `git merge --continue`) with a *Copy* button;
  mergediff never runs it, nor any Git command other than `checkout --ours /
  --theirs`, `add` and `rm` on the conflicted files. It needs `git` 2.11 or
  later on the `PATH`.
- **Scratch:** started without arguments, mergediff opens two empty, editable
  panes. Paste or type text into both, or *Load* a file into either; they
  are compared as you type (*⟳ Refresh*, `F5` or `Ctrl+Enter` compares at
  once). Pick the syntax highlighting in the status bar. Scratch text cannot
  be saved yet: *Save* says so.

Every diff and merge window opens on its **first change**: a merge on its
first unresolved conflict (or its first change when none is left), a diff
with the cursor in the right pane. `F7` then goes on to the next one.

**Next file:** in a file opened from a directory diff, a Show or Compare
window, or a merge opened from the Conflicts window, `F7` (or `↓`) at the last change shows
"Press F7 again to go to the next file: …" for 3 seconds. Pressing it again
while that is shown loads the next file of the list into the same window,
on its first change; `Shift+F7` at the first change goes back, landing on
the previous file's last change. Unsaved edits are asked about first. The
list's order is the one you see (filter, chips, grouping, folded groups),
and files already open in another window are skipped. Any other key or
click cancels it, and holding F7 down stops at the last change. Show changes windows, plain diffs (`mergediff LEFT RIGHT`,
`git difftool` without `-d`) and a diff whose pane was switched with *Load*
stay put.

**Copy path:** each file pane's header (both panes of a diff, the Result of a
merge) has `⧉`, which copies the file name, and `▾`, a menu of every form,
each showing the text it copies:

| Choice                    | Example                                                                          |
|---------------------------|----------------------------------------------------------------------------------|
| File name                 | `api.go`                                                                         |
| Path from common folder   | `path-a/file-a.txt` for `/data/path-a/file-a.txt` vs `/data/path-b/other.txt`    |
| Path from repository root | `internal/gui/api.go` (Git's form, without the repository's folder name)        |
| Full path                 | `/home/me/mergediff/internal/gui/api.go`                                         |

Symlinks are resolved first, so the working-tree side of `git difftool -d`
copies its real path. In a file opened from a directory diff, the common
folder is the file's path in the comparison. A choice that does not apply is
disabled with the reason ("not in a Git repository"); a merge has no common
folder. The repository is found by looking for `.git` above the file; no Git
command is run.

The directory diff and the Conflicts window have the same control after the
**selected file's** name (one file at a time: none while several rows are
selected), with the same keys, also from the filter box. To copy another
file's path, select its row. The directory diff offers the file name, its
path in the comparison, its path from the repository root (taken from the
right side, the working tree in `git difftool -d`, else the left) and each
side's full path; the Conflicts window the file name, its repository path and
its full path in the working tree.

Files must be UTF-8 text; binary files and invalid UTF-8 are rejected (in
`mergediff resolve` they can still be accepted whole). A missing BASE (Git's
add/add conflicts) is treated as empty.

Exit codes:

| Code | Meaning                                                                                                                  |
|------|--------------------------------------------------------------------------------------------------------------------------|
| `0`  | merge saved with all conflicts resolved, the diff, directory, scratch, show, log or compare window closed, or a `settings` command succeeded |
|      | `resolve`: no conflicts left within its paths when the window closed, or none to begin with ("no conflicts to resolve")  |
|      | `log`: no commits in its range ("no commits to show")                                                                    |
| `1`  | cancelled, or closed with unresolved conflicts or unsaved changes                                                        |
|      | `resolve`: closed with conflicts left                                                                                    |
| `2`  | usage, I/O or config file error (message on stderr)                                                                      |
|      | `resolve`, `show`, `log`, `compare`: outside a Git working tree, or Git missing or older than 2.11                       |
|      | `show`, `log`, `compare`: unknown revision; `log`, `compare`: a repository with no commits yet; `compare`: no merge base |

Keyboard shortcuts (Cmd instead of Ctrl on macOS):

| Keys                | Action                                                                            |
|---------------------|-----------------------------------------------------------------------------------|
| `Ctrl+S`            | save (in a diff: the focused pane)                                                |
| `F7` / `Shift+F7`   | next / previous change; twice at the last / first: the list's next / previous file |
| `Ctrl+Shift+A`      | apply all non-conflicting changes                                                 |
| `Ctrl+Z`            | undo (an "apply all" is one step)                                                 |
| `Esc`               | cancel (asks first about unsaved edits); closes a diff, not a scratch window      |
| `F5` / `Ctrl+Enter` | compare again (diff and scratch)                                                  |
| `Ctrl+Shift+C`      | copy the file name of the focused pane (a merge: the Result)                      |
| `Ctrl+Alt+Shift+C`  | open the copy-path menu (`Cmd+Option+Shift+C` on macOS): `↑` / `↓`, `Enter` or `1`–`9` copy that row, `Esc` closes |

`Ctrl+C` still copies the selected text. If your desktop takes
`Ctrl+Alt+Shift+C` for itself, use the `▾` button in the pane header.

Search, in the focused pane (or the last one clicked); each follows its
platform's convention:

| Action                  | Windows / Linux                 | macOS                         |
|-------------------------|---------------------------------|-------------------------------|
| find                    | `Ctrl+F`                        | `Cmd+F`                       |
| replace                 | `Ctrl+H` or `Ctrl+R`            | `Cmd+Option+F` or `Cmd+R`     |
| next / previous match   | `F3` / `Shift+F3` (or `Enter`)  | `Cmd+G` / `Cmd+Shift+G`       |
| go to line              | `Ctrl+G`                        | `Cmd+L`                       |
| close the search bar    | `Esc`                           | `Esc`                         |

Replace works in editable panes (the merge Result, diff and scratch panes);
the merge's Local and Remote panes can only be searched.

In the directory diff:

| Keys                      | Action                                                         |
|---------------------------|----------------------------------------------------------------|
| `↑` / `↓`, `Home` / `End` | move the selection                                             |
| `Enter` or double-click   | open the selected file (on a directory header: fold / unfold)  |
| `←` / `→`                 | fold / unfold a directory (Group by directory)                 |
| `F7` / `Shift+F7`         | open the next / previous file                                  |
| `Ctrl+Shift+C`            | copy the selected file's name                                  |
| `Ctrl+Alt+Shift+C`        | open its copy-path menu                                        |
| `Ctrl+F`                  | filter by path                                                 |
| `Esc`                     | clear the filter; with an empty filter, close the window       |

In the Conflicts window (`mergediff resolve`):

| Keys                      | Action                                                         |
|---------------------------|----------------------------------------------------------------|
| `Enter` or double-click   | merge the selected file in a window of its own                 |
| `Ctrl+Shift+Y`            | accept yours for the selected files                            |
| `Ctrl+Shift+T`            | accept theirs for the selected files                           |
| `Ctrl`/`Shift`+click      | select several files                                           |
| `F5`                      | re-read the conflicts from Git                                 |
| `Ctrl+Shift+C`            | copy the selected file's name (one file selected)              |
| `Ctrl+Alt+Shift+C`        | open its copy-path menu                                        |
| `Ctrl+F`                  | filter by path                                                 |
| `Esc`                     | clear the filter; with an empty filter, close the window       |

## Settings

Settings live in a TOML file. Run `mergediff settings path` to find it:

| OS      | Config file                                                                     |
|---------|---------------------------------------------------------------------------------|
| Linux   | `~/.config/mergediff/config.toml` (or `$XDG_CONFIG_HOME/mergediff/config.toml`) |
| macOS   | `~/Library/Application Support/mergediff/config.toml`                           |
| Windows | `%AppData%\mergediff\config.toml`                                               |

| Key            | Values                    | Default  | Meaning                                                  |
|----------------|---------------------------|----------|----------------------------------------------------------|
| `theme`        | `system`, `light`, `dark` | `system` | colour theme; `system` follows the OS light/dark setting |
| `window-state` | `normal`, `maximized`     | `normal` | window state at startup                                  |

```toml
# ~/.config/mergediff/config.toml
theme = "dark"
window-state = "maximized"
```

Edit the file by hand, or from the command line. Comments and other lines
are kept:

```sh
mergediff settings                       # list: value, where it comes from, allowed values
mergediff settings set theme dark
mergediff settings get theme
mergediff settings unset theme           # back to the default
```

A command-line flag overrides the file for one run, e.g.
`mergediff --theme light a.txt b.txt`. A file with an unknown key or an
invalid value is an error (exit `2`, naming the file), so typos don't go
unnoticed. On Linux the window's title bar keeps the system theme; the
content follows the setting.

`mergediff settings` itself does not take `--theme` or `--window-state`
(it tells you the `settings set` command instead); `mergediff help settings`
lists its commands. To compare a file named `settings`, see
[reserved words](#usage).

## Git integration

Set mergediff up as Git's merge and diff tool:

```sh
git config --global merge.tool mergediff
git config --global mergetool.mergediff.cmd 'mergediff "$BASE" "$LOCAL" "$REMOTE" -o "$MERGED"'
git config --global mergetool.mergediff.trustExitCode true
git config --global diff.tool mergediff
git config --global difftool.mergediff.cmd 'mergediff "$LOCAL" "$REMOTE"'
```

Then `git mergetool` resolves conflicts, `git difftool` shows changes file
by file and `git difftool -d` shows them all in one directory diff.
`mergediff resolve`, `show`, `log` and `compare` need no configuration; to
run them as `git resolve`, `git showgui`, `git loggui` and `git comparegui`:

```sh
git config --global alias.resolve '!f() { cd "${GIT_PREFIX:-.}" && mergediff resolve "$@"; }; f'
git config --global alias.showgui '!f() { : git show ; cd "${GIT_PREFIX:-.}" && mergediff show "$@"; }; f'
git config --global alias.loggui '!f() { : git log ; cd "${GIT_PREFIX:-.}" && mergediff log "$@"; }; f'
git config --global alias.comparegui '!f() { : git diff ; cd "${GIT_PREFIX:-.}" && mergediff compare "$@"; }; f'
```

The `: git log ;` at the start does nothing when the alias runs; in bash it
tells Git's own completion to complete the alias like `git log`, so
`git loggui ma<Tab>` completes `main` and `git loggui main..fe<Tab>` a range,
with no mergediff completion script. If you set these aliases before, run
the lines again. Git's completion then also offers `git log`'s options
(`--graph`, …), which mergediff does not take. zsh's own Git completion
ignores the hint and offers file names; there, use
`mergediff log ma<Tab>` with mergediff's [completion](#shell-completion).

[GIT.md](GIT.md) explains each of them, the exit codes Git sees, useful
options and troubleshooting.

## Shell completion

`mergediff completion bash` or `mergediff completion zsh` prints a
completion script. Once it is loaded, `Tab` completes mergediff's commands,
options and setting values, and Git revisions and ranges for `show`, `log`
and `compare`:

```
mergediff co<Tab>                         → compare
mergediff compare main...feat<Tab>        → main...feature/checkout
mergediff log v1..<Tab>                   → v1..HEAD  v1..main  v1..v2 …
mergediff --theme <Tab>                   → system  light  dark
mergediff settings set window-state <Tab> → normal  maximized
```

Revisions complete only inside a Git working tree. Generate the script
again after upgrading mergediff, so it knows new commands and settings.

**bash** (3.2 or later; the `bash-completion` package is optional):

```sh
source <(mergediff completion bash)     # this session; add the line to ~/.bashrc to keep it
# or, loaded on demand by the bash-completion package:
mergediff completion bash > ~/.local/share/bash-completion/completions/mergediff
```

On macOS, `/bin/bash` (3.2) works with the `~/.bashrc` line; the on-demand
form needs `bash-completion@2` from Homebrew. On Windows, use Git Bash and
the `~/.bashrc` line.

**zsh**: save the script as `_mergediff` in a directory of `fpath`, then
rebuild the completion cache:

```sh
mergediff completion zsh > "${fpath[1]}/_mergediff"
rm -f ~/.zcompdump; compinit
```

Or use a directory of your own, added to `fpath` before `compinit` runs in
`~/.zshrc`; with Oh My Zsh, `~/.oh-my-zsh/completions/_mergediff`. You can
also load it in `~/.zshrc` with `source <(mergediff completion zsh)`, after
`compinit`.

## Development

```
make help              # list targets
make dev               # run with hot reload on testdata/dev (ARGS="..." for other files,
                       #   e.g. ARGS="testdata/dev/dirdiff/left testdata/dev/dirdiff/right")
make dev-resolve       # the Conflicts window on a freshly conflicted sample repository
make dev-dirdiff       # the directory diff of testdata/dev/dirdiff
make dev-difftool      # a real git difftool -d on a fresh sample repository with changes
make dev-show          # mergediff show on a fresh sample repository with history (REV=v1)
make dev-log           # mergediff log on a fresh repository of ~300 commits (RANGE=…)
make dev-compare       # mergediff compare main...feature/checkout-session on it (A=… B=… DOTS=..)
make build             # production binary in bin/
make check             # go vet, gofmt check, type-check, Go and frontend tests
make test              # clean, check (uncached), then end-to-end tests
make e2e               # build, then end-to-end UI tests only (Linux/X11)
make version           # version string a build would embed
make clean             # remove build output and Wails' task cache
```

- Go code lives in `internal/` (`cliargs`, `command`, `gui`, `session`, `config`,
  `textio`, `diff`, `merge`, `dirdiff`, `gitexec`, `gitconflict`, `githistory`; `testrepo` for tests); the
  root package only wires them together: parse the arguments (`cliargs`), run the
  command (`command`), open the window (`gui`, the only package using Wails).
- The frontend (`frontend/src`) is vanilla TypeScript with CodeMirror 6. Logic
  modules are DOM-free and tested with `node --test`.
- End-to-end tests (`make e2e`, Linux/X11) drive the real window with
  `git mergetool`, `git difftool -d` and `mergediff resolve`; see
  [scripts/e2e/README.md](scripts/e2e/README.md).

### Versions

Versions are dates with the commit: `mergediff --version` prints e.g.
`mergediff 2026-11-19 (a1b2c3d)`. Local builds use today's UTC date and add
`-dirty` when the working tree has uncommitted or untracked files. Builds
without the Makefile (`go run .`) report `dev (unknown)`.

## Releasing

Releases are tagged `vYYYY-MM-DD`, at most one per day. From an up-to-date
`main`:

```sh
make release-dry-run   # checks only: shows what would be tagged
make release           # tags today's date and pushes the tag (YES=1 skips the prompt)
```

`make release` stops at the first failed check: the branch must be `main`,
the working tree clean (untracked files count), `main` equal to
`origin/main`, today's tag unused locally and on `origin`, and `make check`
green. It never moves an existing tag.

Pushing the tag starts the [release workflow](.github/workflows/release.yml)
([Actions](https://github.com/hadi-susanto/mergediff/actions)): it runs the
tests, builds Windows, macOS (universal, as `mergediff.app`) and Linux
binaries plus a Debian package, and publishes a GitHub Release named
`mergediff YYYY-MM-DD (commit)` with the archives, the `.deb`,
`SHA256SUMS.txt` and the commits since the previous release.

## License

[MIT](LICENSE)

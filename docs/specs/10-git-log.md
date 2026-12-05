# Feature 8 — Browse history: `mergediff log`

> **Status: DONE (revision 2, 2026-12-05; built 2026-12-05, see "As built").** Second of three specs; needs Feature 7 (docs/specs/09-git-show.md, as built: `internal/gitexec`, `internal/githistory`, `ShowSession`, the file list of a commit, read-only file windows, the `revision` copy kind, per-command help). Visual reference: `docs/mockups/mergediff-log-{light,dark}.png` (approved).

Instructions for Claude Code. Read this file together with `CLAUDE.md`, `docs/architecture.md` and spec 09; everything in `CLAUDE.md` still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match (Phase 3).

## Goal

`mergediff log [RANGE] [-n N] [-- PATH...]` opens a window with a commit list on the left and the selected commit on the right: its header and its changed files, the same view as `show`. Opening a file shows the read-only diff of that file in that commit; double-clicking a commit opens it in its own `show` window. It is a browser: choose a commit, read its change, open the next one. It is not a Git GUI: no graph, no actions on commits.

Read-only, like `show`: it never changes the repository.

## Command line

```
mergediff log                         # history of HEAD
mergediff log REF                     # a branch, tag or any commit-ish: its history
mergediff log A..B                    # commits reachable from B and not from A
mergediff log A...B                   # commits reachable from either A or B, not both
mergediff log -n N                    # at most N commits (N ≥ 1)
mergediff log -- PATH...              # only commits that touch PATH (also limits each commit's files to PATH)
mergediff log A..B -n 50 -- PATH...   # combined
```

- `log` becomes a **reserved word** (as `show`, Feature 7).
- `-n N` / `--max-count N` is a **new flag** in `cliargs`' single table (takes a value; an `Option` getter returns it; a missing, non-numeric or non-positive value is a usage error). Every other command rejects it with a usage error naming `log` (like `settings` rejects `-o`); `log` rejects `-o` and `--auto-apply`.
- At most one RANGE positional. `A..B` and `A...B` are split by `githistory` (one `rev-parse` each, so an unknown name is reported with its name); anything else is one revision. Not supported in v1: `--author`, `--since`, `--grep`, `-S`, `--all`, `--graph`, `--first-parent`, `--follow`, a revision list (`A B`) or `^A`. Each is a usage error that says to use the window's filter (where it exists).
- A range with no commits (`A..A`, or `-- PATH` that no commit touches): `mergediff: no commits to show` on stdout, exit `0`, no window (as `resolve` does for no conflicts; `session.ErrNoCommits`).
- An empty repository (`HEAD` has no commit yet): an error, `mergediff: the repository has no commits yet`, exit `2` (`githistory.ErrNoCommitsYet`; not the unknown-revision message).
- **Help:** `mergediff help log`, `log --help` and log's usage errors print log's own usage (`logUsage` in `command/log.go`, as `resolveUsage` and `showUsage`), with `-n`, the range forms, the rejected Git options and the exit codes; `help` lists `log` as a topic.
- Exit codes: `0` when the window closes (or no commits to show); `2` for usage errors, outside a working tree, an empty repository, an unknown revision, `git` missing or older than 2.11.

## Behaviour

### The window (`logview.ts`)

Visual reference: `mergediff-log-{light,dark}.png`.

- Title `mergediff — History · <repo>`. Top bar: the range as typed (`main..feature/checkout`), `· under src/` when PATHs are given, and a **count pill** (`42 commits`; while the total is not known, `N loaded`).
- **Split view:** the commit list (about 470 px, resizable by dragging the divider; the width is kept for the window only) | the selected commit's panel.
- **Commit list:** two-line rows: the subject (bold; ellipsis) and, below it, ref chips + `<author> · <relative date> · <short hash>` (tooltip: the full date). A merge commit's row is muted and carries a `Merge` tag. No graph lines. The current commit has the selection bar (`--focus-ring` style as the lists). Rows are virtual; **pages of 200** commits are fetched as the list is scrolled near its end (`Loading more…` row), up to the `-n` limit.
- **Commit filter** above the list: text filter, case-insensitive substring of subject, author, short and full hash and ref names, applied to **the commits loaded so far**. While a filter is active and more commits exist, the status bar says `Filtering N loaded commits · Load all` (a link that loads every page up to a cap of 20,000 commits, then filters). Server-side filtering (`--grep`, `--author`) is out of scope.
- **Right panel**, for the selected commit: header and file list exactly as `show` (Feature 7), including the parent picker of a merge, the filter bar and chips; its state (filter, chip, grouping) is **kept while another commit is selected** (so "only Modified" holds as you step through commits) and reset by `Esc` in the file filter.
- **Opening a commit in its own window:** double-click a commit, or `Ctrl/Cmd+Enter` in the commit list: a child window with a `ShowSession` for that commit (Feature 7's window, unchanged), key `show:<full hash>`, one per commit (again focuses it), with the log's `PATH` limits. It is the way to use next file (Feature 6) on a commit from the log, and to keep several commits open side by side. A single click only selects.
- **Selecting a commit** (click, `↑`/`↓` in the commit list) loads its panel after a 120 ms pause (stepping with a held key must not start a Git process per row); a stale reply is ignored (a ticket, as the Conflicts list's first load).
- **Opening a file:** double-click or `Enter` in the file list: a read-only file window, key `logfile:<full hash>:<parent>:<path>`, exactly Feature 7's window.
- **Focus and keys:**
  - `Tab` moves between the commit list, the file list and the two filter boxes; `←` in the file list goes to the commit list and `→` in the commit list goes to the file list.
  - Commit list: `↑`/`↓`, `PageUp`/`PageDown`, `Home`/`End` (`End` loads every page up to the cap), `Enter` (focuses the files), `Ctrl/Cmd+Enter` (opens the commit in a `show` window), `Ctrl/Cmd+F` (commit filter).
  - File list: as in `show`. `F7` / `Shift+F7` open the next / previous openable file **of the selected commit**.
  - `F5` reloads the list from the top (the range's tips are resolved again, so new commits show), keeping the selected commit when it is still listed. `Esc`: clears the focused filter, then closes.
  - Copy: `Ctrl/Cmd+Shift+C` in the commit list copies the commit's short hash and `Ctrl+Alt+Shift+C` opens a menu `Short hash` / `Full hash` / `Subject` / `Hash and subject`; in the file list, the file copy menu of `show`.
- **Status bar:** left the key hints; right `<n> commits · mergediff <version>`.
- **Closing** asks while file windows or `show` windows are open (`OpenChildren`, `listClose`); closing the log closes them, and a `show` window's own file windows with it.
- **Next file (Feature 6) does not apply** to the log's own file windows: Feature 6 keeps one file order per list window (`SetNavOrder`), and the log panel's order changes with the selected commit, so a window opened from commit X would walk commit Y's files (and its `logfile:<X>:` prefix would build X's version of Y's paths). They behave like Show changes windows. To step through a commit's files with `F7`, open the commit in a `show` window (above), which takes part as in Feature 7.

### Edge cases

- A repository with a single commit, a root commit as the selection (all files Added), an octopus merge (one segment per parent), a very long subject, a commit whose author name is empty.
- `-n 5` stops at 5: the pill reads `5 commits`, no `Loading more…`.
- History rewritten while the window is open (a rebase elsewhere): file windows keep working (they hold full hashes); `F5` shows the new history; a selection that vanished falls to the first commit.
- `git` fails while paging: the list keeps what it has, the row at its end says `Could not load more: <message>` with a Retry link.

## Design

### `internal/githistory` additions

```go
type Range struct { Spec string; Tips []string /* resolved */; Exclude []string }
func (r *Repo) ParseRange(spec string) (Range, error)                // "", "REF", "A..B", "A...B"
func (r *Repo) Commits(rg Range, specs []string, skip, n int) ([]Commit, error)
func (r *Repo) Count(rg Range, specs []string) (int, error)          // rev-list --count
```

- `Commits` is `log -z --skip=<skip> -n <n> --format=… --decorate=full <tips> ^<excluded> -- <specs>` (`full`, as `Resolve`: `parseRefs` expects `refs/heads/…`, so a branch named `feature/x` is not taken for a remote): for `A...B` the tips are A and B and the exclusion is `merge-base --all A B`'s result; with `--topo-order` off (date order, Git's default, as `git log`).
- Body text is not in the list (the format omits `%b`); the panel gets it with `Message` (Feature 7) when the commit is selected.
- `Count` runs in the background (`crash.Go`) after the first page: `rev-list --count`, cancelled with the window; for a huge history the pill keeps saying `N loaded`. The `-n` limit caps it.
- `Resolve` of tips happens once per load, to full hashes. An unborn `HEAD` (no commit yet) is `ErrNoCommitsYet`, told apart from an unknown name (`rev-parse --verify -q HEAD` fails while `symbolic-ref -q HEAD` succeeds).

### Session and bound API

- `session.Log Mode = "log"`, in `session.go`'s const block. `LogSession` (`internal/session/log.go`): the repo, the range, pathspecs, the limit, a page cache keyed by offset, the count (background), and a per-commit cache of `CommitChanges` results (a small LRU, 50 commits; commits are immutable).
- Bound methods (`ctx` first, `callerAs[*session.LogSession]`):

```go
LogInfo(ctx) (session.LogInfo, error)                          // range text, pathspecs, limit; the count arrives with Commits
Commits(ctx, offset, n int) (session.CommitPage, error)        // {commits, total (-1 unknown), done}
LogCommit(ctx, hash string) (session.CommitView, error)        // header of any listed commit (full message, parents)
LogChanges(ctx, hash string, parent int) ([]session.FileChange, error)
OpenLogFile(ctx, hash string, parent int, path string) error   // child "logfile:<hash>:<parent>:<path>"
OpenLogShow(ctx, hash string) error                            // child "show:<hash>": a ShowSession for the commit
RefreshLog(ctx) error                                          // F5: re-resolve the tips, drop the caches
```

  `hash` must be a commit the session has listed (checked), so a window can never be asked for arbitrary revisions.
- `OpenChildren` counts the `logfile:` and `show:` prefixes; `navPrefixes` has neither (`show:` windows run next file inside themselves, with their own `commit:` children).
- A `show:` child opens children of its own: the first two-level case. The registry already closes the windows a window opened; Phase 1 adds a test that closing the log closes a `show:` child and that child's file windows, and that `OpenChildren` of the log counts the `show:` window (its file windows are asked about when it closes, as today).
- Copy choices of a log file window are Feature 7's (`name`, `repo`, `revision`).

### Frontend

- `logview.ts`, `log-core.ts` (DOM-free: paging state and tickets, filter over loaded commits, the pill text, relative dates, the range text, the selection debounce), `commitlist.ts` (the virtual commit list).
- **The commit list is its own component, not a `FileList`:** `FileList` fixes `ROW_HEIGHT = 32` (also in `styles.css`), has path-cell and group-header logic, and keys rows by `path`; commit rows are two lines and keyed by hash. `commitlist.ts` reuses the DOM-free parts of `filelist-core.ts` (`Selection`, `visibleWindow`, `scrollToShow`) and the focus-ring and `aria-activedescendant` pattern of `filelist.ts`. Row height 52 px (match the mockup's, in `styles.css`).
- The right panel is Feature 7's header + filter bar + `FileList`, factored out of `showview.ts` in Phase 1 of this spec as two components so `show`, `log` and `compare` (Feature 9) share them: `commitpanel.ts` (the commit header: subject, refs, hash, message toggle, parent picker) and `changelist.ts` (filter bar + `FileList` + opening, keys and copy). `show` must not change behaviour (its e2e and tests stay green).
- `main.ts`: a `Mode.Log` branch.

## Phases

### Phase 1 — Backend and shared panel

1. `githistory`: `ParseRange`, `Commits`, `Count`, with tests on `testrepo.History`: a linear range, `A..B`, `A...B`, paging (`skip`/`n` give no duplicates and no gaps), `-n`, pathspecs (commits touching the path only), an empty range, an unknown name, merges in the range, the count equal to the paged total.
2. `LogSession` and the bound methods with tests (selection of an unlisted hash is refused; the cache; `RefreshLog`; `OpenLogShow` one per commit; closing the log closes a `show:` child and its file windows).
3. `commitpanel.ts` and `changelist.ts` out of `showview.ts`, no behaviour change.

**Acceptance:** `make check` green; `show` unchanged.

### Phase 2 — Command and window

1. `cliargs` `-n` / `--max-count`, `command.Log` with `logUsage` (`help log`, `log --help`, its usage errors), `select.go`, `usage.go`, usage-error tests (`-n 0`, `-n x`, `-n` on `resolve`, two ranges, `--graph`), the empty repository (exit 2).
2. `commitlist.ts` + `log-core.ts` (+ `node --test`), `logview.ts`, `main.ts`, styles (ref chips, merge row, the divider).
3. The `logfile:` and `show:` child keys, `OpenChildren`, close flow; double-click / `Ctrl/Cmd+Enter` on a commit; the keys and the copy menus.
4. `scripts/dev/log-repo.sh`, a sample repository of its own (`history-repo.sh` and `show`'s e2e stay unchanged): about 300 commits so the list pages, branches, tags, merges and a commit touching `src/`; `make dev-log`.

**Acceptance:** `make dev-log` matches the mockups in both themes; scrolling pages in more commits; the filter, the parent picker, opening a file, opening a commit in a `show` window, `F5`.

### Phase 3 — End-to-end and docs

`scripts/e2e/log.sh` (approved): usage errors and exit codes, `no commits to show`, the empty repository, the window title, selecting commits, a file window, a commit's `show` window (`F7` twice moves between its files; closing the log closes it), `-n`, paging, and a generated 5,000-commit repository (made by the script, as `perf.sh` makes its files) that scrolls to the end and pages in without errors within a time limit. CLAUDE.md (Goal, Features, CLI, reserved words, flags: `-n`), docs/architecture.md (bound methods, `LogSession`, "Log window", file map), docs/history.md, README, GIT.md, SCREENSHOT.md (ask first), this file's status.

## Decisions (confirmed 2026-12-05)

1. **No graph lines**: mergediff is not becoming a Git GUI.
2. **`--max-count`** is the long form of `-n`, and `-n` is valid only for `log`.
3. **Filter over loaded commits** with a "Load all" link; no server-side `--grep` / `--author`.
4. **Page size 200, load-all cap 20,000.**
5. **No next file** in the log's own file windows (reason above); double-click or `Ctrl/Cmd+Enter` on a commit opens it in a `show` window, where next file works.
6. **Mockups** `mergediff-log-{light,dark}.png` approved.
7. **A separate sample repository**, `scripts/dev/log-repo.sh`; `history-repo.sh` stays as `show` uses it.
8. **An empty repository is an error** (exit `2`), not "no commits to show".
9. **The 5,000-commit check** is an e2e step on a repository the script generates.

## As built

Differences from the text above, all small:

- Two more bound methods: `LogCount` (waits for the background count; the pill shows `N loaded` until it answers, and `Commits` pages carry the total once it is known) and `LogRowCopyChoices(hash, path)` (the row copy menu needs the commit). `CommitRow` carries `parents` (the row's `· N parents`).
- The background count is not cancelled when the window closes: `rev-list --count` is quick and its answer is dropped.
- With `-- PATH`, Git's history simplification applies as in `git log -- PATH`: a merge that brings a path in unchanged from one side is not listed.
- Git's log options (`--graph`, `--author`, `--since`, `--grep`, `--all`, `--first-parent`, `--follow`, `-p`, ...) are unknown options whose message points at the window's filter; `^REV` is a usage error naming `A..B`. `show A..B` now suggests `mergediff log A..B`.
- `keys.ts`: Ctrl/Cmd+Enter is its own `submit` action; views without one (diff, scratch) still compare again with it.
- `copymenu.ts` takes `labels` for the tooltips ("Copy the commit hash", "Copy commit…"); the default stays "file name" / "path".
- `log-repo.sh` dates its commits up to an hour before it runs, so the relative dates read like a live repository; one commit in a hundred changes two files (next file in a Show window). Its merges carry the topic's file (fast-import does not merge trees).
- `log.sh` includes the 5,000-commit check (opened, counted and scrolled to the first commit within 10 s each).
- A Show window opened from the log takes part in next file (checked in `log.sh` and `gui/log_test.go`); closing the log closes it and its own file windows.

## Finishing

1. Make sure the branch is up to date with `main` (`git fetch && git rebase origin/main`), and `make check` passes. Branch `feature/git-log`, created after Feature 7 is merged.
2. Push the branch and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed). Use the summary of all phases as the description.
3. **Stop.** Do not merge the PR yourself; the maintainer reviews and merges it.

## Out of scope

A commit graph (not planned at all), searching by author / date / message on the server, `--all` and several starting points, `--follow` (a file's history across renames; `log -- PATH` is the nearest), blame, compare two selected commits from the list (Feature 9 has the command), actions on commits (cherry-pick, revert, checkout, copy as patch), a live view that follows new commits by itself.

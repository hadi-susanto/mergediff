# Feature 7 — Show a commit: `mergediff show`

> **Status: DONE (2026-12-05).** Built as written, with the differences listed under "As built" at the end. First of three specs: 09 (this one: the Git history backend and `show`), 10 (`log`, docs/specs/10-git-log.md), 11 (`compare`, docs/specs/11-git-compare.md). 10 and 11 build on what this one adds. Visual reference: `docs/mockups/mergediff-show-{light,dark}.png`.

Instructions for Claude Code. Read this file together with `CLAUDE.md` and `docs/architecture.md` ("Bound API", "Sessions", "List windows"); everything in `CLAUDE.md` (working rules, error handling, tests, versioning) still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match as part of the work (Phase 4).

## Goal

`mergediff show [REV] [-- PATH...]` opens a window with one commit: its header (hash, author, date, refs, message) and the list of files it changed, in the same list UI as the directory diff. Opening a file shows a **read-only two-pane diff** of the file before and after the commit, in the diff window that already exists.

It is read-only Git access: it never changes the repository, the index or the working tree. It is a window of its own, not a `git show` replacement: nothing is printed.

## What already exists (verified in the code, 2026-12-05)

- **The file diff window** needs no change to show history. `session.DiffSession` with `Texts.Editable == false` and `sides == nil` is the read-only diff Show changes already uses (`ResolveSession.Changes`, `internal/session/resolve.go`); `main.ts` renders it as `kind: "readonly"`, `SaveSide` refuses it ("these are Git's versions, not files"), and pane titles come from `Texts.LeftLabel` / `RightLabel`.
- **The list UI:** `filelist.ts` (columns, virtual rows, grouping, keys), `filelist-core.ts` (filter, chips, `Selection`), `filterbar.ts` and `listwindow.ts` (close flow, Esc, filter-box keys), shared by `dirview.ts` and `resolveview.ts`.
- **Child windows:** `Windows.openChild(parent, key, sess)`, one per key and parent, `OpenChildren`, the close flow, the **next file** machinery (`nav.go`: `SetNavOrder`, `AdjacentFile`, `SwitchFile`, `navPrefixes`).
- **A Git runner:** `gitconflict` runs every command as `git -C <top> -c core.quotepath=off --literal-pathspecs …` with `LC_ALL=C` (`runGit`, `gitEnv`), checks the version (2.11), finds the top level (`Repo`, `Open`) and turns PATH arguments into pathspecs (`Repo.Pathspecs`). Only `internal/session/resolve.go` calls `gitconflict.Open` outside the package.
- **Not reusable as is:** the merge window (history has no conflicts and nothing to save), `dirdiff` (it compares directories on disk, not trees), `copypath.go` (it assumes files on disk: see "Copy path").

## Before you start

1. **Use the Task tool to track progress.** At the start of each phase below, break it into tasks; mark each task in progress when you start it and completed when it is done and verified. Never work on something that is not tracked as a task.
2. **Branch:** work only on `feature/git-show`, created from an up-to-date `main`:
   ```
   git checkout main && git pull --ff-only
   git checkout -b feature/git-show
   ```
   Never commit to `main` directly, and do not merge the branch yourself (see "Finishing"). The first commit adds this spec and the two mockups of `show` (`docs/mockups/mergediff-show-*.png`).
3. **Commits:** one small commit per step. Intermediate commits may fail to build or test; the **last commit of each phase** must be `gofmt`-clean with `make check` green (`make e2e` too in Phase 3; ask before running it: it steals focus).
4. **No new dependency** (Git is run as an external program, as `resolve` does). Regenerate `frontend/bindings/` with `wails3 task common:generate:bindings`; never edit it by hand.
5. Work one phase at a time. At the end of each phase, stop and give a short summary.

## Command line

```
mergediff show                      # HEAD
mergediff show REV                  # SHA, branch, tag, HEAD~3, main^ …: anything `git rev-parse` resolves to a commit
mergediff show REV -- PATH...       # only files under PATH (relative to the current directory)
mergediff show -- PATH...           # HEAD, limited to PATH
```

- `show` becomes a **reserved word** (with `help`, `version`, `settings`, `resolve`): a subcommand as the first positional before `--`; a file with that name needs `--` or `./show`. `select.go` and its usage-error text (line 43), `usage.go`, CLAUDE.md "Reserved words" are updated.
- Exactly one revision at most. A range (`A..B`, `A...B`) or two revisions is a usage error that names `log` and `compare` (they land in Features 8 and 9: until then the message says only "show takes one revision").
- Settings flags (`--theme`, `--window-state`) work as with every window mode; `-o` and `--auto-apply` are usage errors (as for `resolve`, `-o`; `--auto-apply` for show is meaningless: refuse it too).
- The current directory must be inside a Git **working tree** (a bare repository is not supported in v1: `Open` rejects it).
- `PATH`s go through `Repo.Pathspecs` (relative to the cwd, or absolute; outside the tree is `ErrOutsideRepo`). A path that matches nothing in the commit gives an empty list, not an error (Git's behaviour).
- Exit codes: `0` when the window closes; `2` for a usage error, outside a working tree, an unknown revision (`ErrUnknownRevision`, named so the command can say "unknown revision X"), a revision that is not a commit (a tree or blob), `git` missing or older than 2.11.

## Behaviour

### The window (`showview.ts`)

Visual reference: `mergediff-show-{light,dark}.png` (colours follow the theme tokens, as everywhere).

- Title `mergediff — Show <short> · <repo>` (`<short>`: the first 7 hex digits of the commit).
- **Header:** the subject (bold; a merge commit is marked with a "Merge" tag), ref chips (`HEAD → main`, branches, `origin/…`, `tag: …`, from `%D`), a meta line `<author> · <date> · <full hash>` (the hash selectable; a copy control copies it), the message body. A long body is collapsed behind **Show full message ▸**, a single line otherwise. Dates are shown in the viewer's locale and zone, the tooltip has the ISO date with the author's offset.
- **Changes against** (merge commits only): a segmented control, one segment per parent (`Parent 1 · <short> <ref>`, `Parent 2 · …`), the first selected. Selecting another reloads the list. Not shown for other commits. There is no combined diff.
- **Filter bar** (`filterbar.ts`): text filter, chips with counts `All changes`, `Modified`, `Added`, `Deleted`, `Renamed`, and `Group by directory`. The state lasts for the window only.
- **List** (`filelist.ts`): columns status badge (`M` `A` `D` `R`), File, Lines, Status tag. Differences from the directory diff:
  - A renamed file's row shows `new/path ← old/path`; its tooltip has both paths and the similarity (`R87`).
  - A file mode change alone (`chmod`, file ↔ symlink ↔ file) is **Modified**; its Lines column says `mode 100644 → 100755` or `type change`.
  - Lines come from Git (`--numstat`): `+N −N`, `binary` for binary files. They arrive with the list (no background counting).
  - Rows that cannot open a diff are blocked with a reason in the status bar, like the directory diff's: `binary`, `symlink`, `submodule`, `larger than 5 MB`. Double-click or `Enter` on one says why, as there. A file that is not valid UTF-8 is not known until it is read: it fails when opened, with a dialog.
- **Opening a file** (double-click, `Enter`, `F7`): a child window, key `commit:<parent index>:<path>` (the commit is the window's own), title `<path> · <short>`. Left pane = the file at the parent (empty for an added file, labelled "absent"), right pane = the file at the commit (empty for a deleted file). Pane header label: `<file name> · <short rev>`, tooltip `<rev>:<path>`; for a rename the left one carries the old name and path. The language is detected from the new path.
- **Status bar:** left the key hints (or why a file cannot open); right `N files · +A −D · mergediff <version>`.
- **Keys** as in the directory diff: `↑`/`↓`, `Home`/`End`, `Enter`, `←`/`→` (groups), `F7` / `Shift+F7` (next / previous openable file, and open it), `Ctrl/Cmd+F` (filter), `Esc` (clear the filter, then close), the copy shortcuts (below).
- **Next file** (Feature 6) works: a `commit:` child's `F7` at the last change moves to the next openable row of the list in the order shown (`navPrefixes` gains `commit:`, `navSession` builds `ShowSession.OpenFile`; `SetNavOrder` accepts `*ShowSession`). It is the same notice and the same re-keying.
- **Closing** asks while child windows are open (`OpenChildren`, `listClose`), like the other lists; nothing can be unsaved.
- **Copy path** (`rowcopy.ts`, and the `⧉ ▾` control in the file window's pane headers): see "Copy path".

### Empty and edge cases

- A commit that changes no file (an empty commit, or a merge identical to its first parent): the list says "No file changed" and the chips read 0.
- A root commit is shown against the empty tree: every file is Added.
- A very large commit (10,000+ files) stays responsive (virtual rows); the list is built from one `diff-tree` call.
- `git` fails while loading the list or a file: the window shows the message in a dialog and stays open (a rejected promise, as everywhere).

### Copy path

`copypath.go` assumes files on disk: `full`, `common` and `repo` come from paths on disk, so a historical file would show wrong or disabled rows. For history windows (`Show`, and later `log` / `compare`):

- A pane's menu (`CopyChoices`): `name` (the file name), `repo` ("Path from repository root": the path inside the repository at that revision, `/` separators) and a new kind `revision` ("Path at revision": `<short>:<path>`, the form `git show` takes). No `common` and no `full`: there is no file on disk. The old side of a rename gives the old path.
- A list row (`RowCopyChoices`): `name`, `repo` (the new path), `revision` (`<short>:<path>`).
- The window's hash: a copy control after the hash in the header copies the full 40-digit hash (not a path; reuses `copymenu.ts`' `Copied: …` notice).
- `DiffSession` gets a small optional `git *gitFile{rev, oldRev, oldPath, path}` (nil for everything that exists today); `CopyChoices` branches on it before the `sides == nil` case.

## Design

### `internal/gitexec` (extracted from `gitconflict`)

`gitconflict` keeps its API. What moves out, unchanged in behaviour, so `githistory` shares it without importing the conflict code:

- `Run(exe, dir string, stdin io.Reader, args ...string) ([]byte, error)` (was `runGit`), `Env()`, `Error` (the failed command with its stderr), `SplitNUL`, `FirstLine`, `Version`, `MinVersion` (2.11), `ParseVersion`.
- Errors `ErrNoGit`, `ErrNotWorkTree`, `ErrGitTooOld` (aliased in `gitconflict` so existing `errors.Is` checks and tests keep passing) and a new `ErrUnknownRevision`.
- `Repo` basics: `Open(dir)` (LookPath, version check, `rev-parse` toplevel and prefix), `Top`, `Prefix`, `Version`, `Name()`, `Abs()`, `Pathspecs()`. `gitconflict.Repo` embeds the basics and keeps `writes`, `Operation`, stages and the rest. Its tests must pass untouched: that is the refactor's acceptance test.
- The rule in CLAUDE.md that `internal/gitconflict` is the only place that changes the repository stays true: `gitexec` and `githistory` run **only read commands** (`rev-parse`, `log`, `diff-tree`, `cat-file`, `merge-base`, `rev-list`, `show -s`). A test runs a history operation in a repository and compares `.git` (index, refs, HEAD) and the tree before and after.

### `internal/githistory` (no Wails imports)

```go
type Commit struct {
    Hash, Short string
    Parents     []string  // full hashes
    Author, Email string
    Date        time.Time // author date, with its offset
    Refs        []Ref     // from %D: {Name, Kind: head|branch|remote|tag}
    Subject     string
}
func Open(dir string) (*Repo, error)                        // gitexec.Open
func (r *Repo) Resolve(rev string) (Commit, error)         // rev-parse --verify <rev>^{commit}; ErrUnknownRevision
func (r *Repo) Message(hash string) (string, error)        // show -s --format=%B, the body for the header
func (r *Repo) Changes(from, to string, specs []string) ([]Change, error) // two trees
func (r *Repo) RootChanges(hash string, specs []string) ([]Change, error) // against the empty tree
func (r *Repo) Content(rev, path string) ([]byte, error)   // cat-file --filters <rev>:<path>
```

```go
type Change struct {
    Status  string // "M" "A" "D" "R" (T and C are folded into M and A)
    Path    string // the new path
    OldPath string // renames only
    Score   int    // similarity, renames only
    OldMode, Mode string // "100644", "120000" (symlink), "160000" (submodule)
    Added, Deleted int // numstat; -1 for a binary file
}
```

- Git calls (all with `-z`, paths after `--`, through `gitexec.Run`):
  - `log -1 -z --format=%H%x1f%P%x1f%an%x1f%ae%x1f%aI%x1f%D%x1f%s <rev>` for `Resolve` (decorations with `--decorate=full`, so a branch named `feature/x` is not mistaken for a remote).
  - `diff-tree -r -z -M --raw --no-commit-id <from> <to> -- <specs>` for the status, modes and renames, and `diff-tree -r -z -M --numstat <from> <to> -- <specs>` for the counts (two calls: numstat's `-z` rename record differs from raw's). `RootChanges` is `Changes` from the empty tree (`hash-object -t tree --stdin`, so it also works with SHA-256 repositories).
  - `cat-file --filters <rev>:<path>` for the content: the same smudge and line-ending conversion a checkout applies, as `gitconflict.Repo.Content` does for stages. Size first with `cat-file -s <rev>:<path>` against `textio.MaxOpenSize`, so a huge blob is never read.
- Merge detection by `len(Parents) > 1`. First parent is the default.
- **A symlink or submodule** (`Mode` 120000 / 160000) is listed but not openable.
- Everything resolves to full hashes at start; the window never shows a moving target even if the branch moves meanwhile.

### Sessions and bound API (`internal/session`, `internal/gui`)

- `session.Show Mode = "show"`, **in the const block of `session.go`** (the bindings generator orders constants from different files differently from run to run).
- `ShowSession` (new file `internal/session/show.go`): holds the `githistory.Repo`, the commit, the pathspecs and the per-parent change lists (cached, immutable). `View()`: `{Mode: Show, Title: "Show <short> · <repo>", Paths: [top]}`.
- Bound methods (`ctx` first, `callerAs[*session.ShowSession]`):

```go
ShowCommit(ctx) (session.CommitView, error)               // header: commit, full message, parents with their refs
CommitChanges(ctx, parent int) ([]session.FileChange, error) // the list against parent (0-based)
OpenCommitFile(ctx, parent int, path string) error        // child window "commit:<parent>:<path>"
```

  (`ShowChanges(ctx, path)` already exists in `api.go`: it opens a Conflicts window's Show changes diff, hence `CommitChanges`.) All three are listed in docs/architecture.md.
- `OpenCommitFile` builds a `DiffSession` by `ShowSession.OpenFile(parent, path)`: contents through `Content`, `readText`'s limits (`textio.Decode`: binary and invalid UTF-8 fail with textio's errors; over 5 MB `ErrTooLarge`), `diffTexts`, labels, `Paths` = `["<parent>:<oldPath>", "<commit>:<path>"]` (tooltips only), `Editable` false, `git` set for the copy menu, `sides` nil.
- `windows`: key prefix constant `commitKeyPrefix`; `openWindows` (OpenChildren) and `navPrefixes` / `navSession` include it. `SetNavOrder` accepts `*ShowSession`.
- `ExitCode`: closing ends normally (`0`).

### Frontend

- `showview.ts` (the window), `show-core.ts` (DOM-free: status labels and chips from `FileChange`, rename text, the segmented control's state, the stats line), `model.ts` types.
- `main.ts`: a `Mode.Show` branch beside DirDiff / Resolve.
- `styles.css`: the `--renamed-bg` / `--renamed-fg` tokens (purple) and the ref-chip colours from the mockup's `mock.css`, light and dark; the segmented control; the commit header.
- `filterbar.ts`, `filelist.ts`, `listwindow.ts` are reused; only add what the show window needs and say so in the commit (for example a `Renamed` chip is a chip, not a change to the bar).

## Phases

### Phase 1 — Git history backend

1. `internal/gitexec`: move the runner, errors and `Repo` basics out of `gitconflict` (behaviour unchanged; its tests pass untouched); `ErrUnknownRevision`.
2. `internal/testrepo`: `History(t)` builds a repository with a root commit, a linear commit, a rename, a deleted and an added file, a binary file, a symlink, a mode change, a submodule entry (`update-index --cacheinfo 160000`), a merge of two branches and an empty commit; tests only, like `Conflicted`.
3. `internal/githistory`: `Resolve`, `Message`, `Changes`, `RootChanges`, `Content`, with the fixture-repository tests: every status, a rename's score, numstat and `-1` for binary, pathspecs, a path outside the tree, the root commit, the merge against each parent, unknown revision, a tree given as REV, Content of a CRLF file and one with a `.gitattributes` filter, the size limit.
4. Read-only test: `.git` and the work tree are byte-identical before and after.

**Acceptance:** `go test ./...` and `make check` green; `gitconflict`'s tests did not change.

### Phase 2 — Session, command and window

1. `session.ShowSession`, `CommitView`, `FileChange`, `OpenFile`, `git` copy choices (`CopyChoices`, `RowCopyChoices`, kind `revision`), with tests (session tests use `testrepo.History`).
2. `command.Show` (one file), `select.go`, `usage.go`, `cliargs` (nothing new: no new flags), tests for every usage error and exit code.
3. `gui`: the three bound methods, `commitKeyPrefix`, `OpenChildren`, next file (`navPrefixes`, `navSession`, `SetNavOrder`), bindings regenerated.
4. Frontend: `showview.ts`, `show-core.ts` (+ `node --test`), `main.ts`, styles; the header, the segmented control, chips, rows, the file window's labels and copy menu.
5. `scripts/dev/history-repo.sh` (a sample repository like `testrepo.History`) and `make dev-show`.

**Acceptance:** `make check` green; `make dev-show` shows the window as in the mockups in both themes; a file opens read-only with the right labels; `F7` moves between files; closing asks while a file is open.

### Phase 3 — End-to-end

`scripts/e2e/show.sh` (ask before running): exit codes (`show` outside a repository, unknown revision, a range), the window opens with the right title, a file window opens and is read-only, the merge's parent switch, next file, closing asks. Add a case to `cli.sh` for the usage errors. `make e2e` green.

### Phase 4 — Docs

CLAUDE.md (Goal line and Features list, Command-line interface and Reserved words, Exit codes, the "git 2.11+" prerequisite now "used at runtime by `resolve`, `show` …", "Out of scope": the exception for `resolve` gains "and read-only history windows (`show`, `log`, `compare`): they never change the repository"), docs/architecture.md (layout, `gitexec`, `githistory`, bound methods, `ShowSession`, list windows: "Show window"), docs/history.md, README, GIT.md (a section: `mergediff show` and `git difftool -d REV^!` side by side), SCREENSHOT.md (screenshots of the real app as the others: ask first), this file's status.

## Open decisions (confirm before Phase 2)

1. **Renamed** gets its own purple token (as drawn); the alternative is the Modified blue with an `R` badge.
2. **The message** is collapsed behind a toggle (as drawn) vs always shown in full.
3. **Reserved word** `show` (recommended; the CLI already treats `resolve` this way) vs `history show`.
4. **The empty-commit case** opens a window saying "No file changed" (decided above) vs printing and exiting 0 as `resolve` does.
5. **`F7` next file** in a commit's file windows works (decided above; the alternative is to leave history windows out of it like Show changes).

## As built

Differences from the text above, all small:

- `githistory` also has `Sizes` (one `cat-file --batch-check` for the whole list), so a file over 5 MB is blocked in the list; `not UTF-8` is only found when the file is opened (reading every blob to list a large commit would be slow).
- `Change` has `IsSymlink`, `IsSubmodule` and `ModeOnly`; `ShowSession.Changes` returns `FileChange` rows with statuses spelled `modified` / `added` / `deleted` / `renamed` and a `Blocked` reason.
- A file window's key is `commit:<parent>:<path>`; for next file `navPrefix` keeps `commit:<parent>:` as the prefix so the path that follows is the list's own.
- The header lives in the toolbar as a heading (subject, tag and refs are one accessible name); `Show full message ▸` appears only when the body is longer than two lines.
- `show --help` and `help show` print show's own usage (`showUsage`), and so do show's usage errors; `resolve` got the same (`resolveUsage`).
- `make dev-show` takes `REV=` (default `v1`; `HEAD~1` is the merge).
- SCREENSHOT.md has a "Show a commit" section with screenshots of the real window (`docs/screenshots/mergediff-show-{light,dark}.png`, `make dev-show`, `REV=v1`).
- Open decisions 1, 2, 4 and 5 were confirmed as written (purple token, collapsed message, empty commit opens a window, next file works); 3 (the reserved word) stayed.

## Finishing

1. Make sure the branch is up to date with `main` (`git fetch && git rebase origin/main`), and `make check` passes.
2. Push the branch and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed). Use the summary of all phases as the description.
3. **Stop.** Do not merge the PR yourself; the maintainer reviews and merges it.

## Out of scope

Combined diffs of merge commits, a bare repository, the working tree or index (`git difftool -d` covers them), blame, graph lines, checking out or any other write (cherry-pick, revert, reset), submodule contents, images and other binary files, an editable diff of history, `show` of a tree or blob, stat of a whole range (`compare` does that).

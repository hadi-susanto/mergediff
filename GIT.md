# Using mergediff with Git

mergediff is a diff and merge tool for everyday code review. It works as
Git's merge tool and diff tool: Git starts it with the right files and reads
its exit code, so you keep using the usual commands. It also reads Git
itself: `resolve` lists a merge's conflicts, and `show`, `log` and `compare`
open commits, history and branch comparisons. Those only read the
repository; `resolve` writes only the files you resolve and stages them, and
never commits.

| Command           | What mergediff shows                                      |
|-------------------|-----------------------------------------------------------|
| `git mergetool`   | a 3-way merge for each conflicted file, one after another |
| `git difftool`    | a 2-way diff for each changed file, one after another     |
| `git difftool -d` | one window listing every changed file (directory diff)    |
| `mergediff resolve` | one window listing every conflicted file (no Git setup needed) |
| `mergediff show`    | one commit and the files it changed (read-only)                |
| `mergediff log`     | a branch's or a range's commits, each one's files (read-only)  |
| `mergediff compare` | every file that differs between two revisions (read-only)      |

Make sure `mergediff` is on your `PATH` first (see
[Installation](README.md#installation)).

## Setup

Run once; this writes to your global `~/.gitconfig`:

```sh
git config --global merge.tool mergediff
git config --global mergetool.mergediff.cmd 'mergediff "$BASE" "$LOCAL" "$REMOTE" -o "$MERGED"'
git config --global mergetool.mergediff.trustExitCode true
git config --global diff.tool mergediff
git config --global difftool.mergediff.cmd 'mergediff "$LOCAL" "$REMOTE"'
```

Leave out `--global` to configure only the current repository.

Optional:

```sh
# Start every merge with the non-conflicting changes already applied.
git config --global mergetool.mergediff.cmd 'mergediff "$BASE" "$LOCAL" "$REMOTE" -o "$MERGED" --auto-apply'

# Do not ask "Launch 'mergediff'?" before each file of git difftool.
git config --global difftool.prompt false

# Do not keep the conflicted file as FILE.orig after a successful merge.
git config --global mergetool.keepBackup false
```

## Resolving conflicts: `git mergetool`

When a `merge`, `rebase`, `cherry-pick`, `revert` or `stash pop` stops with
conflicts, run:

```sh
git mergetool                 # every conflicted file, one after another
git mergetool path/to/file    # just this file
```

For each file mergediff opens **Local | Result | Remote**. Git passes four
paths: `$BASE` (the common ancestor), `$LOCAL` (your side), `$REMOTE` (the
other side) and `$MERGED` (the working-tree file the result is written to).
Git does not pass branch names, so the panes are labelled with file names.

With `trustExitCode`, Git uses mergediff's exit code to decide whether the
file is resolved:

| Exit | When                                                        | Git                                 |
|------|-------------------------------------------------------------|-------------------------------------|
| `0`  | *Save* with no conflict left                                | marks the file resolved (`git add`) |
| `1`  | *Cancel*, closing the window, or saving with conflicts left | keeps the conflict                  |
| `2`  | the files could not be read (binary, not UTF-8, I/O error)  | keeps the conflict                  |

During a **rebase**, Git's "local" side is the branch being rebased onto
and "remote" is your own commit being replayed; mergediff shows what Git
passes.

## All conflicts in one window: `mergediff resolve`

`git mergetool` starts its tool once per file, so it cannot show a list.
`mergediff resolve` talks to Git itself, like the JetBrains IDEs' Conflicts
dialog, and needs no configuration. Run it anywhere in the working tree
after Git stopped with conflicts, or later, after resolving some by hand:

```sh
mergediff resolve                  # every conflicted file of the repository
mergediff resolve src/ pom.xml     # only these (relative to the current directory)
mergediff resolve --auto-apply     # merge windows start with non-conflicting changes applied
```

To run it as `git resolve` (the `cd` keeps `PATH` arguments relative to
where you are; Git runs aliases from the top level):

```sh
git config --global alias.resolve '!f() { cd "${GIT_PREFIX:-.}" && mergediff resolve "$@"; }; f'
```

|                  | `git mergetool`                         | `mergediff resolve`                                       |
|------------------|-----------------------------------------|-----------------------------------------------------------|
| Files            | one window after another                | one list; open, accept or skip them in any order          |
| Whole-file sides | not offered                             | *Accept Yours* / *Accept Theirs*, for several files at once |
| Pane labels      | file names                              | branch names                                              |
| Binary, symlink, modify/delete | Git's own prompts         | accepted from the list                                    |
| During a rebase  | Git's sides: "local" is the upstream    | swapped: *Yours* is your commit                           |
| Setup            | `merge.tool` and `mergetool.*`          | none                                                      |

What it reads and runs:

- `git ls-files --unmerged` lists the conflicts; `git cat-file --filters`
  reads base / yours / theirs with the checkout's line endings. A file's
  status on each side (Modified, Added, Deleted) comes from which stages
  exist.
- **Merge…** opens the 3-way view on those texts and writes the result to
  the working-tree file, then `git add`.
- **Accept** runs `git checkout --ours|--theirs -- FILE` and `git add`, or
  `git rm` when the accepted side deleted the file. While rebasing it passes
  the opposite flag, so *Yours* always means your work.
- These are the only commands that change anything. mergediff never commits,
  continues, aborts, resets or stashes: when all are resolved it shows the
  command to run next (`git commit`, `git merge --continue`,
  `git rebase --continue`, `git cherry-pick --continue` or
  `git revert --continue`) with a *Copy* button.

**One conflict after another:** in a merge window, `F7` twice at the last
change loads the list's next unresolved conflict into the same window.
Unsaved edits are asked about first (*Save* is the usual save, which
`git add`s the file); files already open in another merge window are
skipped.

**Edited since Git stopped:** if you have already worked on a conflicted
file by hand (and not `git add`ed it), mergediff notices by merging the
stages again (`git merge-file` on temporary copies, in your
`merge.conflictStyle`) and comparing. The file is flagged, and *Accept* or
saving a merge over it asks first, because both replace the whole file.

Exit codes: `0` when no conflicts are left within the given paths as the
window closes (or there were none: "mergediff: no conflicts to resolve"),
`1` when some are left, `2` outside a Git working tree or with a `git`
older than 2.11.

## Viewing changes file by file: `git difftool`

```sh
git difftool                  # working tree vs the index
git difftool HEAD             # working tree vs the last commit
git difftool --cached         # staged changes
git difftool main..feature    # between two commits or branches
git difftool -- src/          # limited to some paths
```

Each changed file opens in a 2-way diff; close the window (or press `Esc`)
to go to the next one. Closing exits `0`.

Both panes can be edited and saved, but only the working-tree side is worth
saving. When the working tree is compared (`git difftool`, `git difftool
HEAD`), it is the right pane, and Git passes your real file: Save writes
into your working tree. The other side (a commit or the index) is a
temporary copy that Git deletes afterwards, so saving it changes nothing
that lasts. The pane's tooltip shows the full path.

## Viewing all changes at once: `git difftool -d`

`-d` (`--dir-diff`) shows every changed file in **one** window. It uses the
same `difftool.mergediff.cmd`; no extra setup is needed.

```sh
git difftool -d                   # working tree vs the index
git difftool -d HEAD              # working tree vs the last commit
git difftool -d --cached          # staged changes
git difftool -d main...feature    # what feature changed since it left main
git difftool -d HEAD~3 -- src/    # last three commits, under src/
```

Git copies the changed files of each side into two temporary directories
and starts mergediff once with them, so mergediff compares two directories.
Files on the working-tree side are symlinks to your real files; mergediff
follows them. Git copies only changed files, so the list normally has no
unchanged files.

In the window:

- Files are listed by path with their status (**M**odified, **A**dded,
  **D**eleted) and the number of lines added and removed.
- Double-click a file, or select it and press `Enter`, to open it in a
  2-way diff window of its own. An added or deleted file opens with the
  missing side empty, titled `(missing)`. Opening a file that is already
  open brings its window to the front.
- Binary files, files that are not valid UTF-8 and files over 5 MB are
  listed but cannot be opened; the status bar says why.
- In an opened file, `F7` twice at its last change loads the list's next
  file into the same window (`Shift+F7` twice at the first change: the
  previous one), in the order the list shows.
- Filter by typing part of a path (`Ctrl+F`), pick a status with the chips,
  or tick **Group by directory**.
- Closing the list closes the files opened from it, asking first while one
  is open (about its unsaved edits, if it has any). mergediff exits `0`; Git then deletes the temporary
  directories.

The list itself changes nothing, but a file opened from it can be edited
and saved. On the working-tree side (the right pane for `git difftool -d`
and `git difftool -d HEAD`) the file is a symlink to your real file, and
Save writes through it into your working tree; the list's row then shows
the new line counts. The other side is a temporary copy: saving it changes
nothing that lasts.

## Viewing one commit: `mergediff show`

`git difftool -d REV^!` shows what one commit changed in a directory diff,
but it needs a configured tool, copies the files to temporary directories
and cannot tell a rename from a delete and an add. `mergediff show` reads
the commit itself and needs no configuration. Run it anywhere in the working
tree:

```sh
mergediff show                  # HEAD
mergediff show v1.2             # a tag; a branch, a hash, HEAD~3 ... work too
mergediff show main~2 -- src/   # only the files under src/
mergediff show -- pom.xml       # HEAD, limited to one file
```

The window has the commit's subject, refs, author, date and message, and the
files it changed with their status (**M**odified, **A**dded, **D**eleted,
**R**enamed: a rename lists `new/path ← old/path`) and the lines added and
removed (from Git, so they are there at once). It filters, groups and opens
files like the directory diff:

- Double-click a file, or select it and press `Enter`, to open the file
  before and after the commit in a diff window of its own. The window is
  read-only: the panes are Git's versions, not files, so there is nothing to
  save. `F7` twice at its last change loads the list's next file.
- Binary files, symlinks, submodules, files over 5 MB and files that are not
  valid UTF-8 cannot be opened; the status bar says why.
- A merge commit is compared with its **first parent**; *Changes against*
  at the top picks another parent. There is no combined diff.
- A commit with no parent shows every file as added. A commit that changes
  no file (an empty commit) opens with an empty list.
- `PATH...` after `--` (relative to the current directory) limits the files.
- Closing the list closes the files opened from it, asking first while one
  is open. mergediff exits `0`.

`show` only reads: it never changes the repository, the index or your
working tree. It exits `2` outside a Git working tree, for a revision Git
cannot resolve to a commit and with a `git` older than 2.11. To run it as a
Git command (Git ignores an alias named `show`, which is built in):

```sh
git config --global alias.showgui '!f() { : git show ; cd "${GIT_PREFIX:-.}" && mergediff show "$@"; }; f'
git showgui v1.2
```

## Browsing history: `mergediff log`

`git log -p` prints every commit's patch in a pager; `mergediff log` lists the
commits in a window and shows the selected one as `mergediff show` would:

```sh
mergediff log                          # HEAD's history
mergediff log main                     # a branch (a tag, a hash ...) and its history
mergediff log main..feature/checkout   # what feature/checkout has that main has not
mergediff log main...feature/checkout  # what either has that the other has not
mergediff log -n 50 -- src/            # the last 50 commits that change src/
```

- The commits are on the left (subject, refs, short hash, author, how long
  ago; a merge says `Merge` and its parents), loaded 200 at a time as you
  scroll; `End` loads the rest (up to 20,000). The pill at the top counts the
  range.
- The filter box searches the subject, author, hash and refs of the commits
  loaded so far; while more exist, the status bar offers *Load all*. Git's own
  filters (`--author`, `--since`, `--grep`, `--all`, `--graph`, ...) are not
  supported.
- The selected commit's header and files are on the right, with the filters
  of `show`, kept as you step through commits. A file opens in a read-only
  diff window; double-click a commit (or `Ctrl+Enter`) to open it in a
  `show` window of its own, where `F7` twice moves between its files.
- `F5` reads the range again, so new commits appear. Closing the log closes
  every window opened from it, asking first.

It only reads, like `show`, and exits `0` when closed, or at once with
`mergediff: no commits to show` for a range with none (`main..main`). It
exits `2` outside a working tree, in a repository with no commits yet and for
a name Git cannot resolve. As a Git command:

```sh
git config --global alias.loggui '!f() { : git log ; cd "${GIT_PREFIX:-.}" && mergediff log "$@"; }; f'
git loggui main..feature/checkout
```

## Comparing two revisions: `mergediff compare`

`git diff A B` prints the patch between two revisions; `mergediff compare`
lists the files that differ in a window, each opening in a read-only diff:

```sh
mergediff compare main feature/checkout      # the trees of main and feature/checkout
mergediff compare main..feature/checkout     # the same
mergediff compare main...feature/checkout    # from their merge base: what the branch changed
mergediff compare v1.2                       # v1.2 against HEAD
mergediff compare v1.1 v1.2 -- src/          # only files under src/
```

- A is the left (old) side, B the right; a side left out (`compare v1.2`,
  `main..`) is `HEAD`. With `A...B` the left side is their merge base, as in
  `git diff A...B`; after a criss-cross merge, where there are several, the
  header says `multiple merge bases · using <hash>` (Git's choice).
- The header shows both commits (the merge base between them) and counts
  the commits in B not in A, and in A not in B, limited to the `PATH`s.
  Click a count to open those commits in a log window (`A..B` or `B..A`),
  which can open `show` windows of its own; closing the comparison closes
  them all, asking first.
- The list is `show`'s (filters, renames, binary files and symlinks listed
  but not opened); a file opens labelled `main (3f2a1b9)` / `feature/checkout
  (4c5d6e7)`, and `F7` twice moves to the next file. `F5` resolves the names
  again, so a branch that moved is picked up. Two revisions with the same
  files open an empty list (`No differences`).

`git difftool -d A B` also shows two revisions in one window, but as
temporary copies that look editable; `compare` is read-only, lists renames,
shows the commits and opens their log. Git stops looking for renames past
`diff.renameLimit` (1000 files by default), so in a very large comparison a
rename can show as a delete and an add; raise the limit
(`git config diff.renameLimit 5000`) if that matters.

It only reads, and exits `0` when closed; `2` outside a working tree, for a
name Git cannot resolve, for `A...B` of unrelated histories (`A and B have
no common ancestor`) and in a repository with no commits yet. As a Git
command:

```sh
git config --global alias.comparegui '!f() { : git diff ; cd "${GIT_PREFIX:-.}" && mergediff compare "$@"; }; f'
git comparegui main...feature/checkout
```

The `: git show ;`, `: git log ;` and `: git diff ;` at the start of these
aliases do nothing when they run; in bash they make Git's completion
complete `git showgui`, `git loggui` and `git comparegui` like the Git
command named, so `git loggui main..fe<Tab>` completes revisions and ranges.
zsh's own Git completion ignores them and offers file names. If you set the
aliases before, run the lines again. For completing `mergediff` itself, see
[Shell completion](README.md#shell-completion) in the README.

## Comparing two directories without Git

The same window works on any two directories:

```sh
mergediff path/to/old path/to/new
```

There every file is compared, so unchanged files are counted too; tick
**Show unchanged** to list them. `.git` directories are skipped.

## Troubleshooting

- **`mergediff: command not found`, or Git says the tool is not
  available:** mergediff is not on the `PATH` Git sees. Use the full path in
  the `cmd` settings, e.g. `/usr/local/bin/mergediff "$LOCAL" "$REMOTE"`.
- **macOS:** link the app's binary onto your `PATH` as described in
  [Installation](README.md#installation); Git cannot start `mergediff.app`
  itself.
- **Check what Git will run:** `git config --get-regexp '^(merge|diff)tool'`.
- **A merge shows "file looks binary" or "not valid UTF-8" (exit `2`):**
  mergediff merges UTF-8 text only; accept one side in `mergediff resolve`,
  or use `git checkout --ours` / `--theirs` or another tool.
- **`mergediff resolve` says "not inside a Git working tree", "git not
  found" or "git is too old":** run it inside the repository; it needs `git`
  2.11 or later on the `PATH`.
- **A submodule conflict:** mergediff lists it but leaves it to you: check
  out the commit you want inside the submodule, then `git add` it.

# Feature 9 — Compare two revisions: `mergediff compare`

> **Status: DONE (revision 3, 2026-12-05; built 2026-12-05, see "As built").** Third of three specs; needs Feature 7 (docs/specs/09-git-show.md) and Feature 8 (docs/specs/10-git-log.md, as built: `githistory.SplitRange`, `LogSession`, `commitpanel.ts`, `changelist.ts`, per-command help in its short form). Visual reference: `docs/mockups/mergediff-compare-{light,dark}.png` (approved 2026-12-05).

Instructions for Claude Code. Read this file together with `CLAUDE.md`, `docs/architecture.md` and specs 09 and 10; everything in `CLAUDE.md` still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match (Phase 3).

## Goal

`mergediff compare A [B]` opens a window listing every file that differs between two revisions, in the list UI of `show`. Opening a file shows the read-only diff of that file at A against B. It answers "what does this branch change?" and "what changed between these two releases?" without a commit list; the commit counts in its header open a `log` window for that.

Read-only like `show` and `log`.

## Command line

```
mergediff compare A B                # the trees of A and B, like `git diff A B`
mergediff compare A                  # A against HEAD
mergediff compare A..B               # the same as `A B`
mergediff compare A...B              # merge-base(A, B) against B, like `git diff A...B`
mergediff compare A B -- PATH...     # only files under PATH (relative to the current directory)
```

- `compare` becomes a **reserved word** (as `show` and `log`).
- A and B are anything `rev-parse` resolves to a commit (SHA, branch, tag, `HEAD~3`, `origin/main`). Direction matters: A is the **left** (old) side, B the **right** (new) side, so a file only in B is Added.
- **One revision** (`compare A`) compares A with `HEAD` (A left, `HEAD` right). An empty side of `..` or `...` is `HEAD`, as in Git and `log` (`compare main..` is `main..HEAD`).
- **No revision**, or three or more, is a usage error showing the forms. `-n`, `-o`, `--auto-apply` are usage errors (`-n`: "-n is only valid with log").
- **Help:** `mergediff help compare`, `compare --help` and compare's usage errors print its own usage (`compareUsage` in `command/compare.go`), in the short form of `show` and `log` (no Options section: compare takes none of its own; the one-line window-settings pointer); `help` lists `compare` as a topic.
- `...` uses the merge base as the left side, as Git does. With several merge bases (a criss-cross merge) Git's choice is kept (`merge-base A B`'s first result) and the header says `multiple merge bases · using <short>`. With none (unrelated histories): `githistory.ErrNoMergeBase`, exit `2`, `A and B have no common ancestor`.
- **Identical contents** (after `PATH` limits; also two names for one commit, or `compare HEAD`): the window opens with an empty list saying `No differences`, the header and the count links as usual (two branches can have the same tree and different commits, e.g. after a revert). Exit `0` when it closes.
- Exit codes: `0` when the window closes; `2` for usage errors, outside a working tree, an unknown revision, no merge base, an unborn `HEAD` used as a side (`githistory.ErrNoCommitsYet`, as `log`), `git` missing or older than 2.11.

`git difftool -d A B` already opens a directory diff of the two trees with *editable-looking* temporary files. `compare` differs in being read-only, in listing renames, in showing the revisions' commits and in opening `log` for the range. GIT.md says so (Phase 3), and notes that Git stops detecting renames past `diff.renameLimit` (1000 files by default), so in a very large comparison a rename can show as a delete and an add.

## Behaviour

### Names

A revision is shown **as typed with its short hash in parentheses**: `main (3f2a1b9)`. A name that is already a hash (or starts one) shows once, as the short hash. A name longer than 40 characters is shortened in the middle (`middleEllipsis`). For `A...B` the left side is `merge-base (3f2a1b9)`. The tooltip is the full hash. Copy choices ("path at revision") use the short hash, never the name: a branch moves, the hash keeps pointing at what was compared.

### The window (`compareview.ts`)

- Title `mergediff — Compare <A> ↔ <B> · <repo>` (the names only, shortened in the middle when long).
- **Header:** two blocks, left and right, each with the name (a ref chip), the short hash and the commit's subject, author and date; between them `→`, or for `...` `merge-base <short> →` with a note that the left side is the merge base. Below, the **counts**: `N commits in B not in A` and, when non-zero, `M commits in A not in B`, each a link that opens a log window (below). They are counted in the background (`rev-list --count`, limited to the `PATH`s like the list, so a link's count is the log window's pill) and read `…` until known.
- **Filter bar and list:** `changelist.ts`, exactly `show`'s (chips `All changes`, `Modified`, `Added`, `Deleted`, `Renamed`; `Group by directory`; the Lines column from `--numstat`; renames as `new ← old`; mode-only changes; blocked rows with a reason). No differences: the list says `No differences`.
- **Opening a file:** double-click, `Enter`, `F7`: a read-only file window, key `compare:<path>`, Feature 7's window with the labels `<file name> · <A> (<short>)` / `<file name> · <B> (<short>)` (names as above; the tooltip `<short>:<path>`).
- **Next file** (Feature 6) works, as in `show`: `navPrefixes` gains `compare:`, `navSession` builds the file from the `RevCompareSession`, `setNavOrder` accepts it.
- **Count links:** open a child window with a `LogSession` for the range `A..B` (the first link) or `B..A` (the second), A and B as typed (for `A...B` too: `A..B` is what the merge base reaches B by, and `B..A` is A's side). Key `log:<range>`, one per range (again focuses it). The child is a normal log window (Feature 8) with the same `PATH`s and no `-n`, built from the open repository (no second `Open`). It can open file windows and `show` windows of its own.
- **`F5`** resolves the names again (a branch may have moved), reloads the header, the counts and the list, and keeps the filter; open windows keep what they show.
- **Closing** asks while file or log windows are open (`OpenChildren` counts both) and closes them, and what they opened, with it.
- **Status bar:** left the key hints; right `N files · +A −D · mergediff <version>`.
- **Keys**, copy menus and closing as in `show` (Feature 7).

### Edge cases

- A and B are the same commit after resolving (two names for it), or `compare HEAD`: the empty window, both counts 0 (no links).
- A is an ancestor of B (a fast-forward): `compare A B` and `compare A...B` list the same files; the second count is 0 and its link is absent.
- `A...B` after a criss-cross merge: `multiple merge bases · using <short>`; the counts and links stay `A..B` and `B..A`, which do not depend on the base Git picked.
- Binary, symlink, submodule and large files: blocked rows as in `show`.
- A tag that points at a tag object resolves to its commit (`^{commit}`).
- `git` fails: dialog, the window stays open.

## Design

### `internal/githistory` additions

```go
var ErrNoMergeBase = errors.New("no common ancestor")

type Compared struct {
    Left, Right         Commit // resolved, full hashes
    LeftName, RightName string // as typed ("HEAD" for an omitted side)
    A                   Commit // the left side as typed (differs from Left for A...B)
    Base                *Commit // for A...B: the merge base used (Left is then Base)
    MultipleBases       bool
}
func (r *Repo) ParseCompare(a, b string, threeDot bool) (Compared, error) // ErrUnknownRevision, ErrNoMergeBase, ErrNoCommitsYet
func (r *Repo) Ahead(c Compared, specs []string) (ahead, behind int, err error) // rev-list --count B ^A, A ^B -- specs (A as typed, not the base)
```

- The list is `Changes(left, right, specs)` from Feature 7. Nothing new there: that call already takes two arbitrary commits, which is why this feature is small.
- Splitting `A..B` / `A...B` reuses `SplitRange` (Feature 8); a side is resolved with the same `tip` logic as `ParseRange`, so an unborn `HEAD` is `ErrNoCommitsYet`.

### Session and bound API

- `session.RevCompare Mode = "compare"` in `session.go`'s const block. The names `Compare` are taken in `internal/session` (`session.Compare` the text diff, `ScratchSession`'s compare, the bound `Compare`), hence `RevCompare` for the mode, `RevCompareSession` for the type and `Rev…` in the method names below. `command.Compare` is free in `internal/command`.
- `RevCompareSession` (`internal/session/revcompare.go`): the repo, the names as typed, `Compared`, the pathspecs, the cached change list (built with Feature 7's `describe`), the counts (background, `crash.Go`, a generation per `F5` as `LogSession.reload`), `Reload()`.
- `session.newLogSession(repo, spec, specs, limit)` is split out of `StartLog` so a log child reuses the open repository.
- Bound methods (`ctx` first, `callerAs[*session.RevCompareSession]`):

```go
RevCompareInfo(ctx) (session.RevCompareInfo, error)   // both commits, names, labels, base, multiple, counts so far {ahead, behind, known}
RevCounts(ctx) (session.RevCounts, error)             // waits for the background counts
RevChanges(ctx) ([]session.FileChange, error)         // the list
OpenRevFile(ctx, path string) error                   // child "compare:<path>"
OpenRevLog(ctx, which string) error                   // "ahead" | "behind": child "log:<range>"
ReloadRevCompare(ctx) error                           // F5
```

- `OpenChildren` counts keys with prefixes `compare:` and `log:`; `navPrefixes` has `compare:` only. Closing is transitive (compare → log → show → its files); a test covers the four levels.
- Copy choices are Feature 7's (`name`, `repo`, `revision` with the short hash); `RowCopyChoices` serves the list.

### Frontend

- `compareview.ts`, `compare-core.ts` (DOM-free: the name labels `main (3f2a1b9)`, header texts, count and link texts), `main.ts` `Mode.RevCompare` branch.
- Reuse Feature 8's `changelist.ts` under compare's own two-block header; `commitpanel.ts` is not used (its header is one commit's).
- Styles: a two-block header from the existing tokens and ref-chip colours.

## Phases

### Phase 0 — Mockup (approved 2026-12-05)

`docs/mockups/mergediff-compare-{light,dark}.png` (2492 px wide, the frame of the other history mockups): `main` ↔ `feature/checkout-session` with `A...B`. It shows two commit blocks (left A, right B: ref chip, short hash, subject, author and date), the merge-base between them, the two count links and a note that the left side is the merge-base, then the `show` filter bar and a nine-file list with every status. The mockups commit with this spec.

### Phase 1 — Backend

1. `testrepo.CrissCross(t)` in a file of its own (a criss-cross merge and an unrelated root), leaving `History` as it is.
2. `githistory`: `ParseCompare`, `Ahead`, `ErrNoMergeBase`, with tests on `testrepo.History`, `CrissCross` and `Empty`: `A B`, `A` (against HEAD), `A..B`, `A...B`, empty sides, several merge bases, unrelated histories, an unknown name, a tree-ish rejected, an unborn HEAD, the counts with and without pathspecs, an annotated tag, identical revisions; the new calls in `TestOnlyReads`.
3. `RevCompareSession`, `newLogSession`, bound methods with tests (identical revisions give an empty list, counts arriving later, `OpenRevLog` ranges and keys, `Reload`, next file over `compare:` children, closing four levels deep). Regenerate bindings.

**Acceptance:** `make check` green.

### Phase 2 — Command and window

1. `command.Compare` with `compareUsage`, `select.go`, `usage.go`, `help.go`; usage-error tests (no revision, three, `-n`, `-o`, `--auto-apply`), `compare A`, `A..`, `..B`, exit codes.
2. `compareview.ts`, `compare-core.ts` (+ `node --test`), `main.ts`, styles, the file window, next file, the log child, `F5`, the close flow.
3. `scripts/dev/log-repo.sh` gains branch `feature/checkout-session` (from `main` a few commits back, with every status: modified, added, deleted, renamed, mode-only, binary, symlink; `history-repo.sh` and `show.sh` stay unchanged; `log.sh` checks only ranges this branch does not touch); `make dev-compare` (`A ?= main`, `B ?= feature/checkout-session`, three dots by default as in the mockup).

**Acceptance:** `make dev-compare` matches the mockup in both themes; the count links open the log windows; a file opens with the right labels; `F7` moves between files; `F5` picks up a moved branch; closing asks while windows are open.

### Phase 3 — End-to-end and docs

`scripts/e2e/compare.sh` (approved): usage errors, exit codes (no merge base, unborn HEAD), the empty window for identical revisions, `compare A` against HEAD, the window and its names, a file window and next file, a log child (and a `show` window from it, all closed with compare), `F5`, closing. `cli.sh`: `compare` as a reserved word, `help compare`, `-n` rejected. CLAUDE.md (Goal, Features, CLI, reserved words), docs/architecture.md (bound methods, `RevCompareSession`, "Compare window", file map), docs/history.md, README, GIT.md (`compare` against `git difftool -d A B`, `diff.renameLimit`), SCREENSHOT.md (screenshots of the real window, light and dark, as for show and log), this file's status.

## Decisions (confirmed 2026-12-05)

1. **Identical revisions** open the window with an empty list ("No differences"), exit `0`.
2. **`compare A`** compares A with `HEAD` (empty when A is `HEAD`); no revision is a usage error.
3. **Counts are links** to a log window, reusing Feature 8.
4. **Names as typed with the short hash**: `main (3f2a1b9)` in headers and pane labels; the title has the names only; copies use the hash.
5. **Reserved word** `compare`.
6. **An empty side** of `..` / `...` is `HEAD`.
7. **A separate fixture**, `testrepo.CrissCross`; `History` is unchanged.
8. **The sample branch** goes into `log-repo.sh`; `history-repo.sh` is unchanged.
9. **Closing four levels deep** (compare → log → show → files) is tested.
10. **`F5`** resolves the names again and reloads.
11. **Counts follow the `PATH`s**, so a link's count matches the log window it opens.
12. **An empty window still shows the counts.**
13. **`diff.renameLimit`** is documented, not worked around.
14. **An unborn `HEAD`** as a side is an error (exit `2`), as in `log`.

## As built

Differences from the text above, all small:

- `RevCompareSession` also has `LogRange(which)` (the range a count opens, so the window key is known before the log is built) and `LogFor(spec)`, which refuses any range but the two counts'. The row copy menu uses the shared `RowCopyChoices` binding; no `Rev…` variant was needed.
- `ShowSession`'s list and file opening became `describeChanges` and `openGitFile`, shared with compare; `gitFile` gained display names for the pane labels and a title part (`<path> · A ↔ B`), while tooltips and copies keep the short hashes.
- `githistory.tip` now uses the new `side` (one resolve for ranges and comparisons, telling an unborn `HEAD` from an unknown name).
- The header captions read `LEFT · A` / `RIGHT · B` as in the mockup; a zero first count stays as plain text (no link), `…` while counting. The counts row is a live region; its plain texts are block elements so AT-SPI exposes them.
- `compare A..B C` and `compare A B..C` are usage errors (a range and a revision); so is `^REV`.
- The general help's line reads `mergediff help [COMMAND]` with the topics listed under it, since five no longer fit the column.
- `changelist.ts` takes the empty text (`noneText`), so compare says `No differences`. The list's message element is not exposed to AT-SPI (true for show's `No file changed` too), so `compare.sh` checks `All changes 0` instead.
- `log-repo.sh`'s `feature/checkout-session` is made in the working tree (a binary file, a symlink and a mode change are simpler there): three commits from `main~3`, nine files, three commits ahead and five behind.

## Finishing

1. Make sure the branch is up to date with `main` (`git fetch && git rebase origin/main`), and `make check` passes. Branch `feature/git-compare`, created after Feature 8 is merged.
2. Push the branch and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed). Use the summary of all phases as the description.
3. **Stop.** Do not merge the PR yourself; the maintainer reviews and merges it.

## Out of scope

The working tree or index on either side (`git difftool -d`), three revisions or a three-way comparison, comparing trees or blobs that are not commits, comparing two selected commits of the log window, a combined diff, editing either side, a per-commit breakdown of the range inside the compare window (the log child does that), working around `diff.renameLimit`.

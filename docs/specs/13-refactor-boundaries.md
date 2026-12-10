# Refactor 3 — Boundaries and duplication

> **Status: DONE (revision 2, 2026-12-09; decisions confirmed, see the end).** Second of two specs from the code review of 2026-12-07. `docs/specs/12-bug-fixes.md` is merged (PR #22): several steps here move code that spec 12 fixed, and the refactor must carry the fixes, not the bugs. Line numbers and counts are as of the review (`714eea7`); spec 12 moved some, so find each target by name. Came before specs 14 (connectors), 15 (window titles) and 16 (shell completion), which were updated afterwards to the new structure.

Instructions for Claude Code. Read this file together with `CLAUDE.md` and `docs/architecture.md`; everything in `CLAUDE.md` still applies. Where this file and `CLAUDE.md` disagree, this file wins, and you update `CLAUDE.md` to match (Phase 6).

## Goal

mergediff started as a diff and merge tool. With `resolve`, `show`, `log` and `compare` it is now also a Git history viewer. Git code is ~3.8k of 10.1k lines of Go source and ~2.6k of 8.1k lines of TypeScript source. 24 of 46 bound methods serve Git windows, and the Git sessions are 54 % of `internal/session`.

The Git code is well contained at the bottom (`gitexec`, `gitconflict`, `githistory`), but it leaks upward:

- `gui` imports `gitconflict` and `githistory` and type-switches on `ShowSession`, `LogSession`, `RevCompareSession` and `ResolveSession` (28 references after spec 12).
- Each child-window kind is described four times in `gui` (`open*` funcs, `navSession`, the `openChildren` switch, `navPrefixes`).
- `DiffSession` does four jobs depending on which fields are set, one of them "a file at a Git revision".

The frontend grew the same way:

- The directory diff and Conflicts window predate `changelist.ts` and were never moved onto it.
- `merge.ts` and `diffview.ts` duplicate their save, file-edge and caret flows.
- Five list windows build their status bar, backend and close flow by hand.

This refactor:

1. Draws the boundary. The generic diff/merge layer (`session` core, `gui`) does not know about Git. Git windows plug in through small interfaces.
2. Removes duplication, in Go and TypeScript (roughly 600–800 lines in all).
3. Makes the long setup closures readable.
4. Records the scope decision, so the next Git feature is a deliberate choice, and says what mergediff now is: a diff and merge tool for everyday code review that reads Git directly (README, GIT.md, the GitHub description).

## Behaviour changes

None visible to users: windows, exit codes, keys, dialogs and output are unchanged. `make e2e` is the guard.

Internal only:

- Bound methods move to new files in `gui`; their names and signatures stay.
- If decision D1 picks the `session/history` package, the generated bindings' import paths for its types change, and the frontend's type imports move with them, in the same commit (as in spec 04).

## Before you start

- Branch `refactor/boundaries` from an up-to-date `main` after spec 12 is merged.
- **Baseline:** `make check` and `make e2e` (ask the maintainer first; it steals focus). Record the results. Every phase must end with the same results.
- No new dependencies, except what decision D3 allows.
- Each numbered step is one commit. Intermediate commits may fail; the **last commit of each phase** is `gofmt`-clean with `make check` green.
- A step that turns out to save little or to make the code harder to follow is dropped, with a line under "As built". The goal is less code that reads better, not abstraction for its own sake.

## Phases

### Phase 1 — Go: small duplication (no structure change)

1. **`command: shared argument checks`**:
   - `usageFor(usage, format, args...) *UsageError` replaces the five `xxxUsagef` helpers (`compare.go:54`, `log.go:60`, `resolve.go:48`, `show.go:48`, `settings.go:64`).
   - `rejectFlags` takes the command's usage, the flags it accepts and an optional reason ("it only reads the repository"), and replaces the six hand-written flag checks (`resolve.go:55-65`, `show.go:56-68`, `log.go:67-77`, `compare.go:61-73`, `settings.go:30-43`, `command.go:64-76`). Error texts stay byte for byte: existing tests pin them.
   - `splitPaths(opt, args)` replaces the three `DashDash` splits.
   - `help.go:44`'s topic list is built from `helpTopics`.
2. **`textio: IsBinary and ErrTooLarge`**:
   - `textio.IsBinary(data)` is used by `textio` and `gitconflict/conflicts.go:213`.
   - One `textio.ErrTooLarge` replaces `session.ErrTooLarge` (`open.go:26`) and `githistory.ErrTooLarge` (`history.go:23`).
   - `dirdiff.ReasonTooLarge` is derived from `MaxOpenSize`, and `dirdiff.MaxOpenSize` (an alias) goes.
   - The translation in `session/show.go:306` goes.
3. **`diff: drop spanBuilder's gap merging`** (`chars.go:110-133`). `widenToWords` already merges with the same rule, and `b.gap += text` is quadratic on long lines. `chars_test.go` stays green unchanged.
4. **`gitexec: batch reads, filtered content, Open`**:
   - `gitexec` gains `Batch` (`cat-file --batch`, used by `gitconflict.readBlobs`) and `BatchCheck` (`--batch-check`, used by `githistory.Sizes`, which stops writing into the caller's slice).
   - It also gains `Filtered(obj, path)` (`cat-file --filters`; both `Content` functions use it) and one `Open(dir)`.
   - The one-line `git` / `gitIn` wrappers in `gitconflict/repo.go:41-44` go (15 call sites).
5. **`dirdiff, config: small cleanups`**:
   - `newBuffers()`, and drop the nil branch in `sameFiles` (the test passes buffers).
   - Move `CheckRoot` next to `walk`.
   - In `config/edit.go`, compile `keyLine` once per call.
6. **`session: pending[T]`**: a generic background result with `Wait()` / `Peek()` and `Cancel()`. It replaces `logCount` and `revCounts` and keeps spec 12's B10 behaviour: a reload cancels the count it replaces, `Close` cancels the running one and waits (at most 3 s) for it to return, and `gui.Run` closes the sessions still open when the app ends (`Windows.shutdown`); `cancel_test.go` stays green. One mapping from `githistory.Commit` feeds `CommitView`, `CommitRow` and `RevSide`.

**Acceptance:** `make check` green; `go test -race ./internal/...` green; `goimports -l` clean (it flags `gitconflict/conflicts.go`, `edited.go`, `operation.go` today).

### Phase 2 — Go: the session and gui boundary

7. **`session: ReadOnlyDiffSession`**. Split from `DiffSession` (`session/diff.go:14-31`): a view plus a copy-choices function, still `Mode: "diff"`. Show changes, a file at a revision, and a directory entry's read-only cases use it. `DiffSession` keeps only editable file diffs, so `SaveSide`, `OpenSide` and `CopyChoices` lose their field-state branches. gui already reaches these through `sideSaver` / `sideOpener` / `copyChooser`.
8. **`gui: one table of child kinds`**. One table replaces `open*` × 7 (`registry.go:200-457`), `navSession` (`nav.go:212-243`), the `openChildren` switch (`registry.go:481-513`) and `navPrefixes` (`nav.go:72`). Each entry gives:
   - the key prefix and how to parse a key;
   - whether the kind takes part in next file;
   - whether it needs `reserve` (only `merge:` does today; the inconsistent calls go);
   - the text for "open windows";
   - and how to build its session from the parent's.

   Preferred shape (decision D2): list sessions implement `Child(key string) (session.Session, error)` and `ChildKey(args) string`, so gui stops type-switching on concrete Git session types. Expected: −200 to −250 lines.
9. **`gui: no gitconflict import`**. `Side` comes in as a string, validated in `session.ResolveSession.Accept`. gui imports neither `gitconflict` nor `githistory`.
10. **`session: Git windows in their own package`** (decision D1):
    - `session/history` holds `show.go`, `log.go`, `revcompare.go`, `gitFile` and `describeChanges`.
    - `session/conflicts` holds `resolve.go`, built on an exported merge constructor that takes a save function.
    - The `session` core keeps `Session`, `View`, the diff, merge, scratch and dirdiff sessions, and copy-path.
    - Bindings are regenerated and frontend type imports updated in the same commit.
    - `ResolveSession.res` is folded into `ResolveSession`.
11. **`session: optional Close and Child documented`**. The `Session` interface stays `View` + `ExitCode`; `Close()` (spec 12) and `Child()` are optional capabilities like the others. `docs/architecture.md` gets a short table: interface → which sessions implement it.
12. **`gui: split api.go by window kind`**: `api.go` (shared: LoadSession, Quit, close guard, settings, copy, CharDiff(s), Compare, Version), `api_dir.go`, `api_resolve.go`, `api_history.go`. A pure move; no shared abstraction (each Wails binding must be its own method).

**Acceptance:**
- `make check` and `make e2e` at baseline.
- `go list -deps ./internal/gui` shows no `gitconflict` / `githistory`.
- `grep -c 'session\.\(Show\|Log\|RevCompare\|Resolve\)Session' internal/gui/*.go` (non-test) is 0.
- `internal/session` (core, without the sub-packages) has no `git` import.

### Phase 3 — Frontend: editor views

13. **`frontend: shared save, file-edge and caret helpers`**:
    - `saveWithOverwrite(save, name)` in `diffedit.ts` replaces the loop in `merge.ts:226-245` and the recursion in `diffview.ts:205-213`.
    - `installFileEdge(...)` in `fileedge.ts` replaces `merge.ts:289-301` and `diffview.ts:386-401`.
    - `caretTo(view, pos)` in `nav.ts` replaces `merge.ts:170-173`, `:396` and `diffview.ts:368`.
    - One dirty reporter replaces `markDirty` and `reportedDirty`.
14. **`frontend: one popup menu helper`**. `menu.ts` handles open/close, `aria-expanded`, ↑/↓/Home/End over enabled rows and click-outside, built on `copypath.moveTo`. It is used by the split button (`toolbar.ts:66-105`), the language menu (`langmenu.ts:59-94`) and the copy menu (`copymenu.ts:210-320`); the commit panel's radio keys (`commitpanel.ts:116-135`) and `filterbar.ts:157-167` share one roving-radio helper.
15. **`frontend: dialogs`**:
    - `confirmDialog` is built on `choiceDialog`.
    - The misplaced JSDoc moves (`dialogs.ts:131`, `merge.ts:181`).
    - `unsavedEntriesText` moves to `listwindow.ts`.
16. **`frontend: diff toolbar and renderDiffView split`**:
    - `createDiffToolbar` in `toolbar.ts` replaces `diffview.ts:375-437`.
    - `renderDiffView` (~360 lines) is split into comparison, navigation and save/load parts.
    - `recompare` and `sync` are created before the panes, so the `onEdit` listener (`diffview.ts:129-139`) no longer depends on later `const`s.
    - A `panes` tuple replaces `i === 0 ? left : right` (four places).
17. **`frontend: main() one render per mode`**:
    - `main.ts:130-330` becomes `renderMergeWindow`, `renderDiffWindow`, … with one dispatch.
    - The five list backends spread a shared `listBackendBase` (`rowCopyChoices`, `copy`, `setNavOrder`, `onChildSwitched`, `openChildren`, `guardClose`, `quit`).
18. **`frontend: chunk field identity and frames`**:
    - `chunkField` returns the same array when no entry changed (`chunks.ts:62-67`), so the early return at `merge.ts:323` works.
    - The per-change `requestAnimationFrame` at `merge.ts:321` is coalesced like `ScrollSync.onScroll`.
19. **`frontend: duplicate types`**:
    - One `Direction` (`nav.ts`) replaces `nextfile.ts:12` `Dir`.
    - `import type { Adjacent }` from bindings replaces `nextfile.ts:15`.
    - `log-core.ts:21` uses `util.plural`.
    - `compare-core.countNumber` and `filterbar.num` become one.

**Acceptance:** `make check` and `make e2e` at baseline; `merge.ts` + `diffview.ts` + `main.ts` together at least 25 % shorter.

### Phase 4 — Frontend: list windows

20. **`frontend: status columns`**. `statuscols.ts` holds `badgeColumn`, `linesColumn`, `statusColumn`, `renderLines`, `groupTags(counts, order)` and one status name/badge table. It replaces `dirview.ts:83-90,100-113,135-179,224-235` and the copies in `changelist.ts:172-232` / `show-core.ts:28-77,133-142`. About −60 lines.
21. **`frontend: one list filter pipeline`**. `applyListFilter(rows, chips, f, groupKey)` and one `ListFilter` type in `filelist-core.ts` replace `dirItems`, `resolveItems` and `showItems`, along with `DirFilter`, `ResolveFilter` and `ShowFilter`.
22. **`frontend: generic list panel`**:
    - `makeChangeList` becomes `makeListPanel<T>({chips, columns, renderGroup, blocked, items, emptyText, multi?, rowClass?, selected?, sendNavOrder?})` in `listwindow.ts`.
    - `dirview.ts:273-347` and `resolveview.ts:246-304,373-392` move onto it; dirview adds its checkbox through the filter bar.
    - About −85 lines.
23. **`frontend: change-list window shell and status bar`**:
    - `changeListWindow({version, hint, noneText, backend, extraKeys})` replaces the near-identical `showview.ts:255-307` / `compareview.ts:95-109,198-226`.
    - A `statusBar(version, hint)` helper replaces five hand-built status bars (`· mergediff ${version}` is written in 9 places).
    - `listClose` gets optional `unsaved` / `question`.
    - The F7 `!repeat` guard is shared.
    - About −60 lines.
24. **`frontend: CommitPager`**. The Log window's paging state is `loaded`, `total`, `done`, `busy`, `pageError` and `generation`, with `loadMore`, `loadAll` and `reload`. It moves into a DOM-free `CommitPager` in `log-core.ts` with `node --test` tests, carrying spec 12's B19 and B20 fixes. `renderLogView` (~390 lines) keeps only DOM wiring. The constant `hint` goes, and `updateCounts` stops wiping a "cannot be opened" hint.
25. **`frontend: dead code`**. Remove:
    - `filelist-core` `sortByPath` and `matchesText` (tests only; move what the tests need, or drop them);
    - `ChangeList.message` and `setChanges(null)`;
    - `CommitList.selectedRow` / `selectedIndex`;
    - the unreachable `.catch` at `compareview.ts:228-234`;
    - `ResolveSession.res` if not already gone.

    Move `dateText` from `commitpanel.ts` to `show-core.ts` (and test it).
26. **`frontend: CommitList on shared virtual rows`** (decision D4, optional). This shares `rendered`, `visibleWindow`, reveal, `aria-activedescendant` and `lastPress` with `FileList`, about −90 lines. Do it only if it reads better than the two copies.

**Acceptance:**
- `make check` and `make e2e` at baseline.
- `dirview.ts`, `resolveview.ts`, `showview.ts`, `compareview.ts` and `logview.ts` together at least 20 % shorter.
- Each list window's file is window-specific code only.

### Phase 5 — Formatting and comments

27. **`frontend: formatting`** (decision D3). CLAUDE.md says "Prettier defaults" (80 columns), but most files use 120–130 columns and nothing checks it. Add `prettier` **3.10.2** as an exact dev dependency (no `^`: formatting changes between versions), a `.prettierrc` with `printWidth: 120` and Prettier's defaults otherwise, and a `.prettierignore` for `bindings/` and `dist/`. It formats `frontend/src` (`*.ts`, `styles.css`) and `frontend/index.html`. `make check` runs `prettier --check`; a `make format` target writes. The reformat is one commit of its own (formatting only), and CLAUDE.md's "Keep code formatted" line names the width and the check.
28. **`docs: stale comments`**:
    - Package docs of `session` (`session.go:1-6`) and `githistory` (`history.go:1-8`, its command list).
    - `filelist.ts:4-6`, `filelist-core.ts:2-3` ("later, the conflicts view").
    - `filterbar.ts:3-4`, `listwindow.ts:1-4`, `rowcopy.ts:1-2` ("the two list windows").
    - `gui/window.go:24` (`quit` closes only a child).
    - `session/dirdiff.go:160` ("read-only").
    - `nav.go:13,212-214` and `api.go:498-507` (compare windows).
    - `registry.go:222` ("saved saved"), `registry.go:478-479`.
    - `merge/merge.go:104` ("unreachable": it happens on `Lines`' coarse fallback).
    - `command/select.go:20-22` (wrap).

### Phase 6 — Docs and scope

29. **`docs: architecture, history, CLAUDE.md`**:
    - `docs/architecture.md`: file map (new files and packages), "Bound API" (files per kind), the session capability table, the child-kind table, "List windows" (the list panel).
    - `docs/history.md`: a "Refactor 3" entry.
    - CLAUDE.md:
      - Repository layout (`session/history`, `session/conflicts` if D1);
      - the Bound API invariant "gui imports no Git package";
      - Features;
      - Goal: the positioning below;
      - **Out of scope**: the scope rule (decision D5).
30. **`docs: positioning`**. mergediff is no longer only a diff and merge tool: it is a tool for everyday code review that reads Git directly. Use these approved texts (2026-12-09):
    - README, first paragraph (the feature list stays): "A lightweight, cross-platform **diff and merge tool for everyday code review**, inspired by the JetBrains merge tool. Besides a **3-way merge** and editable **2-way** and **directory** diffs, it reads Git directly: `mergediff show`, `log` and `compare` open a commit, a range of history or two branches with the files they changed, and `mergediff resolve` lists all of a merge's conflicts in one window. It never changes your commits. One small binary for Windows, macOS and Linux that also works as a Git `mergetool` and `difftool` (see [Git integration](GIT.md))."
    - GIT.md's introduction and CLAUDE.md's Goal say the same in their own words.
    - The GitHub repository description (set at "Finishing", not in a commit): "A lightweight, cross-platform diff and merge tool for everyday code review: 3-way merge, editable 2-way and directory diffs, and read-only views of Git commits, history and branch comparisons, plus a conflict resolver. One small native binary for Windows, macOS and Linux; works as a Git mergetool and difftool."

**Acceptance:** `make check` and `make build && make e2e` at baseline. Manual check: a merge (`make dev`), a directory diff, `make dev-resolve`, `make dev-show`, `make dev-log`, `make dev-compare`, each opening a file and closing.

## Finishing

1. Before the PR: `git fetch && git rebase origin/main`, `make check`.
2. Push and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed), with the summary of all phases as its description.
3. Ask the maintainer, then set the GitHub description (step 30) with `gh repo edit --description`.
4. **Stop.** Do not merge the PR yourself.

## As built

Differences from the text above, by phase.

**Phase 1:**

- **Step 1:** `rejectFlags` takes a `flags` value (what a command accepts); all commands now check in one order: `-o`, `--auto-apply`, `-n`, the settings flags. Before, `help`, `version` and `settings` checked `-n` or the settings flags earlier, so only a command line with two rejected flags names a different one first; every message is unchanged.
- **Step 4:** `gitexec.Open` already existed. `gitconflict.Open` and `githistory.Open` stay as one-line wrappers because each returns its own `Repo` type. `Filtered` takes one object name (`<rev>:<path>`, `:<stage>:<path>`), not a revision and a path. `githistory.Sizes` became `gitexec.Repo.BatchCheck`.
- **Step 2:** `session/show.go` still names the path when a file is too large (`read LEFT: src/a.go is larger than 5 MB`): `githistory.Content`'s error would name the object, with its full hash. It checks `textio.ErrTooLarge`; there is no second error type to translate.
- **Step 6:** the "one mapping from `githistory.Commit`" part is dropped. `CommitView`, `CommitRow` and `RevSide` share seven fields; sharing them would mean an embedded struct in bound types (a change to the generated bindings) to save a few lines. `waitStopped` moved into `pending.Stop`.

**Phase 2:**

- **Step 8:** the table (`childKinds` in `gui/children.go`) and `session.Parent` (`Child(key)`) replaced the type switches, but saved only a few lines net: each kind still needs a one-line bound helper, and the key helpers (`CommitKey`, `LogFileKey`) moved into the session core instead of a `ChildKey` method. `reserve` is set for `merge:` only.
- **Step 10:** `pending.go` (the background counts) went to `session/history`, its only user. The core exports what the Git windows build on: `NewMerge` (with `MergeOptions`, whose `Save` is the conflict's write-and-add), `NewReadOnlyDiff`, `DiffTexts`, `Detect`, `PathChoices`, `NewChoice`, `MissingChoice`, `AsChild`, `UnknownChild` and the exit codes.
- **Acceptance:** `go list -deps ./internal/gui` cannot drop `gitconflict` / `githistory`: dependencies are transitive, and gui must reach `session/history` and `session/conflicts`. Checked instead: gui's own imports (`go list -f '{{.Imports}}'`) include neither, the generic layer (registry, nav, children, close) names no Git session type, and the per-window bound methods (`api_resolve.go`, `api_history.go`) name only their window's session. `go list -deps ./internal/session` has no Git package.

**Phase 3:**

- **Step 12 (fixed in Phase 3):** the `api.go` split had detached multi-line doc comments from the moved methods, which also dropped them from the bindings; redone from the pre-split file (`7d4f119`).
- **Step 13:** `saveWithOverwrite(save, confirmOverwrite)` takes the question as a function, so it stays DOM-free and tested in `diffedit.test.ts`; the dirty reporter is `changeReporter`, beside it.
- **Step 14:** the key moves are `util.moveOver` (booleans); `copypath.moveTo` maps choices onto it. Tab in the Apply split button's menu now closes it, as in the other menus.
- **Step 16:** `ScrollSync` hooks the panes' scroll events in its constructor, so it cannot exist before them. The comparison (`diffcompare.ts`) and navigation (`diffnav.ts`) objects the edit listener reports to are created first and `attach` the panes; each pane's file (modified state, Save, settling) is `paneFiles` in `diffview.ts`.
- **Step 17 and acceptance:** `merge.ts` + `diffview.ts` + `main.ts` went from 1,294 to 965 lines (−25 %), partly by moving code: the merge summary and side-pane character marks to `highlight.ts`, the Wails glue every window shares to `backend.ts`, the diff's comparison and navigation to their own modules. The frontend's non-test sources as a whole grew from 8,463 to 8,629 lines (module headers and doc comments on the new helpers); the duplicated save, file-edge, menu and radio-key code is gone.

**Phase 4:**

- **Step 21:** `dirItems` is gone too; the directory view passes `dirBase` (Show unchanged) to the panel as its `base`, and `unchangedCount` feeds the checkbox label.
- **Step 22:** the panel takes `groupKey`, `base`, `emptyText`, `verb` ("merged" in the Conflicts window), `shown` and `selected` hooks. The Conflicts list now exists from the start (it used to appear with Git's first reply); `FileList.setSubtitle` puts the branch names on Yours / Theirs when they arrive.
- **Step 23:** `stepKeys` is the shared F7 guard. The Log window takes `statusBar` in step 24, with its pager.
- **Step 24:** `CommitPager` tracks the request on its way as a promise (`busy` while the newest one runs), so Load all awaits it instead of polling every 50 ms.
- **Step 25:** `ResolveSession.res` went in Phase 2 (step 10).
- **Step 26 (D4): dropped.** `CommitList` and `FileList` share only the render-window loop and `schedule` (~25 lines each); their selection (one index vs `Selection` with multi-select), keys, row filling and ARIA differ. A shared helper needed three callbacks and saved ~30 lines, not ~90, and both classes read worse with it.
- **Acceptance:** the five list windows went from 1,743 to 1,337 lines (−23 %); the frontend's non-test sources from 8,629 (after Phase 3) to 8,521.

**Phase 5:**

- **Step 27:** Prettier is pinned at **3.10.1**, not 3.10.2: `frontend/.npmrc`'s `min-release-age = 7` refuses 3.10.2 (released 2026-12-03) until 2026-12-10. Confirmed with the user 2026-12-09; a later bump goes in its own commit. Tooling (`build: Prettier for the frontend`) and the reformat (`style(frontend): …`, formatting only) are separate commits. `make check` runs `format-check`; `docs/release.md` lists `format` and `format-check`.
- **Step 28:** `registry.go`'s "saved saved" and the old `openChildren` comment went with step 8's rewrite; the `nav.go` / `api.go` line numbers moved with steps 8 and 12, and the comments meant are `NavRow`, `rowCopyChooser` and `RowCopyChoices`.

**Phase 6:**

- **Step 29:** most of `docs/architecture.md` (file map, Bound API files, the capability and child-kind tables) was updated with each step; this step added the list panel to "List windows" and the Phase 4 helpers to the file map. CLAUDE.md's old "Out of scope" sentence on VCS features and the read-only history views is folded into the scope rule; what stays lists only what the rule does not cover.
- **Step 30:** GIT.md's introduction also says what `resolve` writes.

## Decisions (confirmed 2026-12-09)

- **D1 (step 10):** the Git sessions move into `session/history` and `session/conflicts`; the bindings' import paths for their types change with the frontend's type imports, in the same commit.
- **D2 (step 8):** list sessions implement `Child(key)`; gui names no concrete session type.
- **D3 (step 27):** Prettier 3.10.2, exact pin, 120 columns, `*.ts`, `styles.css` and `index.html` (dependency approved).
- **D4 (step 26):** try sharing the virtual-row code; drop the step if it reads worse, with a line under "As built".
- **D5 (step 29):** the scope rule for CLAUDE.md's "Out of scope": "mergediff is a diff and merge tool that reads Git directly to make everyday code review easier. Its Git features only read: they never create, change or rewrite commits, refs, the index or the working tree. The exception is `resolve`, which is part of merging: it writes the resolved files and runs only `checkout --ours/--theirs`, `add` and `rm`, and it never commits. A feature that writes to the repository in any other way is out of scope."
- **Order:** spec 13, then 14, then 15.

## Out of scope

Behaviour changes (spec 12), new features (specs 14, 15), the merge engine's algorithm, `@codemirror/merge`, renaming the bound type `Windows`, changing event names, the Wails window leak workaround (`release_linux.go`), replacing the e2e harness.

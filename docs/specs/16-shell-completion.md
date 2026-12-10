# Feature 12 — Shell completion: `mergediff completion bash|zsh|fish`

> **Status: DONE (revision 4, 2026-12-10; As built at the end).** All decisions (D1–D10) confirmed 2026-12-08 / 2026-12-09 (D10 revised 2026-12-10). bash and zsh are required; fish (Phase 3) is optional.

Instructions for Claude Code. Read this file together with `CLAUDE.md`, `docs/architecture.md` and (for the CI changes) `docs/release.md`; everything in them (working rules, error handling, tests, versioning) still applies. Where this file and they disagree, this file wins, and you update them to match as part of the work (Phase 4).

## Goal

`mergediff completion SHELL` prints a completion script for bash or zsh (and fish, if Phase 3 is done) to stdout. Once the user loads it (README, Phase 4), `Tab` completes mergediff's subcommands, flags, setting keys and values, and **Git revisions and ranges** for `show`, `log` and `compare`, as Git's own completion does for `git log` / `git diff`:

```
mergediff co<Tab>                       → compare
mergediff compare ma<Tab>               → main
mergediff compare main...feat<Tab>      → main...feature/checkout
mergediff log v1..<Tab>                 → v1..HEAD  v1..main  v1..v2 …
mergediff --theme <Tab>                 → system  light  dark
mergediff settings set window-state <Tab> → normal  maximized
```

No window opens; nothing is read from the config file.

## Command line

```
mergediff completion bash
mergediff completion zsh
mergediff completion fish
```

- `completion` becomes a **reserved word** (as `show`, `log`, `compare`): the general usage, the reserved-words paragraph (usage text, README, `CLAUDE.md`) and `TestSelectReservedWords` list it.
- Exactly one argument, one of `bash`, `zsh` (and `fish` once Phase 3 is done). None, two, or another shell is a usage error naming the supported shells (`unsupported shell "pwsh": expected bash or zsh`; the list comes from the embedded templates, so it grows with fish).
- **Help:** `mergediff help completion`, `completion --help` and its usage errors print its own usage (`completionUsage` in `command/completion.go`), in the short form of `show` / `log` / `compare`, with one install line per shell (the README has the full guide). `help` lists `completion` as a topic.
- Rejects `-o`, `--auto-apply`, `-n`, `--version` and settings flags, as `settings` does (`rejectFlags`, from its `flags`: D9).
- Output: the script on stdout, exit `0`. Exit `2` for usage errors. A write error on stdout (closed pipe) is returned as an I/O error.
- **Behaviour change elsewhere (D9):** `mergediff help --version` becomes a usage error (`--version is not valid with help`); today it is silently ignored. Every other command's `--help` / `--version` behaviour stays as it is.

## What is completed

The scripts know the command line's shape; Git is asked only for refs (and, for `resolve`, conflicted paths). Everything is static except those two.

| Position | Completes |
|---|---|
| first word | the reserved words **and** file names, both offered together (D8; `./` forces files only) |
| after `--` (any command) | file names only |
| `-o` / `--output` | file names |
| `-n` / `--max-count` | nothing (a number) |
| `--theme`, `--window-state`, any `--KEY` setting flag | that setting's `Values`; also after `--KEY=` |
| a word starting with `-` | the flags valid at that point: the general ones at the top level; for each subcommand only those it accepts (`flags.accepts`, D7: `-n` / `--max-count` only after `log`, `-v` / `--version` not after `settings`, `help`, `completion`) |
| `show` | one revision |
| `log` | one range: `REF`, `A..B`, `A...B` |
| `compare` | `A` and `B`, or one `A..B` / `A...B` |
| `resolve` | conflicted paths (`git diff --name-only --diff-filter=U`), relative to the cwd (D3) |
| `settings` | `list get set unset path help` (`settingsArgs`); after `get` / `set` / `unset` a key; after `set KEY` that key's values |
| `help` | the help topics (`resolve show log compare settings completion`) |
| `completion` | `bash zsh fish` (only the shells that have a template) |
| `version` | nothing |

**Revisions.** Candidates are `HEAD`, `FETCH_HEAD`, `ORIG_HEAD`, `MERGE_HEAD` (each only when it exists), local branches, remote-tracking branches and tags (`git for-each-ref --format='%(refname:short)' refs/heads refs/remotes refs/tags`). **Ranges:** a word containing `...` or `..` keeps everything up to and including the dots and completes the part after them (`main...fe` → `main...feature/x`); `^`-prefixed words, `rev:path` and `@{…}` are not completed (the commands reject `^REV`). Outside a working tree, or without `git`, revisions complete to nothing; the script never prints an error.

**Single source.** The scripts are Go `text/template`s (`//go:embed`, one per shell) filled from the same data the commands use: the reserved words (`subcommands` in `select.go`), the help topics (`helpTopics`), the settings commands (`settingsArgs`), the flag table of `internal/cliargs` (`cliargs.Flags()`), each command's `flags` value (D7) and `config.Registry` (keys, `Values`, `Flag`). Adding a setting, flag or subcommand updates completion with no script edit; a Go test fails if a reserved word, flag or setting is missing from any generated script.

## Design

### The command

- `internal/command/completion.go`: `Completion{shell}`, `newCompletion`, `completionUsage`, `completionFlags`, `Run` (build `completionData`, execute the template into `Env.Stdout`). Registered in `subcommands`.
- `internal/command/completion/` (embedded): `mergediff.bash.tmpl`, `mergediff.zsh.tmpl`, `mergediff.fish.tmpl`. The data passed to them is one struct built in Go (`completionData`): subcommands, help topics, settings commands, per-subcommand flags (and the top level's), settings with values, shells.
- **Initialization cycle:** `subcommands` refers to `newCompletion`, so neither `newCompletion` nor anything it calls may read `subcommands` (Go rejects the cycle at compile time). `completionData` is built in `Run`.

### The flag data (D7)

`internal/cliargs` exposes its flag table read-only; it still knows nothing about commands. The `switch` and `switches` map of `lookup` become one ordered table, so parsing and the listing share it (no change to what is parsed):

```go
// FlagInfo describes one flag of the table (for shell completion).
type FlagInfo struct {
	Long, Short string   // "--output", "-o" ("" when none)
	TakesValue  bool
	Setting     bool     // a config.Registry flag
	Values      []string // a settings flag's allowed values
}

// Flags returns every flag, in table order: -o, -n, --auto-apply, -h, -v,
// then the settings flags in registry order.
func Flags() []FlagInfo
```

`internal/command`: each constructor's inline `flags{…}` becomes a package-level variable (`resolveFlags`, `showFlags`, `logFlags`, `compareFlags`, `settingsFlags`, `helpFlags`, `versionFlags`, `completionFlags`), plus `windowFlags` for the command line without a subcommand (every flag but `-n`; used only by completion, and a test checks it against `Select`). Next to `rejectFlags`:

```go
// accepts reports whether f's command takes fl. A new cliargs flag needs
// a case here and in rejectFlags; TestFlagsAcceptsEveryFlag catches it.
func (f flags) accepts(fl cliargs.FlagInfo) bool {
	if fl.Setting {
		return f.settings
	}
	switch fl.Long {
	case "--help":
		return f.help
	case "--version":
		return f.version
	case "--output":
		return f.output
	case "--auto-apply":
		return f.autoApply
	case "--max-count":
		return f.maxCount
	}
	panic("flags.accepts: unhandled flag " + fl.Long)
}
```

### `--help` and `--version` in `flags` (D9)

`flags` gains `help bool` (`--help` prints the command's `usage`; `""` is the general usage), `version bool` (`--version` prints the version) and `output bool` (only `windowFlags` sets it). One helper replaces the switches at the top of the `resolve`, `show`, `log`, `compare`, `settings` and `version` constructors: `--help` first (when `f.help`), then `--version` (when `f.version`), then `rejectFlags`, which rejects `--version` **last** when `!f.version` (so error order is unchanged; it replaces `settings`' hand-written check).

| Command | `help` | `version` | Result |
|---|---|---|---|
| `resolve`, `show`, `log`, `compare` | ✓ | ✓ | unchanged: own usage / the version |
| `settings` | ✓ | ✗ | unchanged: own usage / usage error |
| `version` | ✓ (general usage) | ✓ | unchanged |
| `help` | ✗ (ignored: prints the topic) | ✗ | **`help --version` is now a usage error** |
| `completion` | ✓ | ✗ | new |

Existing tests of every command's `--help` / `--version` must pass unchanged, except `help --version`'s, which is updated.

### bash

- Works without the `bash-completion` package and with bash **3.2** (macOS's `/bin/bash`, D4): no associative arrays, `mapfile`, `${var,,}`, `_get_comp_words_by_ref` or unguarded `compopt`. `COMP_WORDBREAKS` splits `--KEY=VALUE` at `=`; the script rejoins those words itself. Git Bash on Windows uses the same script.
- **Trailing space and files (D10).** Registered with `complete -o bashdefault -o default -F _mergediff mergediff` (no `nospace`): readline adds the space after a unique candidate and only the common prefix when there are several, so `main..fe<Tab>` → `main..feature ` and `fe<Tab>` with `feature/a`, `feature/b` → `feature/`. Bash does not split words at `.`, so a range candidate is always the whole word.
  - **Files only** (`-o`, after `--`, `./…`): the function returns no candidates, so `-o default` falls back to readline's own file completion (quoting, `/` after a directory, `~`) on every bash.
  - **First word** (reserved words and files): when no reserved word matches, it returns nothing (readline's file completion again); when one does, it adds `compgen -f` matches to the words, with `compopt -o filenames` on bash 4+ (guarded) so readline quotes and marks directories. Such a list always holds a word, so it never inserts a lone file name; on 3.2 the listing just shows file names unquoted.
  - **`resolve` paths:** `compopt -o filenames` on bash 4+; on 3.2 the paths are escaped with `printf %q`.

### zsh

A native `#compdef mergediff` function using `_arguments` / `_describe` / `_files` (not `bashcompinit`), so it can be saved as `_mergediff` in `$fpath` or `source`d after `compinit`.

### fish

`complete -c mergediff …` lines with `__fish_seen_subcommand_from` conditions and one helper function for revisions and ranges.

### Self-contained scripts (D1)

The scripts do not call Git's completion functions (`__git_complete_revlist`, zsh's `__git_*`), which are internal to `git-completion.bash` / `_git` and differ between bash and zsh. Each script has its own small ref lister and range splitter.

### Tests and CI (D6)

- The shell tests find their shell through an environment variable, defaulting to the name on `PATH`: `MERGEDIFF_TEST_BASH` (`bash`), `MERGEDIFF_TEST_ZSH` (`zsh`), `MERGEDIFF_TEST_FISH` (`fish`); a missing shell skips the test (with `t.Skip` naming it). Each test logs the shell's version, so CI shows which bash ran.
- **`.github/workflows/ci.yml`, `check` job (ubuntu):** installs `zsh` (and `fish` if Phase 3 is done) next to GTK, so the zsh tests run instead of skipping; bash there is 5.x. The job's name stays `check` (the `protected-main` ruleset requires it).
- **New job `completion-macos` (macos-latest):** checkout, setup-go, then `go test -count=1 -run 'Completion' ./internal/command` with `MERGEDIFF_TEST_BASH=/bin/bash` (3.2.57 on GitHub's macOS images) and `/bin/zsh`. No Node, GTK or Wails: `internal/command` does not import them. It runs on every pull request and push to `main` like `check` but is **not** a required check at first (a flaky macOS runner must not block merges); adding it to `protected-main` is the maintainer's call once it has proven stable. The job fails if `/bin/bash` is not 3.x, so a runner image change cannot silently drop the 3.2 coverage.
- `docs/release.md`, "Pull request checks": both jobs, and that only `check` is required.

## Phases

Order: 1 (bash), 2 (zsh), 4 (docs); 3 (fish) only on request.

### Phase 1 — The flag data, the command and bash

1. **Flag data (D7, D9):** `cliargs.Flags()` (one table; `TestFlags`: the table matches what `Parse` accepts); the `flags` variables, `help` / `version` / `output` fields, the shared `--help` / `--version` helper, `accepts`; `TestFlagsAcceptsEveryFlag`, `windowFlags` checked against `Select`; `help --version` is a usage error (test updated). Every other existing test passes unchanged.
2. `completion` command: constructor, usage, help topic, reserved word, `completionFlags`; the template data struct; Go tests for selection, usage errors (no shell, two, unknown), `help completion`, `completion --help`, `completion --version` rejected.
3. bash template and its generation; Go test: every reserved word, help topic, settings command, flag and setting key and value appears in the output.
4. Behaviour tests for bash (Go test that runs `$MERGEDIFF_TEST_BASH` on the generated script, skipped when missing): drive the function with `COMP_WORDS` / `COMP_CWORD` / `COMP_LINE` / `COMP_POINT` in a `testrepo` repository (`History` for refs, `Conflicted` for `resolve`) and check the table above: first word (words and files together), `--theme <Tab>`, `--theme=<Tab>`, `settings <Tab>` (includes `help`), `settings set theme <Tab>`, `compare ma`, `compare main...fe`, `log main..` (the refs after the dots), `-n <Tab>` (nothing), after `--`, `-n` only after `log`, `--version` not after `settings`, `resolve <Tab>` (the conflicted paths), outside a repository (no output, no stderr). The test runs with `compopt` both stubbed (bash 4+ path, calls recorded) and disabled (`enable -n compopt`, the 3.2 path). `bash -n` on the script.
5. CI (D6): the `completion-macos` job (bash 3.2); `docs/release.md` updated.

**Acceptance:** `make check` green; the pull request's `check` and `completion-macos` jobs green (bash 5.x and 3.2); `source <(go run . completion bash)` completes the examples in "Goal" in a real shell.

### Phase 2 — zsh

1. zsh template; Go test: generated, contains every word (as Phase 1).
2. `zsh -n` test (skipped without zsh); the `check` job installs `zsh`, and `completion-macos` runs it with `/bin/zsh`.
3. Behaviour test through `zsh/zpty` (a pseudo-terminal, so it runs in CI): load the script after `compinit` in a `zsh -f` child, type a line and `Tab`, read the candidates, for the same cases as bash. If it proves flaky on either runner, drop it, keep `zsh -n`, and check behaviour by hand instead (the examples in "Goal", `_mergediff` in `$fpath` and `source` after `compinit`); record which in "As built".

**Acceptance:** `make check` green; CI green with the zsh tests running (not skipped) on both jobs; the zpty test or the manual check done.

### Phase 3 — fish (optional)

A nice addition, not required for the feature: done after Phases 1, 2 and 4 if the maintainer asks for it, otherwise left for later (with its own README subsection and docs updates then).

1. fish template; Go test as above.
2. Behaviour test with `fish -c 'source …; complete -C "mergediff compare ma"'` (fish completes non-interactively), skipped without `fish`: the same cases as bash. The `check` job installs `fish`.

**Acceptance:** `make check` green; CI green with the fish test running.

### Phase 4 — Docs

- **`README.md` (required):** the usage block gains `mergediff completion bash|zsh|fish`; the reserved-words paragraph lists `completion`; a new **"Shell completion"** section after "Git integration" (and in the table of contents, if any) that tells the user how to enable it, per shell:
  - **bash** — current session: `source <(mergediff completion bash)`. Permanently, either a line in `~/.bashrc`: `source <(mergediff completion bash)`, or a file loaded on demand by the `bash-completion` package: `mergediff completion bash > ~/.local/share/bash-completion/completions/mergediff`. macOS: works with `/bin/bash` 3.2; needs `bash-completion@2` from Homebrew for the on-demand form; Windows: Git Bash, the `~/.bashrc` form.
  - **zsh** — `mergediff completion zsh > "${fpath[1]}/_mergediff"` (or a directory of your own added to `fpath` before `compinit` in `~/.zshrc`), then `rm -f ~/.zcompdump; compinit`; or `source <(mergediff completion zsh)` in `~/.zshrc` after `compinit`. Oh My Zsh: `~/.oh-my-zsh/completions/_mergediff`.
  - **fish** (only if Phase 3 is done) — `mergediff completion fish > ~/.config/fish/completions/mergediff.fish` (loaded automatically in new shells).
  - A line that the script must be regenerated after upgrading mergediff (new commands or settings), and that revisions complete only inside a Git working tree.
  - "Git integration": the `git showgui` / `git loggui` / `git comparegui` aliases gain the `: git show ;` / `: git log ;` / `: git diff ;` hint (D2), with a sentence saying it makes `git loggui <Tab>` complete revisions and that existing aliases must be set again; `git resolve` is unchanged. `GIT.md`'s copies of the aliases change the same way.
- `GIT.md`: a short pointer to the README section next to the aliases.
- `CLAUDE.md`: Goal (Feature 12), the CLI block and reserved words, `help` rejecting `--version` (D9), Features.
- `docs/architecture.md`: file map (`completion.go`, `completion/` templates), the reserved words, `cliargs.Flags` and the `flags` variables, how the scripts are generated.
- `docs/release.md`: the CI jobs (if not already done in Phase 1).
- `docs/history.md`: a "Feature 12" entry. This file's status and "As built".

**Acceptance:** `make check` green; README section followed from scratch in bash and zsh (and fish, if Phase 3 is done) works.

## Decisions

- **D1 (self-contained vs Git's helpers):** confirmed 2026-12-08: self-contained scripts with their own ref lister and range splitter. Reusing `__git_complete_revlist` is less code in bash but depends on Git's internal functions, works only when `git-completion.bash` is loaded first, and has no zsh / fish equivalent.
- **D2 (Git aliases):** confirmed 2026-12-08: the README's aliases gain Git's completion hint, a `: git log ;` no-op at the start of the function (`'!f() { : git log ; cd "${GIT_PREFIX:-.}" && mergediff log "$@"; }; f'`; `git show` for `showgui`, `git diff` for `comparegui`), so `git loggui ma<Tab>` completes through Git's own completion with no mergediff script. Checked 2026-12-08 in bash: without the hint `git loggui ma<Tab>` completes nothing; with it `ma` → `main`, `main..fi` → `main..fix/…`. Git's bash completion (and Git's zsh wrapper of it) honours the hint; zsh's own `_git` does not (checked in CI 2026-12-10 with zsh 5.9 on Ubuntu and macOS: it offers file names), and the README says so. Caveat: Git's option completion comes with it, so `git loggui --gr<Tab>` offers `--graph`, which mergediff rejects. Users who already set the aliases must run the `git config` lines again.
- **D3 (resolve paths):** confirmed: `resolve` completes conflicted paths from Git, not every file.
- **D4 (bash 3.2):** confirmed again 2026-12-09: supported (macOS `/bin/bash`), although macOS's default shell has been zsh since 10.15; the constraints are small and the `completion-macos` CI job tests it (D6).
- **D5 (shells):** confirmed: bash and zsh are required; fish is a nice addition (Phase 3, optional). PowerShell, Nushell and Elvish are out of scope (below); `completion pwsh` is a usage error.
- **D6 (CI):** confirmed 2026-12-09: the shells are tested in CI, not only locally (the development machine has neither zsh nor bash 3.2): the `check` job installs zsh (and fish), a new non-required `completion-macos` job runs the completion tests with macOS's `/bin/bash` 3.2 and `/bin/zsh`. The repository is public, so macOS runners cost nothing.
- **D7 (flag data):** confirmed 2026-12-09: `cliargs.Flags()` lists the flag table and stays command-agnostic; which command takes which flag comes from the `flags` values in `internal/command` (`accepts`, next to `rejectFlags`), not from `cliargs`.
- **D8 (first word, settings help):** confirmed 2026-12-09: the first word offers reserved words and file names together; `settings` completes `help` too.
- **D9 (`--help` / `--version` in `flags`):** confirmed 2026-12-09: `flags` gains `help` and `version`, and one helper does what each constructor's switch did, so the data completion reads is the code that decides. Accepted drawback: `mergediff help --version` becomes a usage error (was ignored).
- **D10 (trailing space):** confirmed 2026-12-09, revised 2026-12-10: no `-o nospace`. Its premise, that a partial range such as `main..` must not get a space, was wrong: bash does not split words at `.`, so every candidate is a whole word and readline's own spacing is right (as in Git's completion). Files fall back to readline's own completion (`-o default`); `compopt -o filenames` (guarded) is the only `compopt` use.

## Finishing

1. Before the PR: `git fetch && git rebase origin/main`, `make check`.
2. Push `feature/shell-completion` and open a pull request into `main` as `hadi-susanto` (`gh auth switch -u hadi-susanto` first if needed), with the summary of all phases as its description. Both CI jobs must be green.
3. **Stop.** Do not merge the PR yourself.

## Out of scope

PowerShell (Windows users of `cmd` / PowerShell get no completion; Git Bash works), Nushell, Elvish; installing scripts automatically (`completion install`) or shipping them in the release archives; completing file paths at a revision (`rev:path`) or paths limited to those a commit or range changed; descriptions shown next to revisions (subjects, dates).

## As built

- Phases 1, 2 and 4 done; Phase 3 (fish) not done (optional, on request).
- `cliargs.Flags()` and the `flags` variables as in D7 / D9; `windowFlags`
  is checked against `Select` (`TestFlagsMatchSelect`). `--help` is valid
  with every command, if only to be ignored (`help`), and is not offered
  where it is ignored.
- bash: `complete -o bashdefault -o default` (D10 revised). Where the script
  has nothing to offer (`version`, `-n`, a revision outside a working tree,
  a value no word matches), readline's default file completion applies, as
  with Git's own completion. Ref names with characters outside
  `[A-Za-z0-9._/@+,=-]`, and file names on bash 3.2, are inserted quoted
  (`printf %q`): `x$(cmd)` is a valid branch name and can arrive by
  fetching. `resolve` completes `git diff --name-only --diff-filter=U
  --relative`, so only the conflicts under the current directory.
- zsh: hand-written scan like bash's, with `compadd` (through `_wanted`),
  `_alternative` for the first word and `_files`, rather than `_arguments`,
  so both scripts follow the same rules. Nothing is offered where the
  script has nothing (no file fallback). `compadd` quotes what it inserts.
  The script runs itself when autoloaded from `$fpath` and calls `compdef`
  when sourced (so it must be sourced after `compinit`).
- Tests: bash through `COMP_WORDS` (93 cases, compopt stubbed and disabled);
  zsh through `zsh/zpty` (step 3's pseudo-terminal test held up, so no
  manual check was needed): 35 cases with the script in `$fpath`, two
  sourced. CI: `check` (Ubuntu, bash 5.2, zsh 5.9) and `completion-macos`
  (macOS `/bin/bash` 3.2.57, `/bin/zsh` 5.9), all green.
- Added after review (2026-12-10): a `completion-windows` CI job runs the
  bash tests with Git for Windows' bash (5.3); the script no longer pipes
  through `sort` (Git Bash may find Windows' `sort.exe`).
  `TestCompletionGitAliasBash` reads the README's alias lines and completes
  `git loggui ma`, a range, `git showgui` and `git comparegui` through Git's
  bash completion (Ubuntu, macOS, Windows). A zsh version showed zsh's own
  `_git` ignores the hint (D2), so it was dropped and the README says bash.

package command

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// Log is "mergediff log": a range of the Git history of the repository
// containing the working directory, a commit at a time.
type Log struct {
	spec     string // the range as typed; "" for HEAD
	paths    []string
	limit    int
	settings []cliargs.Setting
}

// logUsage is "mergediff help log" and "mergediff log --help".
var logUsage = `Usage:
  mergediff log [RANGE] [-n N] [-- PATH...]

Opens the history of the Git repository containing the current directory: the
commits on the left, the selected commit's message and files on the right.
Opening a file shows it before and after that commit in a read-only diff;
double-clicking a commit (or Ctrl+Enter) opens it in a show window of its own.
Nothing is written to the repository.

Arguments:
  RANGE             what to list (default: HEAD's history):
                      REF     a branch, tag or commit and its history
                      A..B    commits reachable from B and not from A
                      A...B   commits reachable from A or B, not from both
                    an empty side of .. or ... is HEAD
  -- PATH...        only the commits that change these paths (and only those
                    files in each commit), relative to the current directory

Options:
  -n, --max-count N at most N commits
  -o, --auto-apply  not valid: log only reads the repository
  -h, --help        show this help
  -v, --version     print the version

Git's other log options (--author, --since, --grep, --all, --graph,
--first-parent, --follow, a list of revisions or ^REV) are not supported; the
window's filter searches the commits it has loaded.

` + settingsFlagsUsage() + `
Examples:
  mergediff log
  mergediff log -n 50 -- src/
  mergediff log main..feature/checkout

Exit codes:
  0  the window was closed, or no commits to show (nothing opens)
  2  usage error, not in a Git working tree, a repository with no commits yet,
     unknown revision, a path outside the repository, git missing or older
     than 2.11
`

func logUsagef(format string, args ...any) *UsageError {
	return &UsageError{Msg: fmt.Sprintf(format, args...), Usage: logUsage}
}

// newLog checks "mergediff log [RANGE] [-n N] [-- PATH...]"; args are the
// positionals after "log". Without "--" the only argument is the range.
// --help shows the log usage and --version the version.
func newLog(opt cliargs.Option, args []string) (Command, error) {
	switch {
	case opt.Help():
		return Help{text: logUsage}, nil
	case opt.Version():
		return Version{}, nil
	case opt.HasOutput():
		return nil, logUsagef("-o is not valid with log: it only reads the repository")
	case opt.AutoApply():
		return nil, logUsagef("--auto-apply is not valid with log")
	}
	// DashDash is an index into the positionals, which started with "log".
	ranges, paths := args, []string(nil)
	if dd := opt.DashDash(); dd >= 0 {
		ranges, paths = args[:dd-1], args[dd-1:]
	}
	if len(ranges) > 1 {
		return nil, logUsagef("log takes one range, got %d (A..B or A...B; put PATHs after --)", len(ranges))
	}
	l := Log{paths: paths, limit: opt.MaxCount(), settings: opt.Settings()}
	if len(ranges) == 1 {
		if strings.HasPrefix(ranges[0], "^") {
			return nil, logUsagef("^REV is not supported: use A..B")
		}
		l.spec = ranges[0]
	}
	return l, nil
}

// Run opens the window on the range; with no commits in it, it says so and
// exits 0 without a window.
func (l Log) Run(env Env) (int, error) {
	cwd, err := env.Getwd()
	if err != nil {
		return ExitError, err
	}
	sess, err := session.StartLog(cwd, l.spec, l.paths, l.limit)
	if errors.Is(err, session.ErrNoCommits) {
		fmt.Fprintf(env.Stdout, "mergediff: %v\n", err)
		return ExitOK, nil
	}
	if err != nil {
		return ExitError, err
	}
	return openWindow(env, sess, l.settings)
}

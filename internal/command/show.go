package command

import (
	"fmt"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// Show is "mergediff show": one Git commit of the repository containing the
// working directory, with the files it changed.
type Show struct {
	rev      string // "" is HEAD
	paths    []string
	settings []cliargs.Setting
}

// showUsage is "mergediff help show" and "mergediff show --help".
var showUsage = `Usage:
  mergediff show [REV] [-- PATH...]

Opens one commit of the Git repository containing the current directory: its
message and the files it changed (renames included), each opening in a
read-only diff of the file before and after the commit. Nothing is written to
the repository. A merge commit compares with its first parent; a picker in
the window switches to another parent. A root commit lists all its files as
added.

Arguments:
  REV               a commit: a hash, branch, tag, HEAD~2, origin/main ...
                    (default HEAD); a range such as A..B is not valid
  -- PATH...        only the files under these paths, relative to the current
                    directory

Options:
  -o                not valid: show only reads the repository
      --auto-apply  not valid for the same reason
  -h, --help        show this help
  -v, --version     print the version

` + settingsFlagsUsage() + `
Examples:
  mergediff show
  mergediff show v1.2 -- src/
  mergediff show HEAD~3

Exit codes:
  0  the window was closed
  2  usage error, not in a Git working tree, unknown revision, a path outside
     the repository, git missing or older than 2.11
`

func showUsagef(format string, args ...any) *UsageError {
	return &UsageError{Msg: fmt.Sprintf(format, args...), Usage: showUsage}
}

// newShow checks "mergediff show [REV] [-- PATH...]"; args are the
// positionals after "show". Without "--" the only argument is a revision;
// PATHs come after it. --help shows the show usage and --version the
// version.
func newShow(opt cliargs.Option, args []string) (Command, error) {
	switch {
	case opt.Help():
		return Help{text: showUsage}, nil
	case opt.Version():
		return Version{}, nil
	case opt.HasOutput():
		return nil, showUsagef("-o is not valid with show: it only reads the repository")
	case opt.AutoApply():
		return nil, showUsagef("--auto-apply is not valid with show")
	case opt.MaxCount() > 0:
		return nil, showUsagef(errMaxCount)
	}
	// DashDash is an index into the positionals, which started with "show".
	revs, paths := args, []string(nil)
	if dd := opt.DashDash(); dd >= 0 {
		revs, paths = args[:dd-1], args[dd-1:]
	}
	if len(revs) > 1 {
		return nil, showUsagef("show takes one revision, got %d (put PATHs after --)", len(revs))
	}
	s := Show{paths: paths, settings: opt.Settings()}
	if len(revs) == 1 {
		if strings.Contains(revs[0], "..") {
			return nil, showUsagef("show takes one revision, not the range %q (use: mergediff log %s)", revs[0], revs[0])
		}
		s.rev = revs[0]
	}
	return s, nil
}

// Run opens the window for the commit.
func (s Show) Run(env Env) (int, error) {
	cwd, err := env.Getwd()
	if err != nil {
		return ExitError, err
	}
	sess, err := session.StartShow(cwd, s.rev, s.paths)
	if err != nil {
		return ExitError, err
	}
	return openWindow(env, sess, s.settings)
}

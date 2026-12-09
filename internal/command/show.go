package command

import (
	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session/history"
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
  REV          a commit: a hash, branch, tag, HEAD~2, origin/main ... (default
               HEAD); a range such as A..B is not valid (use mergediff log)
  -- PATH...   only the files under these paths, relative to the current
               directory

` + windowSettingsNote() + `
Examples:
  mergediff show
  mergediff show v1.2 -- src/
  mergediff show HEAD~3

Exit codes:
  0  the window was closed
  2  usage error, not in a Git working tree, unknown revision, a path outside
     the repository, git missing or older than 2.11
`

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
	}
	if err := rejectFlags(opt, flags{cmd: "show", usage: showUsage, outputWhy: readOnly, settings: true}); err != nil {
		return nil, err
	}
	revs, paths := splitPaths(opt, args)
	if len(revs) > 1 {
		return nil, usageFor(showUsage, "show takes one revision, got %d (put PATHs after --)", len(revs))
	}
	s := Show{paths: paths, settings: opt.Settings()}
	if len(revs) == 1 {
		if msg := revProblem("show", revs[0]); msg != "" {
			return nil, usageFor(showUsage, "%s", msg)
		}
		if _, _, _, isRange := githistory.SplitRange(revs[0]); isRange {
			return nil, usageFor(showUsage, "show takes one revision, not the range %q (use: mergediff log %s)", revs[0], revs[0])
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
	sess, err := history.StartShow(cwd, s.rev, s.paths)
	if err != nil {
		return ExitError, err
	}
	return openWindow(env, sess, s.settings)
}

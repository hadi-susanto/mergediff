package command

import (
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

// newShow checks "mergediff show [REV] [-- PATH...]"; args are the
// positionals after "show". Without "--" the only argument is a revision;
// PATHs come after it. --help shows the general usage and --version the
// version, as for resolve.
func newShow(opt cliargs.Option, args []string) (Command, error) {
	switch {
	case opt.Help():
		return Help{}, nil
	case opt.Version():
		return Version{}, nil
	case opt.HasOutput():
		return nil, usagef("-o is not valid with show: it only reads the repository")
	case opt.AutoApply():
		return nil, usagef("--auto-apply is not valid with show")
	}
	// DashDash is an index into the positionals, which started with "show".
	revs, paths := args, []string(nil)
	if dd := opt.DashDash(); dd >= 0 {
		revs, paths = args[:dd-1], args[dd-1:]
	}
	if len(revs) > 1 {
		return nil, usagef("show takes one revision, got %d (put PATHs after --)", len(revs))
	}
	s := Show{paths: paths, settings: opt.Settings()}
	if len(revs) == 1 {
		if strings.Contains(revs[0], "..") {
			return nil, usagef("show takes one revision, not the range %q", revs[0])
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

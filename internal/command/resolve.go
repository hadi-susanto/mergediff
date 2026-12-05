package command

import (
	"errors"
	"fmt"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// Resolve is "mergediff resolve": the Conflicts window for the Git working
// tree containing the working directory.
type Resolve struct {
	paths     []string
	autoApply bool
	settings  []cliargs.Setting
}

// resolveUsage is "mergediff help resolve" and "mergediff resolve --help".
var resolveUsage = `Usage:
  mergediff resolve [--auto-apply] [--] [PATH...]

Lists the merge conflicts of the Git working tree containing the current
directory in one window, and opens each file in a 3-way merge window. Files
that cannot be merged line by line (binary, symlink, submodule, not UTF-8)
are accepted whole from one side. With no conflicts, it prints
"mergediff: no conflicts to resolve" and opens no window.

Arguments:
  PATH...           only the conflicts under these paths, relative to the current
                    directory (put -- before a path that starts with "-")

Options:
      --auto-apply  apply all non-conflicting changes when a merge window opens
  -o                not valid: each file is written where it is
  -h, --help        show this help
  -v, --version     print the version

` + settingsFlagsUsage() + `
Examples:
  mergediff resolve
  mergediff resolve src/ docs/README.md
  mergediff resolve --auto-apply -- -odd-name.txt

Exit codes:
  0  no conflicts left within PATH... when the window closes, or none at start
  1  closed with conflicts left
  2  usage or I/O error, not in a Git working tree, git missing or older than 2.11
`

func resolveUsagef(format string, args ...any) *UsageError {
	return &UsageError{Msg: fmt.Sprintf(format, args...), Usage: resolveUsage}
}

// newResolve checks "mergediff resolve ..."; args are the positionals
// after "resolve" (PATH limits). --help shows the resolve usage and
// --version the version.
func newResolve(opt cliargs.Option, args []string) (Command, error) {
	switch {
	case opt.Help():
		return Help{text: resolveUsage}, nil
	case opt.Version():
		return Version{}, nil
	case opt.HasOutput():
		return nil, resolveUsagef("-o is not valid with resolve: each file is written where it is")
	case opt.MaxCount() > 0:
		return nil, resolveUsagef(errMaxCount)
	}
	return Resolve{paths: args, autoApply: opt.AutoApply(), settings: opt.Settings()}, nil
}

// Run lists the conflicts and opens the window; with none, it says so and
// exits 0 without a window.
func (r Resolve) Run(env Env) (int, error) {
	cwd, err := env.Getwd()
	if err != nil {
		return ExitError, err
	}
	sess, err := session.StartResolve(cwd, r.paths, r.autoApply)
	if errors.Is(err, session.ErrNoConflicts) {
		fmt.Fprintf(env.Stdout, "mergediff: %v\n", err)
		return ExitOK, nil
	}
	if err != nil {
		return ExitError, err
	}
	return openWindow(env, sess, r.settings)
}

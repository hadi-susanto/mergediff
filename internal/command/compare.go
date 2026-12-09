package command

import (
	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session/history"
)

// Compare is "mergediff compare": the files that differ between two Git
// revisions of the repository containing the working directory.
type Compare struct {
	a, b     string // as typed; "" is HEAD
	threeDot bool   // A...B: the merge base against B
	paths    []string
	settings []cliargs.Setting
}

// compareUsage is "mergediff help compare" and "mergediff compare --help".
var compareUsage = `Usage:
  mergediff compare A [B] [-- PATH...]
  mergediff compare A..B | A...B [-- PATH...]

Opens the files that differ between two revisions of the Git repository
containing the current directory, each opening in a read-only diff of the
file at A against B. The header counts the commits each side has that the
other has not; clicking a count opens them in a log window. Nothing is
written to the repository.

Arguments:
  A B          two commits: hashes, branches, tags, HEAD~2, origin/main ...;
               A is the old (left) side; without B, A is compared with HEAD
  A..B         the same as A B; an empty side of .. or ... is HEAD
  A...B        the merge base of A and B against B: what B changed since it
               left A (as git diff A...B)
  -- PATH...   only the files under these paths, relative to the current
               directory

` + windowSettingsNote() + `
Examples:
  mergediff compare main feature/checkout
  mergediff compare main...feature/checkout -- src/
  mergediff compare v1.2

Exit codes:
  0  the window was closed
  2  usage error, not in a Git working tree, unknown revision, no common
     ancestor (A...B), a repository with no commits yet, a path outside the
     repository, git missing or older than 2.11
`

// newCompare checks "mergediff compare A [B] [-- PATH...]" and "compare
// A..B | A...B [-- PATH...]"; args are the positionals after "compare".
// --help shows the compare usage and --version the version.
func newCompare(opt cliargs.Option, args []string) (Command, error) {
	switch {
	case opt.Help():
		return Help{text: compareUsage}, nil
	case opt.Version():
		return Version{}, nil
	}
	if err := rejectFlags(opt, flags{cmd: "compare", usage: compareUsage, outputWhy: readOnly, settings: true}); err != nil {
		return nil, err
	}
	revs, paths := splitPaths(opt, args)
	c := Compare{paths: paths, settings: opt.Settings()}
	switch len(revs) {
	case 0:
		return nil, usageFor(compareUsage, "compare needs a revision: A [B], A..B or A...B")
	case 1, 2:
	default:
		return nil, usageFor(compareUsage, "compare takes two revisions at most, got %d (put PATHs after --)", len(revs))
	}
	for _, r := range revs {
		if msg := revProblem("compare", r); msg != "" {
			return nil, usageFor(compareUsage, "%s", msg)
		}
	}
	a, b, three, isRange := githistory.SplitRange(revs[0])
	switch {
	case isRange && len(revs) == 2:
		return nil, usageFor(compareUsage, "compare takes A..B or A B, not both (put PATHs after --)")
	case isRange:
		c.a, c.b, c.threeDot = a, b, three
	case len(revs) == 2:
		if _, _, _, r := githistory.SplitRange(revs[1]); r {
			return nil, usageFor(compareUsage, "compare takes A..B or A B, not both (put PATHs after --)")
		}
		c.a, c.b = revs[0], revs[1]
	default:
		c.a = revs[0] // against HEAD
	}
	return c, nil
}

// Run opens the window comparing the two revisions.
func (c Compare) Run(env Env) (int, error) {
	cwd, err := env.Getwd()
	if err != nil {
		return ExitError, err
	}
	sess, err := history.StartRevCompare(cwd, c.a, c.b, c.threeDot, c.paths)
	if err != nil {
		return ExitError, err
	}
	return openWindow(env, sess, c.settings)
}

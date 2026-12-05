// Package gitconflict reads and resolves the merge conflicts of a Git
// working tree, the way the JetBrains IDEs' Conflicts dialog does: it lists
// the unmerged paths from the index, reads each side's content from the
// index stages and marks files resolved with checkout / add / rm.
//
// Git always runs through exec (never a shell) as
//
//	git -C <toplevel> -c core.quotepath=off --literal-pathspecs ...
//
// with LC_ALL=C, paths after "--" and -z output where Git offers it. The
// only commands that change anything are "checkout --ours|--theirs",
// "add" and "rm", plus writing a merged file; nothing here changes history.
package gitconflict

import "github.com/hadi-susanto/mergediff/internal/gitexec"

// The shared runner, errors and version live in internal/gitexec; the names
// stay here so this package's callers and tests keep working.
var (
	// ErrNoGit is returned when the git executable cannot be found.
	ErrNoGit = gitexec.ErrNoGit
	// ErrNotWorkTree is returned for a directory outside a Git working tree
	// (including a bare repository or the .git directory itself).
	ErrNotWorkTree = gitexec.ErrNotWorkTree
	// ErrGitTooOld is returned for Git older than MinVersion.
	ErrGitTooOld = gitexec.ErrGitTooOld
	// ErrOutsideRepo is returned for a PATH argument outside the working tree.
	ErrOutsideRepo = gitexec.ErrOutsideRepo
)

// MinVersion is the oldest Git this package works with (gitexec.MinVersion).
var MinVersion = gitexec.MinVersion

type (
	// Error is a git command that failed. Stderr holds what Git printed.
	Error = gitexec.Error
	// Version is a Git version: major, minor, patch.
	Version = gitexec.Version
)

var (
	parseVersion = gitexec.ParseVersion
	splitNUL     = gitexec.SplitNUL
)

// firstLine returns the first line of out without its line ending.
func firstLine(out []byte) string { return gitexec.FirstLine(out) }

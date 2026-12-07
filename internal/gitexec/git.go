// Package gitexec runs the git executable for the packages that read a Git
// repository (gitconflict, githistory): one runner, the errors every caller
// shares, Git's version and the working tree (Repo).
//
// Git always runs through exec (never a shell) as
//
//	git -C <dir> -c core.quotepath=off -c log.showSignature=false \
//	    -c log.follow=false --literal-pathspecs ...
//
// with LC_ALL=C, paths after "--" and -z output where Git offers it. The
// pinned settings are those of the user's config that would change the
// output callers parse: log.showSignature prints a signature line before
// each commit, and log.follow makes git log (but not rev-list --count)
// follow a single path through renames.
package gitexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

var (
	// ErrNoGit is returned when the git executable cannot be found.
	ErrNoGit = errors.New("git not found")
	// ErrNotWorkTree is returned for a directory outside a Git working tree
	// (including a bare repository or the .git directory itself).
	ErrNotWorkTree = errors.New("not inside a Git working tree")
	// ErrGitTooOld is returned for Git older than MinVersion.
	ErrGitTooOld = errors.New("git is too old")
	// ErrOutsideRepo is returned for a PATH argument outside the working tree.
	ErrOutsideRepo = errors.New("outside the repository")
	// ErrUnknownRevision is returned for a revision Git cannot resolve to a
	// commit.
	ErrUnknownRevision = errors.New("unknown revision")
)

// MinVersion is the oldest Git this package works with: "cat-file
// --filters" appeared in Git 2.11.
var MinVersion = Version{2, 11, 0}

// Error is a git command that failed. Stderr holds what Git printed.
type Error struct {
	Args   []string // arguments after the fixed options, e.g. ["ls-files", ...]
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	name := "git"
	if len(e.Args) > 0 {
		name += " " + e.Args[0]
	}
	if msg := strings.TrimSpace(e.Stderr); msg != "" {
		return name + ": " + msg
	}
	return name + ": " + e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

// Env is the environment git runs with: the caller's, with messages in the
// C locale so nothing depends on the user's language.
func Env() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "LC_ALL=") {
			env = append(env, kv)
		}
	}
	return append(env, "LC_ALL=C")
}

// fixedOptions come before every command's own arguments (see the package
// doc).
var fixedOptions = []string{
	"-c", "core.quotepath=off",
	"-c", "log.showSignature=false",
	"-c", "log.follow=false",
	"--literal-pathspecs",
}

// waitDelay is how long Run waits for git's output pipes to close after
// ctx ends and git is killed (a child git started may keep them open).
const waitDelay = 2 * time.Second

// Run runs the git executable at exe in dir (as -C dir) with args and
// returns its standard output. stdin may be nil. When ctx ends, git is
// killed and the error wraps ctx.Err().
func Run(ctx context.Context, exe, dir string, stdin io.Reader, args ...string) ([]byte, error) {
	full := make([]string, 0, len(args)+len(fixedOptions)+2)
	if dir != "" {
		full = append(full, "-C", dir)
	}
	full = append(full, fixedOptions...)
	full = append(full, args...)
	cmd := exec.CommandContext(ctx, exe, full...)
	cmd.WaitDelay = waitDelay
	cmd.Env = Env()
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if cerr := ctx.Err(); cerr != nil {
			err = cerr // killed: say why, not "signal: killed"
		}
		return stdout.Bytes(), &Error{Args: args, Stderr: stderr.String(), Err: err}
	}
	return stdout.Bytes(), nil
}

// SplitNUL splits -z output into its records, dropping the empty record
// after the final NUL.
func SplitNUL(out []byte) []string {
	if len(out) == 0 {
		return nil
	}
	s := strings.TrimSuffix(string(out), "\x00")
	return strings.Split(s, "\x00")
}

// FirstLine returns the first line of out without its line ending.
func FirstLine(out []byte) string {
	s := string(out)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, "\r")
}

// Version is a Git version: major, minor, patch.
type Version [3]int

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

// Less reports whether v is older than w.
func (v Version) Less(w Version) bool {
	for i := range v {
		if v[i] != w[i] {
			return v[i] < w[i]
		}
	}
	return false
}

// ParseVersion reads "git version 2.43.0", "git version 2.39.3 (Apple
// Git-145)" or "git version 2.45.1.windows.1". A missing patch is 0.
func ParseVersion(out string) (Version, error) {
	var v Version
	rest, ok := strings.CutPrefix(strings.TrimSpace(out), "git version ")
	if !ok {
		return v, fmt.Errorf("unrecognised git version output %q", out)
	}
	fields := strings.SplitN(strings.Fields(rest + " ")[0], ".", 4)
	for i := 0; i < 3 && i < len(fields); i++ {
		n := 0
		digits := 0
		for _, c := range fields[i] {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
			digits++
		}
		if digits == 0 {
			if i < 2 {
				return v, fmt.Errorf("unrecognised git version output %q", out)
			}
			break
		}
		v[i] = n
	}
	if len(fields) < 2 {
		return v, fmt.Errorf("unrecognised git version output %q", out)
	}
	return v, nil
}

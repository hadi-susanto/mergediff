// Package githistory reads a Git repository's history for the read-only
// history windows (mergediff show): resolving a revision to a commit, a
// commit's header and message, the files two trees differ in, and a file's
// content at a revision.
//
// It runs only read commands (rev-parse, log, diff-tree, cat-file,
// hash-object on stdin) through internal/gitexec, so it never changes the
// repository, the index or the working tree.
package githistory

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

// ErrTooLarge is returned by Content for a file over textio.MaxOpenSize.
var ErrTooLarge = errors.New("larger than 5 MB")

// RefKind says what a Ref names.
type RefKind string

// The kinds of refs a commit can carry.
const (
	RefHead   RefKind = "head"   // HEAD, or the branch HEAD points at ("HEAD -> main")
	RefBranch RefKind = "branch" // refs/heads/*
	RefRemote RefKind = "remote" // refs/remotes/*
	RefTag    RefKind = "tag"    // refs/tags/*
	RefOther  RefKind = "other"  // anything else (stash, notes, pull requests); Name is the full ref
)

// Ref is a ref pointing at a commit, as git log decorates it.
type Ref struct {
	Name string  `json:"name"` // short name: "main", "origin/main", "v1"
	Kind RefKind `json:"kind"`
}

// Commit is a commit's header.
type Commit struct {
	Hash    string   // full hash
	Short   string   // Git's abbreviation (core.abbrev, longer where ambiguous)
	Parents []string // full hashes
	// ParentShorts are the parents' abbreviations, in the order of Parents.
	ParentShorts []string
	Author       string    // author name
	Email        string    // author email
	Date         time.Time // author date, with its own offset
	Refs         []Ref
	Subject      string
}

// IsMerge reports whether the commit has more than one parent.
func (c Commit) IsMerge() bool { return len(c.Parents) > 1 }

// Repo is a Git working tree opened for reading history.
type Repo struct {
	*gitexec.Repo
}

// Open finds the Git working tree that contains dir. It fails with
// gitexec.ErrNoGit, ErrGitTooOld or ErrNotWorkTree (check with errors.Is).
func Open(dir string) (*Repo, error) {
	r, err := gitexec.Open(dir)
	if err != nil {
		return nil, err
	}
	return &Repo{r}, nil
}

// commitFormat is the git log format Resolve parses: fields separated by
// the unit separator.
const commitFormat = "%H%x1f%h%x1f%P%x1f%p%x1f%an%x1f%ae%x1f%aI%x1f%D%x1f%s"

// Resolve returns the commit rev names (a hash, branch, tag, HEAD~3, ...).
// A name Git cannot resolve to a commit, a tree or a blob included, fails
// with gitexec.ErrUnknownRevision.
func (r *Repo) Resolve(rev string) (Commit, error) {
	// A leading "-" would be read as an option, and no revision starts with one.
	if rev == "" || strings.HasPrefix(rev, "-") {
		return Commit{}, fmt.Errorf("%q: %w", rev, gitexec.ErrUnknownRevision)
	}
	out, err := r.Git("rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if err != nil {
		// Open found a working tree, so this is a name that is not a commit
		// (--quiet: exit 1; a tree or blob: Git says so on stderr).
		return Commit{}, fmt.Errorf("%s: %w", rev, gitexec.ErrUnknownRevision)
	}
	hash := gitexec.FirstLine(out)
	out, err = r.Git("log", "-1", "--decorate=full", "--format="+commitFormat, hash, "--")
	if err != nil {
		return Commit{}, err
	}
	return parseCommit(gitexec.FirstLine(out))
}

// parseCommit reads one commitFormat line.
func parseCommit(line string) (Commit, error) {
	f := strings.Split(line, "\x1f")
	if len(f) != 9 {
		return Commit{}, fmt.Errorf("git log: unexpected commit record %q", line)
	}
	date, err := time.Parse(time.RFC3339, f[6])
	if err != nil {
		return Commit{}, fmt.Errorf("git log: author date %q: %w", f[6], err)
	}
	c := Commit{
		Hash:         f[0],
		Short:        f[1],
		Parents:      strings.Fields(f[2]),
		ParentShorts: strings.Fields(f[3]),
		Author:       f[4],
		Email:        f[5],
		Date:         date,
		Refs:         parseRefs(f[7]),
		Subject:      f[8],
	}
	if len(c.ParentShorts) != len(c.Parents) {
		return Commit{}, fmt.Errorf("git log: unexpected commit record %q", line)
	}
	return c, nil
}

// Message returns the full commit message of hash (subject and body), without
// trailing blank lines.
func (r *Repo) Message(hash string) (string, error) {
	out, err := r.Git("log", "-1", "--format=%B", hash, "--")
	if err != nil {
		return "", err
	}
	return strings.TrimRight(string(out), "\r\n \t"), nil
}

// parseRefs reads %D with --decorate=full: "HEAD -> refs/heads/main,
// refs/remotes/origin/main, tag: refs/tags/v1".
func parseRefs(s string) []Ref {
	var refs []Ref
	for _, part := range strings.Split(s, ", ") {
		part = strings.TrimSpace(part)
		switch {
		case part == "":
		case part == "HEAD":
			refs = append(refs, Ref{Name: "HEAD", Kind: RefHead})
		case strings.HasPrefix(part, "HEAD -> "):
			refs = append(refs, Ref{Name: shortRef(strings.TrimPrefix(part, "HEAD -> ")), Kind: RefHead})
		case strings.HasPrefix(part, "tag: "):
			refs = append(refs, Ref{Name: shortRef(strings.TrimPrefix(part, "tag: ")), Kind: RefTag})
		case strings.HasPrefix(part, "refs/heads/"):
			refs = append(refs, Ref{Name: shortRef(part), Kind: RefBranch})
		case strings.HasPrefix(part, "refs/remotes/"):
			refs = append(refs, Ref{Name: shortRef(part), Kind: RefRemote})
		default:
			refs = append(refs, Ref{Name: part, Kind: RefOther})
		}
	}
	return refs
}

// shortRef drops the refs/heads/, refs/remotes/ or refs/tags/ prefix.
func shortRef(full string) string {
	for _, p := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
		if s, ok := strings.CutPrefix(full, p); ok {
			return s
		}
	}
	return full
}

// Content returns the content of the file at path (relative to the top
// level) in the commit or tree rev, as a checkout would write it:
// "cat-file --filters" applies the same smudge and line-ending conversion,
// without touching the working tree. A file over textio.MaxOpenSize fails
// with ErrTooLarge before it is read.
func (r *Repo) Content(rev, path string) ([]byte, error) {
	obj := rev + ":" + path
	out, err := r.Git("cat-file", "-s", obj)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", obj, err)
	}
	size, err := strconv.ParseInt(gitexec.FirstLine(out), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("git cat-file -s %s: unexpected output %q", obj, out)
	}
	if size > textio.MaxOpenSize {
		return nil, fmt.Errorf("%s is %w", obj, ErrTooLarge)
	}
	data, err := r.Git("cat-file", "--filters", obj)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", obj, err)
	}
	return data, nil
}

// Sizes returns the size in bytes of each object (a "<rev>:<path>" name), -1
// for one that does not exist or whose name cannot be passed on a line, with
// one "cat-file --batch-check".
func (r *Repo) Sizes(objs []string) ([]int64, error) {
	sizes := make([]int64, len(objs))
	if len(objs) == 0 {
		return sizes, nil
	}
	var in strings.Builder
	for i, o := range objs {
		if strings.ContainsAny(o, "\n\r") {
			objs[i] = "" // keeps the line count: an empty name is "missing"
		}
		in.WriteString(objs[i])
		in.WriteByte('\n')
	}
	out, err := r.GitIn(strings.NewReader(in.String()), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(objs) {
		return nil, fmt.Errorf("git cat-file --batch-check: %d answers for %d objects", len(lines), len(objs))
	}
	for i, l := range lines {
		n, err := strconv.ParseInt(strings.TrimSpace(l), 10, 64)
		if err != nil {
			n = -1 // "<name> missing"
		}
		sizes[i] = n
	}
	return sizes, nil
}

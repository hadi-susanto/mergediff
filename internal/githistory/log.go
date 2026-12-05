package githistory

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
)

// ErrNoCommitsYet is returned by ParseRange for a repository whose HEAD has
// no commit yet (a new repository, or an unborn branch).
var ErrNoCommitsYet = errors.New("the repository has no commits yet")

// Range is a set of commits as git log takes it: the commits reachable from
// Tips and not from Exclude.
type Range struct {
	Spec    string   // as typed: "", "REF", "A..B" or "A...B"
	Tips    []string // full hashes
	Exclude []string // full hashes
}

// ParseRange resolves spec: "" (HEAD's history), a revision, "A..B"
// (reachable from B, not from A) or "A...B" (reachable from A or B, not
// both: what their merge bases reach is excluded). An empty side of ".."
// or "..." is HEAD, as in Git. A name that is not a commit fails with
// gitexec.ErrUnknownRevision, naming it; HEAD without a commit fails with
// ErrNoCommitsYet.
func (r *Repo) ParseRange(spec string) (Range, error) {
	rg := Range{Spec: spec}
	a, b, three, isRange := SplitRange(spec)
	if !isRange {
		name := spec
		if name == "" {
			name = "HEAD"
		}
		tip, err := r.tip(name)
		if err != nil {
			return Range{}, err
		}
		rg.Tips = []string{tip}
		return rg, nil
	}
	left, err := r.tip(a)
	if err != nil {
		return Range{}, err
	}
	right, err := r.tip(b)
	if err != nil {
		return Range{}, err
	}
	if !three {
		rg.Tips, rg.Exclude = []string{right}, []string{left}
		return rg, nil
	}
	rg.Tips = []string{left, right}
	// No merge base (unrelated histories): exit 1, nothing to exclude.
	out, err := r.Git("merge-base", "--all", left, right)
	if err == nil {
		rg.Exclude = strings.Fields(string(out))
	}
	return rg, nil
}

// SplitRange splits "A..B" or "A...B" into its sides (an empty side is
// HEAD); isRange is false for anything else. Git forbids ".." in ref names,
// so the split is unambiguous.
func SplitRange(spec string) (a, b string, threeDot, isRange bool) {
	if l, r, ok := strings.Cut(spec, "..."); ok {
		a, b, threeDot, isRange = l, r, true, true
	} else if l, r, ok := strings.Cut(spec, ".."); ok {
		a, b, isRange = l, r, true
	} else {
		return "", "", false, false
	}
	if a == "" {
		a = "HEAD"
	}
	if b == "" {
		b = "HEAD"
	}
	return a, b, threeDot, true
}

// tip resolves one side of a range to a full commit hash.
func (r *Repo) tip(name string) (string, error) {
	c, err := r.Resolve(name)
	if err == nil {
		return c.Hash, nil
	}
	if name == "HEAD" && errors.Is(err, gitexec.ErrUnknownRevision) {
		// An unborn branch: HEAD names a branch that has no commit.
		if _, serr := r.Git("symbolic-ref", "-q", "HEAD"); serr == nil {
			return "", ErrNoCommitsYet
		}
	}
	return "", err
}

// revArgs are rg's tips and exclusions as git log and rev-list take them.
func (rg Range) revArgs() []string {
	args := append([]string(nil), rg.Tips...)
	for _, x := range rg.Exclude {
		args = append(args, "^"+x)
	}
	return args
}

// Commits returns at most n commits of rg after skipping the first skip, in
// git log's order (newest first), limited to commits that touch specs
// (paths relative to the top level) when there are any. The subject is the
// only part of the message read (Message reads the rest).
func (r *Repo) Commits(rg Range, specs []string, skip, n int) ([]Commit, error) {
	if n <= 0 {
		return []Commit{}, nil
	}
	args := []string{"log", "-z", "--decorate=full", "--format=" + commitFormat,
		"--skip=" + strconv.Itoa(skip), "--max-count=" + strconv.Itoa(n)}
	args = append(append(append(args, rg.revArgs()...), "--"), specs...)
	out, err := r.Git(args...)
	if err != nil {
		return nil, err
	}
	commits := []Commit{}
	for _, rec := range gitexec.SplitNUL(out) {
		c, err := parseCommit(strings.TrimPrefix(rec, "\n"))
		if err != nil {
			return nil, err
		}
		commits = append(commits, c)
	}
	return commits, nil
}

// Count returns the number of commits in rg (touching specs, when given).
func (r *Repo) Count(rg Range, specs []string) (int, error) {
	args := append(append(append([]string{"rev-list", "--count"}, rg.revArgs()...), "--"), specs...)
	out, err := r.Git(args...)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(gitexec.FirstLine(out))
	if err != nil {
		return 0, fmt.Errorf("git rev-list --count: unexpected output %q", out)
	}
	return n, nil
}

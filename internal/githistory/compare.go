package githistory

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
)

// ErrNoMergeBase: "A...B" of two revisions with unrelated histories.
var ErrNoMergeBase = errors.New("no common ancestor")

// Compared is two revisions resolved for a comparison: Left (old) against
// Right (new).
type Compared struct {
	Left, Right         Commit
	LeftName, RightName string // as typed ("HEAD" for an omitted side)
	// A is the left side as typed: Left itself, except for "A...B", where
	// Left is the merge base.
	A Commit
	// Base is the merge base used for "A...B" (then Left), nil otherwise.
	Base *Commit
	// MultipleBases: A and B have more than one merge base (a criss-cross
	// merge); Base is the first one Git gives, the one git diff A...B uses.
	MultipleBases bool
}

// ParseCompare resolves a and b ("" is HEAD) for a comparison of a against
// b; with threeDot the left side is their merge base, as git diff A...B. It
// fails with gitexec.ErrUnknownRevision naming a side that is not a commit,
// ErrNoCommitsYet for an unborn HEAD and ErrNoMergeBase.
func (r *Repo) ParseCompare(a, b string, threeDot bool) (Compared, error) {
	if a == "" {
		a = "HEAD"
	}
	if b == "" {
		b = "HEAD"
	}
	c := Compared{LeftName: a, RightName: b}
	var err error
	if c.A, err = r.side(a); err != nil {
		return Compared{}, err
	}
	if c.Right, err = r.side(b); err != nil {
		return Compared{}, err
	}
	c.Left = c.A
	if !threeDot {
		return c, nil
	}
	bases, err := r.mergeBases(c.A.Hash, c.Right.Hash)
	if err != nil {
		return Compared{}, err
	}
	if len(bases) == 0 {
		return Compared{}, fmt.Errorf("%s and %s have %w", a, b, ErrNoMergeBase)
	}
	base, err := r.Resolve(bases[0])
	if err != nil {
		return Compared{}, err
	}
	c.Left, c.Base, c.MultipleBases = base, &base, len(bases) > 1
	return c, nil
}

// mergeBases returns every merge base of the commits a and b (full
// hashes), Git's choice first; none for unrelated histories. Git says
// "none" by exiting 1 with no output; it also exits 1 when it cannot read
// an object, but then says so on stderr, and that is an error.
func (r *Repo) mergeBases(a, b string) ([]string, error) {
	out, err := r.Git("merge-base", "--all", a, b)
	if err == nil {
		return strings.Fields(string(out)), nil
	}
	var gerr *gitexec.Error
	var exit *exec.ExitError
	if errors.As(err, &gerr) && strings.TrimSpace(gerr.Stderr) == "" && len(out) == 0 &&
		errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil, nil
	}
	return nil, fmt.Errorf("merge base of %s and %s: %w", a, b, err)
}

// side resolves one side of a comparison or range, telling an unborn HEAD
// (ErrNoCommitsYet) from an unknown name.
func (r *Repo) side(name string) (Commit, error) {
	c, err := r.Resolve(name)
	if err == nil {
		return c, nil
	}
	if name == "HEAD" && errors.Is(err, gitexec.ErrUnknownRevision) {
		// An unborn branch: HEAD names a branch that has no commit.
		if _, serr := r.Git("symbolic-ref", "-q", "HEAD"); serr == nil {
			return Commit{}, ErrNoCommitsYet
		}
	}
	return Commit{}, err
}

// Ahead counts the commits in B (Right) and not in A (as typed, not the merge
// base), and the other way round, touching specs when there are any: what
// the logs A..B and B..A list.
func (r *Repo) Ahead(ctx context.Context, c Compared, specs []string) (ahead, behind int, err error) {
	count := func(in, notIn string) (int, error) {
		return r.Count(ctx, Range{Tips: []string{in}, Exclude: []string{notIn}}, specs)
	}
	if ahead, err = count(c.Right.Hash, c.A.Hash); err != nil {
		return 0, 0, err
	}
	if behind, err = count(c.A.Hash, c.Right.Hash); err != nil {
		return 0, 0, err
	}
	return ahead, behind, nil
}

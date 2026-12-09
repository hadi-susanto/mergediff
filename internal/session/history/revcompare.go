package history

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// nameMax is the longest revision name shown whole; longer ones are
// shortened in the middle.
const nameMax = 40

// RevCompareSession is two Git revisions compared (mergediff compare): the
// files that differ between them, and how many commits each has that the
// other has not. F5 (Reload) resolves the names again.
type RevCompareSession struct {
	view     session.View
	repo     *githistory.Repo
	a, b     string // as typed ("HEAD" for an omitted side)
	threeDot bool
	specs    []string // PATH limits, relative to the top level; nil for all

	mu     sync.Mutex
	c      githistory.Compared
	raw    []githistory.Change
	files  []FileChange
	counts *pending[RevCounts] // counted in the background; a reload stops it

	// life ends when the window closes (Close), and with it any count.
	life context.Context
	end  context.CancelFunc
}

// countAhead counts both sides in the background (a variable so tests can
// hold a count until it is stopped).
var countAhead = func(ctx context.Context, repo *githistory.Repo, c githistory.Compared, specs []string) (int, int, error) {
	return repo.Ahead(ctx, c, specs)
}

// RevSide is one revision of the comparison, for the header.
type RevSide struct {
	Name    string           `json:"name"`  // as typed; "merge-base" for the base
	Label   string           `json:"label"` // "main (3f2a1b9)", or the short hash for a hash
	Hash    string           `json:"hash"`
	Short   string           `json:"short"`
	Subject string           `json:"subject"`
	Author  string           `json:"author"`
	Email   string           `json:"email"`
	Date    string           `json:"date"` // RFC 3339, in the author's own offset
	Refs    []githistory.Ref `json:"refs"`
}

// RevCounts is how many commits B has that A has not (Ahead) and the other
// way round (Behind), touching the PATHs; Known is false while they are
// counted.
type RevCounts struct {
	Ahead  int  `json:"ahead"`
	Behind int  `json:"behind"`
	Known  bool `json:"known"`
}

// RevCompareInfo is what the compare window's header shows.
type RevCompareInfo struct {
	A RevSide `json:"a"` // the left side as typed
	B RevSide `json:"b"`
	// Base is the merge base the list starts from for "A...B"; nil
	// otherwise (the list starts from A).
	Base          *RevSide  `json:"base"`
	ThreeDot      bool      `json:"threeDot"`
	MultipleBases bool      `json:"multipleBases"`
	Paths         []string  `json:"paths"` // the PATH limits, relative to the top level
	Counts        RevCounts `json:"counts"`
	// AheadRange and BehindRange are the log ranges the counts open.
	AheadRange  string `json:"aheadRange"`
	BehindRange string `json:"behindRange"`
}

// StartRevCompare opens the Git working tree containing dir and compares
// the revision a with b ("" for HEAD; with threeDot, their merge base with
// b), limited to paths (relative to dir). It fails with githistory's and
// gitexec's errors (ErrUnknownRevision, ErrNoMergeBase, ErrNoCommitsYet,
// ErrNotWorkTree, ...).
func StartRevCompare(dir, a, b string, threeDot bool, paths []string) (*RevCompareSession, error) {
	repo, err := githistory.Open(dir)
	if err != nil {
		return nil, err
	}
	specs, err := repo.Pathspecs(paths)
	if err != nil {
		return nil, err
	}
	if a == "" {
		a = "HEAD"
	}
	if b == "" {
		b = "HEAD"
	}
	s := &RevCompareSession{repo: repo, a: a, b: b, threeDot: threeDot, specs: specs}
	s.view = session.View{
		Mode:  session.RevCompare,
		Paths: []string{repo.Top},
		Title: session.Title(session.KindCompare, middleEllipsis(a, nameMax)+" ↔ "+middleEllipsis(b, nameMax), repo.Name()),
	}
	s.life, s.end = context.WithCancel(context.Background())
	if err := s.Reload(); err != nil {
		s.end()
		return nil, err
	}
	return s, nil
}

// View returns what the frontend shows.
func (s *RevCompareSession) View() session.View { return s.view }

// ExitCode: closing the window ends normally.
func (s *RevCompareSession) ExitCode(code int, quit bool) int { return code }

// Reload resolves the names again (a branch may have moved), reads the list
// again and counts the commits again in the background.
func (s *RevCompareSession) Reload() error {
	c, err := s.repo.ParseCompare(s.a, s.b, s.threeDot)
	if err != nil {
		return err
	}
	raw, err := s.repo.Changes(c.Left.Hash, c.Right.Hash, s.specs)
	if err != nil {
		return err
	}
	files, err := describeChanges(s.repo, c.Left.Hash, c.Right.Hash, raw)
	if err != nil {
		return err
	}
	repo, specs := s.repo, s.specs
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.counts != nil {
		s.counts.Cancel()
	}
	s.c, s.raw, s.files = c, raw, files
	s.counts = startPending(s.life, func(ctx context.Context) (RevCounts, error) {
		ahead, behind, err := countAhead(ctx, repo, c, specs)
		if err != nil {
			return RevCounts{}, err
		}
		return RevCounts{Ahead: ahead, Behind: behind, Known: true}, nil
	})
	return nil
}

// Close stops the background count and waits for it to end (pending.Stop);
// the window has closed.
func (s *RevCompareSession) Close() {
	s.end()
	s.mu.Lock()
	c := s.counts
	s.mu.Unlock()
	if c != nil {
		c.Stop()
	}
}

// Info returns the header: both revisions, the merge base and the counts
// so far.
func (s *RevCompareSession) Info() RevCompareInfo {
	s.mu.Lock()
	c, counts := s.c, s.counts
	s.mu.Unlock()
	info := RevCompareInfo{
		A:             revSide(s.a, c.A),
		B:             revSide(s.b, c.Right),
		ThreeDot:      s.threeDot,
		MultipleBases: c.MultipleBases,
		Paths:         append([]string{}, s.specs...),
		AheadRange:    s.a + ".." + s.b,
		BehindRange:   s.b + ".." + s.a,
	}
	if c.Base != nil {
		base := revSide("merge-base", *c.Base)
		base.Label = "merge-base (" + c.Base.Short + ")"
		info.Base = &base
	}
	if n, err, done := counts.Peek(); done && err == nil {
		info.Counts = n
	}
	return info
}

func revSide(name string, c githistory.Commit) RevSide {
	return RevSide{
		Name: name, Label: revLabel(name, c), Hash: c.Hash, Short: c.Short, Subject: c.Subject,
		Author: c.Author, Email: c.Email, Date: c.Date.Format(time.RFC3339), Refs: nonNilRefs(c.Refs),
	}
}

// revLabel is a revision as typed with its short hash, "main (3f2a1b9)"; a
// name that is (the start of) the hash shows once, as the short hash.
func revLabel(name string, c githistory.Commit) string {
	if isHashOf(name, c.Hash) {
		return c.Short
	}
	return middleEllipsis(name, nameMax) + " (" + c.Short + ")"
}

// isHashOf reports whether name is an abbreviation of the full hash.
func isHashOf(name, hash string) bool {
	if len(name) < 4 {
		return false
	}
	for _, r := range name {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return strings.HasPrefix(hash, strings.ToLower(name))
}

// middleEllipsis shortens text to at most max characters by replacing its
// middle with "…" (as the frontend's middleEllipsis).
func middleEllipsis(text string, max int) string {
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	keep := max - 1
	head := (keep + 1) / 2
	return string(r[:head]) + "…" + string(r[len(r)-(keep-head):])
}

// Counts waits for the background counts.
func (s *RevCompareSession) Counts() (RevCounts, error) {
	s.mu.Lock()
	counts := s.counts
	s.mu.Unlock()
	return counts.Wait()
}

// Changes returns the files that differ.
func (s *RevCompareSession) Changes() []FileChange {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]FileChange{}, s.files...)
}

// OpenFile loads the listed file at path on both sides as a read-only diff,
// as ShowSession.OpenFile.
func (s *RevCompareSession) OpenFile(path string) (*session.ReadOnlyDiffSession, error) {
	s.mu.Lock()
	c, raw, files := s.c, s.raw, s.files
	s.mu.Unlock()
	left := revLabel(s.a, c.Left)
	if c.Base != nil {
		left = "merge-base (" + c.Left.Short + ")"
	}
	g := &gitFile{
		hash: c.Right.Hash, rev: c.Right.Short, oldRev: c.Left.Short,
		name: revLabel(s.b, c.Right), oldName: left,
		titleRev: middleEllipsis(s.a, nameMax) + " ↔ " + middleEllipsis(s.b, nameMax),
	}
	return openGitFile(s.repo, c.Left.Hash, c.Right.Hash, raw, files, path, g,
		"comparing "+s.a+" with "+s.b)
}

// RowCopyChoices lists the copy choices for the listed file at path: its
// name, its path in the repository and its path at B (by its short hash).
func (s *RevCompareSession) RowCopyChoices(p string) ([]session.CopyChoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.files {
		if f.Path == p {
			return gitChoices(p, s.c.Right.Short), nil
		}
	}
	return nil, fmt.Errorf("%s: not in the file list", p)
}

// LogRange is the range a count opens: "ahead" is A..B (B's commits),
// "behind" B..A, with A and B as typed.
func (s *RevCompareSession) LogRange(which string) (string, error) {
	switch which {
	case "ahead":
		return s.a + ".." + s.b, nil
	case "behind":
		return s.b + ".." + s.a, nil
	}
	return "", fmt.Errorf("log %q: want ahead or behind", which)
}

// LogFor returns a Log session for the range spec (from LogRange), on the
// open repository with the comparison's PATHs.
func (s *RevCompareSession) LogFor(spec string) (*LogSession, error) {
	if spec != s.a+".."+s.b && spec != s.b+".."+s.a {
		return nil, fmt.Errorf("log %s: not a range of this comparison", spec)
	}
	return newLogSession(s.repo, spec, s.specs, 0)
}

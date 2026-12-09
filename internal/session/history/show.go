package history

import (
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

// ShowSession is one Git commit (mergediff show): its header and the files
// it changed against each parent. Everything is read from commits, which
// never change, so the lists are computed once.
type ShowSession struct {
	view   session.View
	repo   *githistory.Repo
	commit githistory.Commit
	specs  []string // PATH limits, relative to the top level; nil for all

	mu      sync.Mutex
	header  *CommitView           // the header, built on first use
	changes map[int]*parentChange // by parent index
}

// parentChange is the files changed against one parent.
type parentChange struct {
	from  string // the parent's hash; "" for a root commit (empty tree)
	raw   []githistory.Change
	files []FileChange
}

// ParentView is a parent of the shown commit.
type ParentView struct {
	Hash    string           `json:"hash"`
	Short   string           `json:"short"`
	Subject string           `json:"subject"`
	Refs    []githistory.Ref `json:"refs"`
}

// CommitView is the header of the shown commit.
type CommitView struct {
	Hash    string           `json:"hash"`
	Short   string           `json:"short"`
	Subject string           `json:"subject"`
	Message string           `json:"message"` // the whole message, subject first
	Author  string           `json:"author"`
	Email   string           `json:"email"`
	Date    string           `json:"date"` // RFC 3339, in the author's own offset
	Merge   bool             `json:"merge"`
	Refs    []githistory.Ref `json:"refs"`
	Parents []ParentView     `json:"parents"`
}

// FileChange is one row of the commit's file list.
type FileChange struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath"` // renames only
	// Status is "modified", "added", "deleted" or "renamed".
	Status  string `json:"status"`
	Score   int    `json:"score"` // renames: similarity, 0-100
	OldMode string `json:"oldMode"`
	Mode    string `json:"mode"`
	Added   int    `json:"added"`   // lines; -1 for a binary file
	Deleted int    `json:"deleted"` // lines; -1 for a binary file
	// ModeOnly: only the file's mode or type changed.
	ModeOnly bool `json:"modeOnly"`
	// Blocked is why the file cannot be opened as a text diff ("binary",
	// "symlink", "submodule", "larger than 5 MB"); "" when it can.
	Blocked string `json:"blocked"`
}

// StartShow opens the Git working tree containing dir and resolves rev (""
// is HEAD) to a commit. paths (relative to dir) limit the file lists. It
// fails with gitexec's errors (ErrNotWorkTree, ErrNoGit, ErrGitTooOld,
// ErrUnknownRevision, ErrOutsideRepo).
func StartShow(dir, rev string, paths []string) (*ShowSession, error) {
	repo, err := githistory.Open(dir)
	if err != nil {
		return nil, err
	}
	specs, err := repo.Pathspecs(paths)
	if err != nil {
		return nil, err
	}
	if rev == "" {
		rev = "HEAD"
	}
	c, err := repo.Resolve(rev)
	if err != nil {
		return nil, err
	}
	return newShowSession(repo, c, specs), nil
}

// newShowSession is the Show session of the resolved commit c in repo,
// limited to specs (paths relative to the top level; nil for all).
func newShowSession(repo *githistory.Repo, c githistory.Commit, specs []string) *ShowSession {
	return &ShowSession{
		view:    session.View{Mode: session.Show, Paths: []string{repo.Top}, Title: session.Title(session.KindCommit, c.Short, repo.Name())},
		repo:    repo,
		commit:  c,
		specs:   specs,
		changes: map[int]*parentChange{},
	}
}

// View returns what the frontend shows.
func (s *ShowSession) View() session.View { return s.view }

// ExitCode: closing the window ends normally.
func (s *ShowSession) ExitCode(code int, quit bool) int { return code }

// Commit returns the header: the commit, its whole message and its parents.
func (s *ShowSession) Commit() (CommitView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.header != nil {
		return *s.header, nil
	}
	msg, err := s.repo.Message(s.commit.Hash)
	if err != nil {
		return CommitView{}, err
	}
	c := s.commit
	v := CommitView{
		Hash: c.Hash, Short: c.Short, Subject: c.Subject, Message: msg,
		Author: c.Author, Email: c.Email, Date: c.Date.Format(time.RFC3339),
		Merge: c.IsMerge(), Refs: nonNilRefs(c.Refs), Parents: []ParentView{},
	}
	for _, h := range c.Parents {
		p, err := s.repo.Resolve(h)
		if err != nil {
			return CommitView{}, err
		}
		v.Parents = append(v.Parents, ParentView{Hash: p.Hash, Short: p.Short, Subject: p.Subject, Refs: nonNilRefs(p.Refs)})
	}
	s.header = &v
	return v, nil
}

func nonNilRefs(refs []githistory.Ref) []githistory.Ref {
	if refs == nil {
		return []githistory.Ref{}
	}
	return refs
}

// parents is how many parents the commit can be compared against: a root
// commit has one, the empty tree.
func (s *ShowSession) parents() int {
	if n := len(s.commit.Parents); n > 0 {
		return n
	}
	return 1
}

// change returns the files changed against parent (0-based), computing them
// once.
func (s *ShowSession) change(parent int) (*parentChange, error) {
	if parent < 0 || parent >= s.parents() {
		return nil, fmt.Errorf("parent %d: commit %s has %d", parent+1, s.commit.Short, s.parents())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if pc, ok := s.changes[parent]; ok {
		return pc, nil
	}
	pc := &parentChange{}
	var err error
	if len(s.commit.Parents) == 0 {
		pc.raw, err = s.repo.RootChanges(s.commit.Hash, s.specs)
	} else {
		pc.from = s.commit.Parents[parent]
		pc.raw, err = s.repo.Changes(pc.from, s.commit.Hash, s.specs)
	}
	if err != nil {
		return nil, err
	}
	if pc.files, err = describeChanges(s.repo, pc.from, s.commit.Hash, pc.raw); err != nil {
		return nil, err
	}
	s.changes[parent] = pc
	return pc, nil
}

// Changes returns the files the commit changed against parent (0-based).
func (s *ShowSession) Changes(parent int) ([]FileChange, error) {
	pc, err := s.change(parent)
	if err != nil {
		return nil, err
	}
	return append([]FileChange{}, pc.files...), nil
}

var statusNames = map[string]string{"M": "modified", "A": "added", "D": "deleted", "R": "renamed"}

// describeChanges turns Git's changes from the commit from ("" for the
// empty tree) to the commit to into list rows, with the reason a file cannot
// be opened (sizes with one cat-file for the whole list).
func describeChanges(repo *githistory.Repo, from, to string, raw []githistory.Change) ([]FileChange, error) {
	var objs []string
	type at struct{ left, right int } // indexes into objs, -1 for none
	idx := make([]at, len(raw))
	for i, c := range raw {
		idx[i] = at{-1, -1}
		if c.IsSymlink() || c.IsSubmodule() {
			continue
		}
		if c.Status != "A" && from != "" {
			idx[i].left = len(objs)
			objs = append(objs, from+":"+oldPath(c))
		}
		if c.Status != "D" {
			idx[i].right = len(objs)
			objs = append(objs, to+":"+c.Path)
		}
	}
	sizes, err := repo.BatchCheck(objs)
	if err != nil {
		return nil, err
	}
	files := make([]FileChange, len(raw))
	for i, c := range raw {
		f := FileChange{
			Path: c.Path, OldPath: c.OldPath, Status: statusNames[c.Status], Score: c.Score,
			OldMode: c.OldMode, Mode: c.Mode, Added: c.Added, Deleted: c.Deleted, ModeOnly: c.ModeOnly(),
		}
		switch {
		case c.IsSubmodule():
			f.Blocked = "submodule"
		case c.IsSymlink():
			f.Blocked = "symlink"
		case c.Added < 0:
			f.Blocked = "binary"
		case (idx[i].left >= 0 && sizes[idx[i].left] > textio.MaxOpenSize) ||
			(idx[i].right >= 0 && sizes[idx[i].right] > textio.MaxOpenSize):
			f.Blocked = textio.ErrTooLarge.Error()
		}
		files[i] = f
	}
	return files, nil
}

// oldPath is the path of the file in the older tree.
func oldPath(c githistory.Change) string {
	if c.OldPath != "" {
		return c.OldPath
	}
	return c.Path
}

// OpenFile loads the file at path (as listed by Changes(parent)) before and
// after the commit as a read-only diff. A file that is blocked fails with
// ErrCannotOpen; binary and invalid UTF-8 content with textio's errors.
func (s *ShowSession) OpenFile(parent int, path string) (*session.ReadOnlyDiffSession, error) {
	pc, err := s.change(parent)
	if err != nil {
		return nil, err
	}
	g := &gitFile{rev: s.commit.Short, hash: s.commit.Hash}
	if pc.from != "" {
		g.oldRev = s.commit.ParentShorts[parent]
	}
	return openGitFile(s.repo, pc.from, s.commit.Hash, pc.raw, pc.files, path, g, s.commit.Short)
}

// openGitFile loads the file at path, one of raw (whose rows are files),
// from the commit from ("" for the empty tree) and the commit to, as a
// read-only diff. g carries the sides' revisions and names; its path fields
// are filled in here. what names the change in errors ("not changed by
// <what>"). A blocked file fails with ErrCannotOpen.
func openGitFile(repo *githistory.Repo, from, to string, raw []githistory.Change, files []FileChange, path string, g *gitFile, what string) (*session.ReadOnlyDiffSession, error) {
	var c githistory.Change
	var f FileChange
	found := false
	for i := range raw {
		if raw[i].Path == path {
			c, f, found = raw[i], files[i], true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("%s: not changed by %s", path, what)
	}
	if f.Blocked != "" {
		return nil, fmt.Errorf("%s %w: %s", path, session.ErrCannotOpen, f.Blocked)
	}
	old := oldPath(c)
	var sides [2]textio.File
	for i, side := range []struct {
		name, rev, p string
		absent       bool
	}{
		{"LEFT", from, old, c.Status == "A" || from == ""},
		{"RIGHT", to, c.Path, c.Status == "D"},
	} {
		if side.absent {
			sides[i] = textio.File{EOL: textio.LF}
			continue
		}
		data, err := repo.Content(side.rev, side.p)
		if errors.Is(err, textio.ErrTooLarge) { // name the path, not the object
			return nil, fmt.Errorf("read %s: %s is %w", side.name, side.p, textio.ErrTooLarge)
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", side.name, err)
		}
		if sides[i], err = textio.Decode(data); err != nil {
			return nil, fmt.Errorf("read %s: %w", side.name, err)
		}
	}
	l, r := sides[0], sides[1]
	g.path, g.oldPath = c.Path, old
	g.deleted, g.added = c.Status == "D", c.Status == "A" || from == ""
	text := session.DiffTexts(l.Text, r.Text, session.Detect(c.Path, r.Text, l.Text), textio.DetectEOL(r, l))
	text.LeftLabel, text.RightLabel = g.label(0), g.label(1)
	return session.NewReadOnlyDiff(session.View{
		Mode:  session.Diff,
		Paths: []string{g.tooltip(0), g.tooltip(1)},
		Title: session.Title(session.KindDiff, c.Path+" @ "+g.title()),
		Text:  text,
	}, g.choices), nil
}

// RowCopyChoices lists the copy choices for the listed file at path: its
// name, its path in the repository and its path at the commit.
func (s *ShowSession) RowCopyChoices(p string) ([]session.CopyChoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pc := range s.changes {
		for _, f := range pc.files {
			if f.Path == p {
				return gitChoices(p, s.commit.Short), nil
			}
		}
	}
	return nil, fmt.Errorf("%s: not in the file list", p)
}

// gitFile is the Git side of a read-only diff of a commit's file, or of a
// file differing between two revisions.
type gitFile struct {
	hash    string // the commit (the right side)
	rev     string // its short hash
	oldRev  string // the parent's (left side's) short hash; "" for a root commit
	path    string // the file in the commit
	oldPath string // the file in the parent (differs after a rename)
	added   bool   // no left side
	deleted bool   // no right side
	// name and oldName, when set, stand for rev and oldRev in the pane
	// labels and the title ("main (3f2a1b9)"); copies keep the hashes.
	name, oldName string
	// titleRev, when set, is the title's revision part instead of rev.
	titleRev string
}

// title is the revision part of the window title.
func (g *gitFile) title() string {
	if g.titleRev != "" {
		return g.titleRev
	}
	return g.rev
}

// absent reports whether the pane has no file (before an add, after a delete).
func (g *gitFile) absent(side int) bool {
	if side == 0 {
		return g.added
	}
	return g.deleted
}

// label is the pane header: "<file name> · <short revision>", or "absent".
func (g *gitFile) label(side int) string {
	switch {
	case g.absent(side):
		return "absent"
	case side == 0:
		return path.Base(g.oldPath) + " · " + or(g.oldName, g.oldRev)
	}
	return path.Base(g.path) + " · " + or(g.name, g.rev)
}

// or is a unless it is empty, else b.
func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// tooltip is the pane's "<revision>:<path>"; "" for an absent side.
func (g *gitFile) tooltip(side int) string {
	switch {
	case g.absent(side):
		return ""
	case side == 0:
		return g.oldRev + ":" + g.oldPath
	}
	return g.rev + ":" + g.path
}

// choices lists the copy choices for a pane (0 left, 1 right).
func (g *gitFile) choices(side int) []session.CopyChoice {
	p, rev := g.path, g.rev
	if side == 0 {
		p, rev = g.oldPath, g.oldRev
	}
	if g.absent(side) {
		// Nothing to copy but the name the file has on the other side.
		return []session.CopyChoice{
			session.NewChoice(session.CopyName, path.Base(g.path)),
			session.MissingChoice(session.CopyRepo),
			session.MissingChoice(session.CopyRevision),
		}
	}
	return gitChoices(p, rev)
}

// gitChoices lists the copy choices for the file p at the revision rev: name,
// the path from the top of the repository, and "<rev>:<path>" (the form
// "git show" takes). None is a path on disk.
func gitChoices(p, rev string) []session.CopyChoice {
	return []session.CopyChoice{
		session.NewChoice(session.CopyName, path.Base(p)),
		session.NewChoice(session.CopyRepo, strings.TrimPrefix(p, "/")),
		session.NewChoice(session.CopyRevision, rev+":"+p),
	}
}

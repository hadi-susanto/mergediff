package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"sync"

	"github.com/hadi-susanto/mergediff/internal/gitconflict"
	"github.com/hadi-susanto/mergediff/internal/merge"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

var (
	// ErrNoConflicts is returned by StartResolve when nothing is unmerged.
	ErrNoConflicts = errors.New("no conflicts to resolve")
	// ErrNotConflicted is returned for a path that is not (or no longer)
	// unmerged.
	ErrNotConflicted = errors.New("not conflicted")
)

// ConflictRow is one file of the Conflicts window.
type ConflictRow struct {
	// Path is relative to the repository's top level, "/" separators.
	Path   string             `json:"path"`
	Yours  gitconflict.Status `json:"yours"`
	Theirs gitconflict.Status `json:"theirs"`
	Kind   gitconflict.Kind   `json:"kind"`
	State  gitconflict.State  `json:"state"`
	// Resolved: no longer unmerged. Yours, Theirs, Kind and State then keep
	// what they were while the file was conflicted.
	Resolved bool `json:"resolved"`
}

// ConflictList is the Conflicts window's content.
type ConflictList struct {
	Operation gitconflict.Operation `json:"operation"`
	Rows      []ConflictRow         `json:"rows"`
	// Unresolved counts the rows not yet resolved.
	Unresolved int `json:"unresolved"`
	// Open lists the paths open in merge windows (they cannot be accepted
	// until those close). The window registry fills it in.
	Open []string `json:"open"`
}

// MergeCounts describes a text conflict's merge, for the side panel.
type MergeCounts struct {
	Conflicts      int `json:"conflicts"`
	NonConflicting int `json:"nonConflicting"`
}

// ResolveSession is the Conflicts window (mergediff resolve): a Git
// working tree's conflicts under the PATH limits.
type ResolveSession struct {
	view View
	res  *resolveState
}

// View returns what the frontend shows.
func (s *ResolveSession) View() View { return s.view }

// ExitCode asks Git once the window closes: 0 when no conflicts are left
// within the PATH limits, 1 when some are, 2 when Git cannot tell. An
// error exit (Quit(2)) stays.
func (s *ResolveSession) ExitCode(code int, quit bool) int {
	if quit && code == exitError {
		return exitError
	}
	n, err := s.Remaining()
	switch {
	case err != nil:
		return exitError
	case n > 0:
		return exitCancel
	default:
		return exitOK
	}
}

// resolveState is a resolve session's repository and rows.
type resolveState struct {
	repo      *gitconflict.Repo
	specs     []string // PATH limits, relative to the top level; nil for all
	autoApply bool

	mu   sync.Mutex
	rows map[string]*ConflictRow
}

// StartResolve opens the Git working tree containing dir and lists its
// conflicts under paths (PATH arguments, relative to dir). It fails with
// ErrNoConflicts when there are none, and with gitconflict's errors when
// dir is not in a working tree or Git is missing or too old.
func StartResolve(dir string, paths []string, autoApply bool) (*ResolveSession, error) {
	repo, err := gitconflict.Open(dir)
	if err != nil {
		return nil, err
	}
	specs, err := repo.Pathspecs(paths)
	if err != nil {
		return nil, err
	}
	rs := &resolveState{repo: repo, specs: specs, autoApply: autoApply, rows: map[string]*ConflictRow{}}
	list, err := rs.refresh()
	if err != nil {
		return nil, err
	}
	if list.Unresolved == 0 {
		return nil, ErrNoConflicts
	}
	return &ResolveSession{
		view: View{Mode: Resolve, Paths: []string{repo.Top}, Title: "Resolve conflicts · " + repo.Name()},
		res:  rs,
	}, nil
}

// refresh re-reads the unmerged paths. Rows listed before stay; those no
// longer unmerged become resolved. New conflicts are added.
func (rs *resolveState) refresh() (ConflictList, error) {
	op := rs.repo.Operation()
	cs, err := rs.repo.List(rs.specs, op.Sides())
	if err != nil {
		return ConflictList{}, err
	}
	rs.mu.Lock()
	defer rs.mu.Unlock()
	current := make(map[string]bool, len(cs))
	for _, c := range cs {
		current[c.Path] = true
		rs.rows[c.Path] = &ConflictRow{Path: c.Path, Yours: c.Yours, Theirs: c.Theirs, Kind: c.Kind, State: c.State}
	}
	list := ConflictList{Operation: op, Rows: make([]ConflictRow, 0, len(rs.rows))}
	for p, row := range rs.rows {
		row.Resolved = !current[p]
		if !row.Resolved {
			list.Unresolved++
		}
		list.Rows = append(list.Rows, *row)
	}
	sort.Slice(list.Rows, func(i, j int) bool { return list.Rows[i].Path < list.Rows[j].Path })
	return list, nil
}

// Conflicts re-reads the conflicts and returns the window's rows.
func (s *ResolveSession) Conflicts() (ConflictList, error) {
	rs := s.res
	return rs.refresh()
}

// Accept resolves paths by taking side's version (see gitconflict.Accept)
// and returns the refreshed rows.
func (s *ResolveSession) Accept(paths []string, side string) (ConflictList, error) {
	rs := s.res
	sd := gitconflict.Side(side)
	if sd != gitconflict.Yours && sd != gitconflict.Theirs {
		return ConflictList{}, fmt.Errorf("accept: unknown side %q", side)
	}
	op := rs.repo.Operation()
	if err := rs.repo.Accept(paths, sd, op.Sides()); err != nil {
		return ConflictList{}, err
	}
	return rs.refresh()
}

// Remaining counts the conflicts left within the session's PATH limits,
// read fresh from Git; it decides the exit code.
func (s *ResolveSession) Remaining() (int, error) {
	rs := s.res
	cs, err := rs.repo.List(rs.specs, gitconflict.Sides{})
	if err != nil {
		return 0, err
	}
	return len(cs), nil
}

// conflict returns the current state of the unmerged path and the
// operation in progress.
func (rs *resolveState) conflict(path string) (*gitconflict.Conflict, gitconflict.Operation, error) {
	op := rs.repo.Operation()
	cs, err := rs.repo.List([]string{path}, op.Sides())
	if err != nil {
		return nil, op, err
	}
	for i := range cs {
		if cs[i].Path == path {
			return &cs[i], op, nil
		}
	}
	return nil, op, fmt.Errorf("%s: %w", path, ErrNotConflicted)
}

// stages reads the base, yours and theirs text of a text conflict. A
// missing stage is empty.
func (rs *resolveState) stages(c *gitconflict.Conflict, sides gitconflict.Sides) (base, yours, theirs textio.File, err error) {
	read := func(stage int, what string) (textio.File, error) {
		data, err := rs.repo.Content(c, stage)
		if err != nil {
			return textio.File{}, err
		}
		f, err := textio.Decode(data)
		if err != nil {
			return textio.File{}, fmt.Errorf("%s (%s): %w", c.Path, what, err)
		}
		f.Exists = c.Has(stage)
		return f, nil
	}
	if base, err = read(gitconflict.StageBase, "base"); err != nil {
		return
	}
	if yours, err = read(sides.Stage(gitconflict.Yours), "yours"); err != nil {
		return
	}
	theirs, err = read(sides.Stage(gitconflict.Theirs), "theirs")
	return
}

// MergeCounts merges the text conflict at path and counts its conflicts
// and non-conflicting changes, for the side panel.
func (s *ResolveSession) MergeCounts(path string) (MergeCounts, error) {
	rs := s.res
	c, op, err := rs.conflict(path)
	if err != nil {
		return MergeCounts{}, err
	}
	if c.Kind != gitconflict.KindText {
		return MergeCounts{}, nil
	}
	base, yours, theirs, err := rs.stages(c, op.Sides())
	if err != nil {
		return MergeCounts{}, err
	}
	n := merge.Count(merge.Merge(textio.SplitLines(base.Text), textio.SplitLines(yours.Text), textio.SplitLines(theirs.Text)))
	return MergeCounts{Conflicts: n.Conflicts, NonConflicting: n.NonConflicting}, nil
}

// Merge opens the text conflict at path as a 3-way merge: base,
// yours and theirs from Git's stages (with the checkout's line endings),
// the working-tree file as the output. Saving writes it and runs git add.
// The panes are labelled with the operation's branch names. Other kinds of
// conflict fail with ErrCannotOpen.
func (s *ResolveSession) Merge(path string) (*MergeSession, error) {
	rs := s.res
	c, op, err := rs.conflict(path)
	if err != nil {
		return nil, err
	}
	if c.State != gitconflict.StateConflict {
		return nil, fmt.Errorf("%s %w: not a text conflict (%s)", path, ErrCannotOpen, c.State)
	}
	base, yours, theirs, err := rs.stages(c, op.Sides())
	if err != nil {
		return nil, err
	}
	abs := rs.repo.Abs(path)
	// Before Edited reads the file, so an edit in between is not missed.
	disk, err := stampIfExists(abs)
	if err != nil {
		return nil, err
	}
	edited, err := rs.repo.Edited(c)
	if err != nil {
		return nil, err
	}
	m := newMerge(base, yours, theirs, []string{abs, abs, abs, abs}, path, abs, rs.autoApply)
	m.view.Text.LeftLabel = label(op.YoursLabel, "yours")
	m.view.Text.RightLabel = label(op.TheirsLabel, "theirs")
	m.view.Merge.EditedOnDisk = edited
	repo := rs.repo
	var mu sync.Mutex
	m.saveTo = func(text string, eol textio.EOL, force bool) error {
		mu.Lock()
		defer mu.Unlock()
		if !force {
			same, err := disk.unchanged(abs)
			if err != nil {
				return fmt.Errorf("check %s: %w", abs, err)
			}
			if !same {
				return fmt.Errorf("%s %w", abs, ErrChangedOnDisk)
			}
		}
		if err := repo.SaveMerged(path, text, eol); err != nil {
			return err
		}
		// The window may stay open (a failed switch to the next file).
		if now, err := stampIfExists(abs); err == nil {
			disk = now
		}
		return nil
	}
	return m, nil
}

// diskStamp is a file's stamp, or that it did not exist.
type diskStamp struct {
	stamp  textio.Stamp
	exists bool
}

// stampIfExists stamps path; a missing file is not an error.
func stampIfExists(path string) (diskStamp, error) {
	st, err := textio.StampOf(path)
	if errors.Is(err, fs.ErrNotExist) {
		return diskStamp{}, nil
	}
	if err != nil {
		return diskStamp{}, err
	}
	return diskStamp{st, true}, nil
}

// unchanged reports whether path is still as stamped (still missing, for
// a file that did not exist).
func (d diskStamp) unchanged(path string) (bool, error) {
	if d.exists {
		return d.stamp.Unchanged(path)
	}
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return false, err
}

// Changes opens a modify/delete conflict at path as a read-only
// diff of base (empty when there is none) against the side that kept the
// file. Other conflicts fail with ErrCannotOpen; binary content with
// textio's errors.
func (s *ResolveSession) Changes(path string) (*ReadOnlyDiffSession, error) {
	rs := s.res
	c, op, err := rs.conflict(path)
	if err != nil {
		return nil, err
	}
	if c.State != gitconflict.StateModifyDelete {
		return nil, fmt.Errorf("%s %w: not a modify/delete conflict", path, ErrCannotOpen)
	}
	sides := op.Sides()
	side, name := gitconflict.Yours, label(op.YoursLabel, "yours")
	if c.Yours == gitconflict.Deleted {
		side, name = gitconflict.Theirs, label(op.TheirsLabel, "theirs")
	}
	if c.Side(side) == gitconflict.Deleted {
		return nil, fmt.Errorf("%s %w: both sides deleted it", path, ErrCannotOpen)
	}
	base, yours, theirs, err := rs.stages(c, sides)
	if err != nil {
		return nil, err
	}
	kept := yours
	if side == gitconflict.Theirs {
		kept = theirs
	}
	abs := rs.repo.Abs(path)
	eol := textio.DetectEOL(kept, base)
	text := diffTexts(base.Text, kept.Text, detect(path, kept.Text, base.Text), eol)
	text.LeftLabel, text.RightLabel = "Base", name
	// Both panes are the same file: no common folder.
	choices := copyChoices(copyPane{path: abs, hideCommon: true})
	return &ReadOnlyDiffSession{
		view:    View{Mode: Diff, Paths: []string{abs, abs}, Title: path + " · changes", Text: text},
		choices: func(int) []CopyChoice { return choices },
	}, nil
}

// label is a side's branch label, or its role when Git gave none.
func label(name, role string) string {
	if name == "" {
		return role
	}
	return name
}

// Edited returns those of paths whose working-tree file was changed since
// Git stopped (gitconflict.Repo.Edited), sorted: accepting a side or
// saving a merge would replace those edits. Paths no longer unmerged are
// left out.
func (s *ResolveSession) Edited(paths []string) ([]string, error) {
	rs := s.res
	out := []string{}
	if len(paths) == 0 {
		return out, nil
	}
	cs, err := rs.repo.List(paths, rs.repo.Operation().Sides())
	if err != nil {
		return nil, err
	}
	want := make(map[string]bool, len(paths))
	for _, p := range paths {
		want[p] = true
	}
	for i := range cs {
		if !want[cs[i].Path] {
			continue
		}
		e, err := rs.repo.Edited(&cs[i])
		if err != nil {
			return nil, err
		}
		if e {
			out = append(out, cs[i].Path)
		}
	}
	return out, nil
}

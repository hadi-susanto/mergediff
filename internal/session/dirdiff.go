package session

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/hadi-susanto/mergediff/internal/crash"
	"github.com/hadi-susanto/mergediff/internal/dirdiff"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

// DirDiffSession is a directory comparison (git difftool -d), running in
// the background.
type DirDiffSession struct {
	view View
	dir  *dirCompare
}

// View returns what the frontend shows.
func (s *DirDiffSession) View() View { return s.view }

// ExitCode: closing the list ends normally.
func (s *DirDiffSession) ExitCode(code int, quit bool) int { return code }

// dirCompare is a directory comparison running in the background: first
// the entries, then the line counts of the changed files.
type dirCompare struct {
	progress dirdiff.Progress
	done     chan struct{} // closed when entries and err are set
	entries  []dirdiff.Entry
	err      error

	mu        sync.Mutex
	stats     []dirdiff.PathStat // computed, not yet taken by DirStats
	statsDone bool
	// counted is closed when the line counts are done (or skipped after an
	// error); entries change only after it (Rechecks).
	counted chan struct{}
	// saved are entries saved from a diff window since the last Rechecks.
	saved map[string]bool
}

// EntryUpdate is an entry compared again after it was saved, with its
// line counts (zero for an entry that is not dirdiff.Counted).
type EntryUpdate struct {
	Entry dirdiff.Entry `json:"entry"`
	Stat  dirdiff.Stat  `json:"stat"`
}

// StartDirDiff checks that LEFT and RIGHT are directories and starts
// comparing them in the background, so the window can open at once.
// DirEntries waits for the result; DirProgress reports how far it got.
func StartDirDiff(left, right string) (*DirDiffSession, error) {
	// Absolute roots, so the window shows full paths and the entries'
	// paths do not depend on the working directory.
	var err error
	if left, err = filepath.Abs(left); err != nil {
		return nil, fmt.Errorf("read LEFT: %w", err)
	}
	if right, err = filepath.Abs(right); err != nil {
		return nil, fmt.Errorf("read RIGHT: %w", err)
	}
	if err := dirdiff.CheckRoot(left); err != nil {
		return nil, fmt.Errorf("read LEFT: %w", err)
	}
	if err := dirdiff.CheckRoot(right); err != nil {
		return nil, fmt.Errorf("read RIGHT: %w", err)
	}
	c := &dirCompare{done: make(chan struct{}), counted: make(chan struct{}), saved: map[string]bool{}}
	crash.Go(func() {
		c.entries, c.err = dirdiff.Compare(left, right, &c.progress)
		close(c.done)
		if c.err == nil {
			dirdiff.StatsAll(c.entries, func(i int, st dirdiff.Stat) {
				c.mu.Lock()
				defer c.mu.Unlock()
				c.stats = append(c.stats, dirdiff.PathStat{Path: c.entries[i].Path, Stat: st})
			})
		}
		c.mu.Lock()
		c.statsDone = true
		c.mu.Unlock()
		close(c.counted)
	})
	return &DirDiffSession{
		view: View{Mode: DirDiff, Paths: []string{left, right}, Title: Title(KindFolders, PairName(left, right))},
		dir:  c,
	}, nil
}

// DirEntries waits for the directory comparison and returns the files of
// both trees, sorted by path, unchanged files included.
func (s *DirDiffSession) DirEntries() ([]dirdiff.Entry, error) {
	c := s.dir
	<-c.done
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.entries), c.err
}

// MarkSaved records that the entry at path was saved from its diff
// window; the next Rechecks compares it again.
func (s *DirDiffSession) MarkSaved(path string) {
	c := s.dir
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saved[path] = true
}

// Rechecks compares again every entry saved since the previous call
// (MarkSaved), updates them in the list and returns them with fresh line
// counts, dropping their old counts still waiting for DirStats. It waits
// for the comparison and line counting to finish first, so they never see
// an entry change under them.
func (s *DirDiffSession) Rechecks() ([]EntryUpdate, error) {
	c := s.dir
	<-c.done
	if c.err != nil {
		return nil, c.err
	}
	<-c.counted
	c.mu.Lock()
	defer c.mu.Unlock()
	updates := []EntryUpdate{}
	for path := range c.saved {
		i, ok := slices.BinarySearchFunc(c.entries, path, func(e dirdiff.Entry, p string) int { return strings.Compare(e.Path, p) })
		if !ok {
			continue
		}
		e := dirdiff.Recheck(c.entries[i])
		c.entries[i] = e
		u := EntryUpdate{Entry: e}
		if dirdiff.Counted(e) {
			u.Stat = dirdiff.Stats(e)
		}
		updates = append(updates, u)
	}
	// Counts taken before the save and not yet delivered (DirStats) are
	// stale: the update carries the fresh ones.
	c.stats = slices.DeleteFunc(c.stats, func(ps dirdiff.PathStat) bool { return c.saved[ps.Path] })
	clear(c.saved)
	slices.SortFunc(updates, func(a, b EntryUpdate) int { return strings.Compare(a.Entry.Path, b.Entry.Path) })
	return updates, nil
}

// findEntry returns the comparison's entry at path, waiting for the
// comparison to finish.
func (s *DirDiffSession) findEntry(path string) (dirdiff.Entry, error) {
	entries, err := s.DirEntries()
	if err != nil {
		return dirdiff.Entry{}, err
	}
	i := sort.Search(len(entries), func(i int) bool { return entries[i].Path >= path })
	if i == len(entries) || entries[i].Path != path {
		return dirdiff.Entry{}, fmt.Errorf("%s: not in the comparison", path)
	}
	return entries[i], nil
}

// Entry loads the two sides of the directory comparison's entry at path
// (relative, "/" separators) as an editable diff, each side saved to its
// own file (a missing side cannot be saved). An error, a symlink to a
// directory or a large file fails with ErrCannotOpen; binary and invalid
// UTF-8 files with textio's errors.
func (s *DirDiffSession) Entry(path string) (*DiffSession, error) {
	e, err := s.findEntry(path)
	if err != nil {
		return nil, err
	}
	switch {
	case e.Note != "":
		return nil, fmt.Errorf("%s %w: %s", path, ErrCannotOpen, e.Note)
	case e.LeftSize > textio.MaxOpenSize || e.RightSize > textio.MaxOpenSize:
		return nil, fmt.Errorf("%s %w: %s", path, ErrCannotOpen, dirdiff.ReasonTooLarge)
	}
	d, err := LoadPair(e.Left, e.Right, path)
	if err != nil {
		return nil, err
	}
	d.entry = path
	return d, nil
}

// DirStats returns the line counts computed since the previous call, and
// whether all have now been delivered. They start once the entries are
// ready; files that are not dirdiff.Counted get none.
func (s *DirDiffSession) DirStats() (dirdiff.StatsBatch, error) {
	c := s.dir
	c.mu.Lock()
	defer c.mu.Unlock()
	b := dirdiff.StatsBatch{Stats: c.stats, Done: c.statsDone}
	if b.Stats == nil {
		b.Stats = []dirdiff.PathStat{}
	}
	c.stats = nil
	return b, nil
}

// DirProgress reports how far the directory comparison got.
func (s *DirDiffSession) DirProgress() dirdiff.Snapshot {
	return s.dir.progress.Snapshot()
}

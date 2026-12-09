package history

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// ErrNoCommits is returned by StartLog when the range has no commits (within
// its paths).
var ErrNoCommits = errors.New("no commits to show")

// The commit list's paging.
const (
	// LogPageSize is how many commits the window asks for at a time.
	LogPageSize = 200
	// LogLoadAllCap is the most commits "Load all" loads.
	LogLoadAllCap = 20000
	// logShowCache is how many commits' headers and file lists are kept.
	logShowCache = 50
)

// LogSession is a range of Git commits (mergediff log): the commits, loaded
// a page at a time, and each listed commit's header and files. Commits never
// change, so what is read is kept until Refresh.
type LogSession struct {
	view  session.View
	repo  *githistory.Repo
	spec  string   // the range as typed
	specs []string // PATH limits, relative to the top level; nil for all
	limit int      // -n; 0 for none

	mu      sync.Mutex
	rg      githistory.Range
	commits []githistory.Commit // the first len(commits) of the range
	listed  map[string]int      // hash → index in commits
	done    bool                // every commit is loaded
	gen     int                 // counts reloads: a read from before one is dropped
	count   *pending[int]       // the range's size, counted in the background
	shows   map[string]*ShowSession
	recent  []string // hashes in shows, least recently used first

	// life ends when the window closes (Close), and with it any count; a
	// reload stops the count it replaces.
	life context.Context
	end  context.CancelFunc
}

// countCommits counts a range in the background (a variable so tests can
// hold a count until it is stopped).
var countCommits = func(ctx context.Context, repo *githistory.Repo, rg githistory.Range, specs []string) (int, error) {
	return repo.Count(ctx, rg, specs)
}

// LogInfo is what the window's top bar shows.
type LogInfo struct {
	Range string   `json:"range"` // as typed; "" for HEAD
	Paths []string `json:"paths"` // the PATH limits, relative to the top level
	Limit int      `json:"limit"` // -n; 0 for none
}

// CommitRow is a row of the commit list.
type CommitRow struct {
	Hash    string           `json:"hash"`
	Short   string           `json:"short"`
	Subject string           `json:"subject"`
	Author  string           `json:"author"`
	Email   string           `json:"email"`
	Date    string           `json:"date"` // RFC 3339, in the author's own offset
	Merge   bool             `json:"merge"`
	Parents int              `json:"parents"`
	Refs    []githistory.Ref `json:"refs"`
}

// CommitPage is a slice of the commit list.
type CommitPage struct {
	Commits []CommitRow `json:"commits"`
	// Total is the number of commits in the range (at most the limit), -1
	// while it is not known.
	Total int `json:"total"`
	// Done: the list has no commits after this page.
	Done bool `json:"done"`
}

// StartLog opens the Git working tree containing dir and the range spec (""
// is HEAD's history; see githistory.ParseRange), limited to paths (relative
// to dir) and to limit commits (0 for no limit). It reads the first page,
// and fails with ErrNoCommits when there is none, or with githistory's and
// gitexec's errors (ErrNoCommitsYet, ErrUnknownRevision, ErrNotWorkTree, ...).
func StartLog(dir, spec string, paths []string, limit int) (*LogSession, error) {
	repo, err := githistory.Open(dir)
	if err != nil {
		return nil, err
	}
	specs, err := repo.Pathspecs(paths)
	if err != nil {
		return nil, err
	}
	s, err := newLogSession(repo, spec, specs, limit)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	empty := len(s.commits) == 0
	s.mu.Unlock()
	if empty {
		return nil, ErrNoCommits
	}
	return s, nil
}

// newLogSession is the Log session of the range spec in the open repo,
// limited to specs (paths relative to the top level; nil for all) and limit
// commits (0 for none), with its first page read. An empty range is not an
// error here.
func newLogSession(repo *githistory.Repo, spec string, specs []string, limit int) (*LogSession, error) {
	s := &LogSession{
		view:  session.View{Mode: session.Log, Paths: []string{repo.Top}, Title: logTitle(repo, spec)},
		repo:  repo,
		spec:  spec,
		specs: specs,
		limit: limit,
	}
	s.life, s.end = context.WithCancel(context.Background())
	if err := s.reload(); err != nil {
		s.end()
		return nil, err
	}
	return s, nil
}

// View returns what the frontend shows.
func (s *LogSession) View() session.View { return s.view }

// ExitCode: closing the window ends normally.
func (s *LogSession) ExitCode(code int, quit bool) int { return code }

// Info returns the range, the paths and the limit.
func (s *LogSession) Info() LogInfo {
	return LogInfo{Range: s.spec, Paths: append([]string{}, s.specs...), Limit: s.limit}
}

// reload resolves the range again, reads its first page and only then
// replaces what was read, so a failure leaves the window as it was; the
// count starts again in the background.
func (s *LogSession) reload() error {
	rg, err := s.repo.ParseRange(s.spec)
	if err != nil {
		return err
	}
	commits, done, err := s.read(rg, nil, LogPageSize)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	s.rg, s.commits, s.done = rg, nil, done
	s.listed = map[string]int{}
	s.appendLocked(commits)
	s.shows, s.recent = map[string]*ShowSession{}, nil
	if s.count != nil {
		s.count.Cancel()
	}
	repo, specs, limit, n := s.repo, s.specs, s.limit, len(s.commits)
	s.count = startPending(s.life, func(ctx context.Context) (int, error) {
		if done { // the first page was all of it
			return n, nil
		}
		n, err := countCommits(ctx, repo, rg, specs)
		if limit > 0 && n > limit {
			n = limit
		}
		return n, err
	})
	return nil
}

// Refresh resolves the range's names again (new commits show) and drops
// what was read (F5).
func (s *LogSession) Refresh() error { return s.reload() }

// read returns the commits of rg after have until there are at least want
// in all, the range ends or the limit is reached, and whether the list is
// then complete. It reads Git without holding s.mu.
func (s *LogSession) read(rg githistory.Range, have []githistory.Commit, want int) ([]githistory.Commit, bool, error) {
	if s.limit > 0 {
		want = min(want, s.limit)
	}
	var out []githistory.Commit
	for len(have)+len(out) < want {
		n := min(want-len(have)-len(out), LogLoadAllCap)
		page, err := s.repo.Commits(rg, s.specs, len(have)+len(out), n)
		if err != nil {
			return nil, false, err
		}
		out = append(out, page...)
		if len(page) < n {
			return out, true, nil
		}
	}
	return out, s.limit > 0 && len(have)+len(out) >= s.limit, nil
}

// appendLocked adds commits to the list. s.mu is held.
func (s *LogSession) appendLocked(commits []githistory.Commit) {
	for _, c := range commits {
		s.listed[c.Hash] = len(s.commits)
		s.commits = append(s.commits, c)
	}
}

// load reads commits until the list has at least want of them or is
// complete. Git is read without holding s.mu, so the window's other calls
// do not wait for a long read; what was read is kept only if the list did
// not change meanwhile (a reload, or another read), otherwise it reads
// again from the list as it is now.
func (s *LogSession) load(want int) error {
	if s.limit > 0 {
		want = min(want, s.limit)
	}
	for {
		s.mu.Lock()
		if s.done || len(s.commits) >= want {
			s.mu.Unlock()
			return nil
		}
		gen, rg, have := s.gen, s.rg, s.commits
		s.mu.Unlock()
		more, done, err := s.read(rg, have, want)
		if err != nil {
			return err
		}
		s.mu.Lock()
		if s.gen == gen && len(s.commits) == len(have) {
			s.appendLocked(more)
			s.done = done
		}
		s.mu.Unlock()
	}
}

// Commits returns up to n listed commits from offset, reading more from Git
// as needed (at most LogLoadAllCap in all).
func (s *LogSession) Commits(offset, n int) (CommitPage, error) {
	if offset < 0 || n < 0 {
		return CommitPage{}, fmt.Errorf("commits %d+%d: out of range", offset, n)
	}
	end := min(offset+n, LogLoadAllCap)
	if err := s.load(end); err != nil {
		return CommitPage{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	page := CommitPage{Commits: []CommitRow{}, Total: -1}
	for i := offset; i < min(end, len(s.commits)); i++ {
		page.Commits = append(page.Commits, commitRow(s.commits[i]))
	}
	page.Done = s.done && end >= len(s.commits)
	if s.done {
		page.Total = len(s.commits)
	} else if n, err, done := s.count.Peek(); done && err == nil {
		page.Total = n
	}
	return page, nil
}

func commitRow(c githistory.Commit) CommitRow {
	return CommitRow{
		Hash: c.Hash, Short: c.Short, Subject: c.Subject, Author: c.Author, Email: c.Email,
		Date: c.Date.Format(time.RFC3339), Merge: c.IsMerge(), Parents: len(c.Parents), Refs: nonNilRefs(c.Refs),
	}
}

// Count waits for the background count and returns the number of commits in
// the range (at most the limit). A count replaced while waiting (Refresh)
// is followed by the new one.
func (s *LogSession) Count() (int, error) {
	for {
		s.mu.Lock()
		c := s.count
		s.mu.Unlock()
		n, err := c.Wait()
		s.mu.Lock()
		current := c == s.count
		s.mu.Unlock()
		if current {
			return n, err
		}
	}
}

// Close stops the background count and waits for it to end (pending.Stop);
// the window has closed.
func (s *LogSession) Close() {
	s.end()
	s.mu.Lock()
	c := s.count
	s.mu.Unlock()
	if c != nil {
		c.Stop()
	}
}

// show returns the Show session of the listed commit hash, keeping the
// most recently used ones. A hash the list does not hold is refused, so a
// window can never be asked for other revisions.
func (s *LogSession) show(hash string) (*ShowSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.listed[hash]
	if !ok {
		return nil, fmt.Errorf("commit %s: not in the list", hash)
	}
	if sh, ok := s.shows[hash]; ok {
		s.touchLocked(hash)
		return sh, nil
	}
	sh := newShowSession(s.repo, s.commits[i], s.specs)
	s.shows[hash] = sh
	s.recent = append(s.recent, hash)
	if len(s.recent) > logShowCache {
		delete(s.shows, s.recent[0])
		s.recent = s.recent[1:]
	}
	return sh, nil
}

func (s *LogSession) touchLocked(hash string) {
	for i, h := range s.recent {
		if h == hash {
			s.recent = append(append(s.recent[:i:i], s.recent[i+1:]...), hash)
			return
		}
	}
}

// Commit returns the header of the listed commit hash (whole message,
// parents).
func (s *LogSession) Commit(hash string) (CommitView, error) {
	sh, err := s.show(hash)
	if err != nil {
		return CommitView{}, err
	}
	return sh.Commit()
}

// Changes returns the files the listed commit hash changed against parent.
func (s *LogSession) Changes(hash string, parent int) ([]FileChange, error) {
	sh, err := s.show(hash)
	if err != nil {
		return nil, err
	}
	return sh.Changes(parent)
}

// OpenFile loads a file of the listed commit hash, as ShowSession.OpenFile.
func (s *LogSession) OpenFile(hash string, parent int, path string) (*session.ReadOnlyDiffSession, error) {
	sh, err := s.show(hash)
	if err != nil {
		return nil, err
	}
	return sh.OpenFile(parent, path)
}

// RowCopyChoices lists the copy choices for a file of the listed commit hash.
func (s *LogSession) RowCopyChoices(hash, path string) ([]session.CopyChoice, error) {
	sh, err := s.show(hash)
	if err != nil {
		return nil, err
	}
	return sh.RowCopyChoices(path)
}

// ShowFor returns a new Show session for the listed commit hash, with the
// log's PATH limits: the window double-clicking a commit opens.
func (s *LogSession) ShowFor(hash string) (*ShowSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.listed[hash]
	if !ok {
		return nil, fmt.Errorf("commit %s: not in the list", hash)
	}
	return newShowSession(s.repo, s.commits[i], s.specs), nil
}

// logTitle is a Log window's title: the repository, after the range when
// one other than HEAD (the default) was given.
func logTitle(repo *githistory.Repo, spec string) string {
	if spec == "" || spec == "HEAD" {
		return session.Title(session.KindHistory, repo.Name())
	}
	return session.Title(session.KindHistory, middleEllipsis(spec, nameMax), repo.Name())
}

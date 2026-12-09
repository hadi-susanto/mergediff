package history

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

func TestStartLog(t *testing.T) {
	h := testrepo.History(t)
	s, err := StartLog(h.Dir, "feature..main", []string{"."}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if v := s.View(); v.Mode != session.Log || v.Title != "feature..main · "+filepath.Base(h.Dir)+" · History" {
		t.Errorf("view = %+v", v)
	}
	if info := s.Info(); info.Range != "feature..main" || len(info.Paths) != 0 || info.Limit != 0 {
		t.Errorf("info = %+v", info)
	}
	page, err := s.Commits(0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Commits) != 3 || !page.Done || page.Total != 3 {
		t.Fatalf("page = %+v", page)
	}
	if n, err := s.Count(); n != 3 || err != nil {
		t.Errorf("Count = %d, %v", n, err)
	}
	if s.ExitCode(1, true) != 1 {
		t.Error("ExitCode must pass the code through")
	}
}

func TestStartLogErrors(t *testing.T) {
	h := testrepo.History(t)
	if _, err := StartLog(h.Dir, "main..main", nil, 0); !errors.Is(err, ErrNoCommits) {
		t.Errorf("empty range: %v", err)
	}
	if _, err := StartLog(h.Dir, "", []string{"no/such/path"}, 0); !errors.Is(err, ErrNoCommits) {
		t.Errorf("path no commit touches: %v", err)
	}
	if _, err := StartLog(h.Dir, "nope", nil, 0); !errors.Is(err, gitexec.ErrUnknownRevision) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := StartLog(h.Dir, "", []string{"../out"}, 0); !errors.Is(err, gitexec.ErrOutsideRepo) {
		t.Errorf("outside: %v", err)
	}
	if _, err := StartLog(testrepo.Empty(t), "", nil, 0); !errors.Is(err, githistory.ErrNoCommitsYet) {
		t.Errorf("empty repository: %v", err)
	}
	if _, err := StartLog(t.TempDir(), "", nil, 0); !errors.Is(err, gitexec.ErrNotWorkTree) {
		t.Errorf("not a work tree: %v", err)
	}
}

func TestLogPaging(t *testing.T) {
	h := testrepo.Linear(t, 450)
	s, err := StartLog(h.Dir, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for off := 0; ; off += LogPageSize {
		page, err := s.Commits(off, LogPageSize)
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range page.Commits {
			if want := fmt.Sprintf("Commit %d", 450-off-i); c.Subject != want || seen[c.Hash] {
				t.Fatalf("row %d = %q, want %q", off+i, c.Subject, want)
			}
			seen[c.Hash] = true
		}
		if page.Done {
			if page.Total != 450 || off+len(page.Commits) != 450 {
				t.Fatalf("last page at %d: %d rows, total %d", off, len(page.Commits), page.Total)
			}
			break
		}
	}
	if n, _ := s.Count(); n != 450 {
		t.Errorf("Count = %d", n)
	}

	lim, err := StartLog(h.Dir, "", nil, 5)
	if err != nil {
		t.Fatal(err)
	}
	page, err := lim.Commits(0, LogPageSize)
	if err != nil || len(page.Commits) != 5 || !page.Done || page.Total != 5 {
		t.Fatalf("-n 5: %d rows, done %v, total %d, %v", len(page.Commits), page.Done, page.Total, err)
	}
	if n, _ := lim.Count(); n != 5 {
		t.Errorf("-n 5: Count = %d", n)
	}

	big, err := StartLog(h.Dir, "", nil, 300)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := big.Count(); n != 300 {
		t.Errorf("-n 300: Count = %d", n)
	}
	if page, _ := big.Commits(250, 200); len(page.Commits) != 50 || !page.Done || page.Total != 300 {
		t.Errorf("-n 300 from 250: %d rows, done %v, total %d", len(page.Commits), page.Done, page.Total)
	}
	if _, err := big.Commits(-1, 3); err == nil {
		t.Error("a negative offset must fail")
	}
}

func TestLogCommitAndFiles(t *testing.T) {
	h := testrepo.History(t)
	s, err := StartLog(h.Dir, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Commits(0, LogPageSize); err != nil {
		t.Fatal(err)
	}
	change := h.Commit["change"]
	v, err := s.Commit(change)
	if err != nil || v.Subject != "Rework the cart" {
		t.Fatalf("Commit = %+v, %v", v, err)
	}
	files, err := s.Changes(change, 0)
	if err != nil || len(files) != 8 {
		t.Fatalf("Changes = %d files, %v", len(files), err)
	}
	d, err := s.OpenFile(change, 0, "README.md")
	if err != nil {
		t.Fatal(err)
	}
	if d.View().Text.RightLabel != "README.md · "+change[:7] {
		t.Errorf("right label = %q", d.View().Text.RightLabel)
	}
	if c, err := s.RowCopyChoices(change, "README.md"); err != nil || len(c) != 3 {
		t.Errorf("RowCopyChoices = %v, %v", c, err)
	}
	m, err := s.Changes(h.Commit["merge"], 1)
	if err != nil || len(m) != 1 || m[0].Path != "main.txt" {
		t.Errorf("merge against parent 2 = %+v, %v", m, err)
	}
	sh, err := s.ShowFor(change)
	if err != nil {
		t.Fatal(err)
	}
	if sh.View().Mode != session.Show || sh == s.shows[change] {
		t.Error("ShowFor must be a new Show session")
	}

	// Only listed commits can be asked for.
	tree := h.Git("rev-parse", "HEAD^{tree}")
	for _, hash := range []string{tree, "HEAD", "main", ""} {
		if _, err := s.Commit(hash); err == nil {
			t.Errorf("Commit(%q): want an error", hash)
		}
		if _, err := s.ShowFor(hash); err == nil {
			t.Errorf("ShowFor(%q): want an error", hash)
		}
	}
}

func TestLogShowCacheAndRefresh(t *testing.T) {
	h := testrepo.Linear(t, 80)
	s, err := StartLog(h.Dir, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 80; i++ {
		if _, err := s.Changes(h.Commit[fmt.Sprintf("c%d", i)], 0); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.shows) != logShowCache || len(s.recent) != logShowCache {
		t.Errorf("cache holds %d (%d recent), want %d", len(s.shows), len(s.recent), logShowCache)
	}
	if _, ok := s.shows[h.Commit["c1"]]; ok {
		t.Error("the least recently used commit must be dropped")
	}

	h.Git("commit", "-q", "--allow-empty", "-m", "Later")
	page, _ := s.Commits(0, 1)
	if page.Commits[0].Subject != "Commit 80" {
		t.Fatalf("before F5: %q", page.Commits[0].Subject)
	}
	if err := s.Refresh(); err != nil {
		t.Fatal(err)
	}
	page, _ = s.Commits(0, 1)
	if page.Commits[0].Subject != "Later" || len(s.shows) != 0 {
		t.Errorf("after F5: %q, %d cached", page.Commits[0].Subject, len(s.shows))
	}
	if n, _ := s.Count(); n != 81 {
		t.Errorf("Count after F5 = %d", n)
	}
}

func TestLogTitle(t *testing.T) {
	h := testrepo.History(t)
	repo := filepath.Base(h.Dir)
	for spec, want := range map[string]string{
		"":              repo + " · History",
		"HEAD":          repo + " · History",
		"feature..main": "feature..main · " + repo + " · History",
	} {
		s, err := StartLog(h.Dir, spec, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := s.View().Title; got != want {
			t.Errorf("log %q: title %q, want %q", spec, got, want)
		}
		s.Close()
	}
}

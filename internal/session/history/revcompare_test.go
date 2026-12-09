package history

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

func paths(files []FileChange) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	sort.Strings(out)
	return out
}

func TestStartRevCompare(t *testing.T) {
	h := testrepo.History(t)
	s, err := StartRevCompare(h.Dir, "v1", "main", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if v := s.View(); v.Mode != session.RevCompare || v.Title != "v1 ↔ main · "+filepath.Base(h.Dir)+" · Compare" {
		t.Errorf("view = %+v", v)
	}
	if got := strings.Join(paths(s.Changes()), " "); got != "feature.txt main.txt" {
		t.Errorf("files = %s", got)
	}
	counts, err := s.Counts()
	if err != nil || counts != (RevCounts{Ahead: 4, Behind: 0, Known: true}) {
		t.Errorf("Counts = %+v, %v", counts, err)
	}
	info := s.Info()
	short := func(n string) string { return h.Commit[n][:7] }
	if info.A.Label != "v1 ("+short("change")+")" || info.B.Label != "main ("+short("empty")+")" || info.Base != nil || info.ThreeDot {
		t.Errorf("info = %+v", info)
	}
	if !info.Counts.Known || info.AheadRange != "v1..main" || info.BehindRange != "main..v1" {
		t.Errorf("info counts = %+v, ranges %q %q", info.Counts, info.AheadRange, info.BehindRange)
	}
	if s.ExitCode(1, true) != 1 {
		t.Error("ExitCode must pass the code through")
	}
}

func TestRevCompareAgainstHEADAndIdentical(t *testing.T) {
	h := testrepo.History(t)
	s, err := StartRevCompare(h.Dir, "HEAD", "", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.Changes()); n != 0 {
		t.Errorf("HEAD against HEAD: %d files", n)
	}
	// merge and empty: two commits with one tree.
	s, err = StartRevCompare(h.Dir, h.Commit["merge"], "HEAD", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(s.Changes()); n != 0 {
		t.Errorf("same tree: %d files", n)
	}
	counts, _ := s.Counts()
	if counts.Ahead != 1 || counts.Behind != 0 {
		t.Errorf("same tree: counts %+v, want 1, 0", counts)
	}
	if info := s.Info(); info.A.Label != h.Commit["merge"][:7] {
		t.Errorf("a hash shows once: %q", info.A.Label)
	}
}

func TestRevCompareThreeDot(t *testing.T) {
	h := testrepo.CrissCross(t)
	s, err := StartRevCompare(h.Dir, "left", "right", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	info := s.Info()
	if info.Base == nil || !info.MultipleBases || !info.ThreeDot || !strings.HasPrefix(info.Base.Label, "merge-base (") {
		t.Fatalf("info = %+v", info)
	}
	base := h.Git("merge-base", "left", "right")
	want := strings.Fields(h.Git("diff", "--name-only", base, "right"))
	sort.Strings(want)
	if got := paths(s.Changes()); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("files = %v, want %v", got, want)
	}
	d, err := s.OpenFile("b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if v := d.View(); v.Text.LeftLabel != "absent" || v.Text.RightLabel != "b.txt · right ("+h.Commit["r2"][:7]+")" ||
		v.Title != "b.txt @ left ↔ right · Diff" {
		t.Errorf("file view: %q %q %q", v.Text.LeftLabel, v.Text.RightLabel, v.Title)
	}
	if _, err := StartRevCompare(h.Dir, "main", "other", true, nil); !errors.Is(err, githistory.ErrNoMergeBase) {
		t.Errorf("unrelated: %v", err)
	}
}

func TestRevCompareOpenFileAndCopy(t *testing.T) {
	h := testrepo.History(t)
	s, err := StartRevCompare(h.Dir, h.Commit["root"], "v1", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.OpenFile("src/Checkout.java")
	if err != nil {
		t.Fatal(err)
	}
	root, change := h.Commit["root"][:7], h.Commit["change"][:7]
	v := d.View()
	if v.Text.LeftLabel != "Cart.java · "+root || v.Text.RightLabel != "Checkout.java · v1 ("+change+")" {
		t.Errorf("labels %q %q", v.Text.LeftLabel, v.Text.RightLabel)
	}
	if v.Paths[0] != root+":src/Cart.java" || v.Paths[1] != change+":src/Checkout.java" {
		t.Errorf("tooltips %v", v.Paths)
	}
	if _, err := s.OpenFile("data.bin"); !errors.Is(err, session.ErrCannotOpen) {
		t.Errorf("binary: %v", err)
	}
	if _, err := s.OpenFile("nope.txt"); err == nil {
		t.Error("an unlisted file opened")
	}
	cs, err := s.RowCopyChoices("README.md")
	if err != nil || cs[2].Text != change+":README.md" {
		t.Errorf("copy = %+v, %v", cs, err)
	}
	if _, err := s.RowCopyChoices("nope.txt"); err == nil {
		t.Error("copy of an unlisted file")
	}
}

func TestRevCompareLogAndReload(t *testing.T) {
	h := testrepo.History(t)
	s, err := StartRevCompare(h.Dir, "feature", "main", false, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	for which, want := range map[string]string{"ahead": "feature..main", "behind": "main..feature"} {
		spec, err := s.LogRange(which)
		if err != nil || spec != want {
			t.Errorf("LogRange(%s) = %q, %v", which, spec, err)
		}
		l, err := s.LogFor(spec)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := l.Count()
		counts, _ := s.Counts()
		if (which == "ahead" && n != counts.Ahead) || (which == "behind" && n != counts.Behind) {
			t.Errorf("%s: log counts %d, compare %+v", which, n, counts)
		}
	}
	if _, err := s.LogRange("sideways"); err == nil {
		t.Error("LogRange(sideways)")
	}
	if _, err := s.LogFor("v1..main"); err == nil {
		t.Error("LogFor a range of no count")
	}

	before := len(s.Changes())
	h.Git("branch", "-f", "feature", "main")
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	if n := len(s.Changes()); n == before || n != 0 {
		t.Errorf("after moving feature: %d files (was %d)", n, before)
	}
	if counts, _ := s.Counts(); counts.Ahead != 0 || counts.Behind != 0 {
		t.Errorf("after moving feature: %+v", counts)
	}
}

func TestStartRevCompareErrors(t *testing.T) {
	h := testrepo.History(t)
	if _, err := StartRevCompare(h.Dir, "nope", "main", false, nil); !errors.Is(err, gitexec.ErrUnknownRevision) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := StartRevCompare(testrepo.Empty(t), "", "", false, nil); !errors.Is(err, githistory.ErrNoCommitsYet) {
		t.Errorf("unborn: %v", err)
	}
	if _, err := StartRevCompare(t.TempDir(), "a", "b", false, nil); !errors.Is(err, gitexec.ErrNotWorkTree) {
		t.Errorf("no repository: %v", err)
	}
}

func TestRevLabel(t *testing.T) {
	c := githistory.Commit{Hash: "3f2a1b9c0000000000000000000000000000abcd", Short: "3f2a1b9"}
	for name, want := range map[string]string{
		"main":                  "main (3f2a1b9)",
		"3f2a":                  "3f2a1b9",
		"3F2A1B9C":              "3f2a1b9",
		"3f2":                   "3f2 (3f2a1b9)",
		"beef":                  "beef (3f2a1b9)",
		strings.Repeat("x", 41): strings.Repeat("x", 20) + "…" + strings.Repeat("x", 19) + " (3f2a1b9)",
		strings.Repeat("y", 40): strings.Repeat("y", 40) + " (3f2a1b9)",
	} {
		if got := revLabel(name, c); got != want {
			t.Errorf("revLabel(%q) = %q, want %q", name, got, want)
		}
	}
}

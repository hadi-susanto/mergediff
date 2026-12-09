package history

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/session"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

func startShow(t *testing.T, rev string, paths ...string) (*ShowSession, *testrepo.HistoryRepo) {
	t.Helper()
	h := testrepo.History(t)
	s, err := StartShow(h.Dir, rev, paths)
	if err != nil {
		t.Fatal(err)
	}
	return s, h
}

func TestStartShowErrors(t *testing.T) {
	h := testrepo.History(t)
	if _, err := StartShow(h.Dir, "nope", nil); !errors.Is(err, gitexec.ErrUnknownRevision) {
		t.Errorf("unknown revision: %v", err)
	}
	if _, err := StartShow(h.Dir, "", []string{"../elsewhere"}); !errors.Is(err, gitexec.ErrOutsideRepo) {
		t.Errorf("path outside: %v", err)
	}
	if _, err := StartShow(t.TempDir(), "", nil); !errors.Is(err, gitexec.ErrNotWorkTree) {
		t.Errorf("not a work tree: %v", err)
	}
}

func TestShowView(t *testing.T) {
	s, h := startShow(t, "")
	v := s.View()
	if v.Mode != session.Show || v.Title != h.Commit["empty"][:7]+" · "+filepath.Base(h.Dir)+" · Commit" || len(v.Paths) != 1 {
		t.Errorf("View = %+v", v)
	}
	if code := s.ExitCode(0, false); code != 0 {
		t.Errorf("ExitCode = %d", code)
	}
}

func TestShowCommit(t *testing.T) {
	s, _ := startShow(t, h2("merge"))
	c, err := s.Commit()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Merge || len(c.Parents) != 2 || c.Subject != "Merge branch 'feature'" || c.Message != c.Subject {
		t.Errorf("commit = %+v", c)
	}
	if c.Parents[0].Subject != "Work on main" || c.Parents[1].Subject != "Add the feature" {
		t.Errorf("parents = %+v", c.Parents)
	}
	if c.Date == "" || c.Refs == nil || c.Parents[0].Refs == nil {
		t.Errorf("date %q refs %v", c.Date, c.Refs)
	}
}

// h2 is a revision name that History's commits can be reached by.
func h2(name string) string {
	return map[string]string{"merge": "HEAD~1", "change": "v1", "root": "HEAD~4", "empty": "HEAD"}[name]
}

func TestShowChanges(t *testing.T) {
	s, _ := startShow(t, h2("change"))
	files, err := s.Changes(0)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]FileChange{}
	for _, f := range files {
		by[f.Path] = f
	}
	for path, want := range map[string]string{
		"README.md": "modified", "docs/new.txt": "added", "legacy/Old.java": "deleted", "src/Checkout.java": "renamed",
	} {
		if by[path].Status != want || by[path].Blocked != "" {
			t.Errorf("%s = %+v, want %s, not blocked", path, by[path], want)
		}
	}
	if by["src/Checkout.java"].OldPath != "src/Cart.java" || by["src/Checkout.java"].Score == 0 {
		t.Errorf("rename = %+v", by["src/Checkout.java"])
	}
	if by["data.bin"].Blocked != "binary" || by["vendor/lib"].Blocked != "submodule" {
		t.Errorf("blocked: data.bin %q, vendor/lib %q", by["data.bin"].Blocked, by["vendor/lib"].Blocked)
	}
	if runtime.GOOS != "windows" && by["link"].Blocked != "symlink" {
		t.Errorf("link blocked = %q", by["link"].Blocked)
	}
	if rs := by["run.sh"]; !rs.ModeOnly || rs.OldMode != "100644" || rs.Mode != "100755" || rs.Blocked != "" {
		t.Errorf("run.sh = %+v", rs)
	}
	if _, err := s.Changes(1); err == nil {
		t.Error("Changes(1) of a one-parent commit: want an error")
	}
	if _, err := s.Changes(-1); err == nil {
		t.Error("Changes(-1): want an error")
	}
}

func TestShowChangesOfAMerge(t *testing.T) {
	s, _ := startShow(t, h2("merge"))
	for parent, want := range []string{"feature.txt", "main.txt"} {
		files, err := s.Changes(parent)
		if err != nil || len(files) != 1 || files[0].Path != want {
			t.Errorf("parent %d: %+v, %v; want %s", parent+1, files, err, want)
		}
	}
}

func TestShowRootCommitAndEmpty(t *testing.T) {
	s, _ := startShow(t, h2("root"))
	files, err := s.Changes(0)
	if err != nil || len(files) != 7 {
		t.Fatalf("root: %d files, %v; want 7", len(files), err)
	}
	for _, f := range files {
		if f.Status != "added" {
			t.Errorf("root file %+v, want added", f)
		}
	}
	// The root commit has one "parent": the empty tree.
	d, err := s.OpenFile(0, "README.md")
	if err != nil || d.View().Text.Left != "" || d.View().Text.LeftLabel != "absent" {
		t.Errorf("root README.md left = %+v, %v", d.View().Text, err)
	}

	e, _ := startShow(t, h2("empty"))
	if files, err := e.Changes(0); err != nil || files == nil || len(files) != 0 {
		t.Errorf("empty commit: %v, %v; want an empty list", files, err)
	}
}

func TestShowPathLimit(t *testing.T) {
	s, _ := startShow(t, h2("change"), "src")
	files, err := s.Changes(0)
	if err != nil || len(files) != 1 || files[0].Path != "src/Checkout.java" {
		t.Errorf("limited to src: %+v, %v", files, err)
	}
}

func TestShowOpenFile(t *testing.T) {
	s, h := startShow(t, h2("change"))

	d, err := s.OpenFile(0, "README.md")
	if err != nil {
		t.Fatal(err)
	}
	v := d.View()
	if v.Mode != session.Diff || v.Title != "README.md @ "+h.Commit["change"][:7]+" · Diff" {
		t.Errorf("view = %+v", v)
	}
	tx := v.Text
	if tx.Left != "# shop\n" || tx.Right != "# shop\n\nA small shop.\n" || tx.Editable {
		t.Errorf("texts = %q / %q editable %v", tx.Left, tx.Right, tx.Editable)
	}
	if tx.LeftLabel != "README.md · "+h.Commit["root"][:7] || tx.RightLabel != "README.md · "+h.Commit["change"][:7] {
		t.Errorf("labels = %q / %q", tx.LeftLabel, tx.RightLabel)
	}
	if tx.Language != "markdown" {
		t.Errorf("language = %q", tx.Language)
	}
	if _, ok := session.Session(d).(interface {
		SaveSide(string, string, bool) error
	}); ok {
		t.Error("a commit's file has SaveSide")
	}

	// A rename: the left pane is the old file.
	d, err = s.OpenFile(0, "src/Checkout.java")
	if err != nil {
		t.Fatal(err)
	}
	tx = d.View().Text
	if tx.LeftLabel != "Cart.java · "+h.Commit["root"][:7] || tx.RightLabel != "Checkout.java · "+h.Commit["change"][:7] {
		t.Errorf("rename labels = %q / %q", tx.LeftLabel, tx.RightLabel)
	}
	if got := d.View().Paths; got[0] != h.Commit["root"][:7]+":src/Cart.java" || got[1] != h.Commit["change"][:7]+":src/Checkout.java" {
		t.Errorf("rename paths = %v", got)
	}

	// Added and deleted files have an absent side.
	d, err = s.OpenFile(0, "docs/new.txt")
	if err != nil || d.View().Text.Left != "" || d.View().Text.LeftLabel != "absent" || d.View().Text.Right != "new\n" {
		t.Errorf("added: %+v, %v", d, err)
	}
	d, err = s.OpenFile(0, "legacy/Old.java")
	if err != nil || d.View().Text.Right != "" || d.View().Text.RightLabel != "absent" || d.View().Text.Left != "old\n" {
		t.Errorf("deleted: %+v, %v", d, err)
	}

	// Blocked and unknown files.
	for _, p := range []string{"data.bin", "vendor/lib"} {
		if _, err := s.OpenFile(0, p); !errors.Is(err, session.ErrCannotOpen) {
			t.Errorf("OpenFile(%s) = %v, want ErrCannotOpen", p, err)
		}
	}
	if _, err := s.OpenFile(0, "not/changed.txt"); err == nil {
		t.Error("OpenFile of an unchanged file: want an error")
	}
}

func TestShowOpenFileNotUTF8(t *testing.T) {
	h := testrepo.History(t)
	if err := os.WriteFile(h.Dir+"/latin.txt", []byte("caf\xe9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.Git("add", "latin.txt")
	h.Git("commit", "-q", "-m", "latin")
	s, err := StartShow(h.Dir, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenFile(0, "latin.txt"); !errors.Is(err, textio.ErrNotUTF8) {
		t.Errorf("OpenFile = %v, want ErrNotUTF8", err)
	}
}

func TestShowCopyChoices(t *testing.T) {
	s, h := startShow(t, h2("change"))
	d, err := s.OpenFile(0, "src/Checkout.java")
	if err != nil {
		t.Fatal(err)
	}
	left, err := d.CopyChoices(session.SideLeft)
	if err != nil {
		t.Fatal(err)
	}
	want := []session.CopyChoice{
		{Kind: session.CopyName, Label: "File name", Text: "Cart.java"},
		{Kind: session.CopyRepo, Label: "Path from repository root", Text: "src/Cart.java"},
		{Kind: session.CopyRevision, Label: "Path at revision", Text: h.Commit["root"][:7] + ":src/Cart.java"},
	}
	if !equalChoices(left, want) {
		t.Errorf("left = %+v, want %+v", left, want)
	}
	right, _ := d.CopyChoices(session.SideRight)
	if len(right) != 3 || right[2].Text != h.Commit["change"][:7]+":src/Checkout.java" {
		t.Errorf("right = %+v", right)
	}

	// An absent side keeps the name and disables the rest, with a reason.
	const missing = "the file does not exist on this side"
	d, _ = s.OpenFile(0, "docs/new.txt")
	left, _ = d.CopyChoices(session.SideLeft)
	if len(left) != 3 || left[0].Text != "new.txt" || left[1].Reason != missing || left[2].Reason != missing {
		t.Errorf("absent left = %+v", left)
	}

	row, err := s.RowCopyChoices("src/Checkout.java")
	if err != nil || len(row) != 3 || row[1].Text != "src/Checkout.java" || row[2].Text != h.Commit["change"][:7]+":src/Checkout.java" {
		t.Errorf("row = %+v, %v", row, err)
	}
	if _, err := s.RowCopyChoices("nope"); err == nil {
		t.Error("RowCopyChoices of an unlisted file: want an error")
	}
}

func equalChoices(a, b []session.CopyChoice) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

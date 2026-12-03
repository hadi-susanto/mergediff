package session

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/dirdiff"
)

func TestCommonRel(t *testing.T) {
	sep := string(filepath.Separator)
	abs := func(parts ...string) string { return sep + filepath.Join(parts...) }
	for _, tc := range []struct {
		a, b     string
		ra, rb   string
		ok       bool
		describe string
	}{
		{abs("mnt", "data", "temp", "path-a", "file-a.txt"), abs("mnt", "data", "temp", "path-b", "other-file.txt"),
			"path-a/file-a.txt", "path-b/other-file.txt", true, "the example from the spec"},
		{abs("a", "bc", "x.txt"), abs("a", "b", "x.txt"), "bc/x.txt", "b/x.txt", true, "whole elements, not characters"},
		{abs("a", "x.txt"), abs("a", "sub", "deep", "y.txt"), "x.txt", "sub/deep/y.txt", true, "different depths"},
		{abs("a", "x.txt"), abs("a", "y.txt"), "x.txt", "y.txt", true, "same folder"},
		{abs("tmp", "x.txt"), abs("home", "x.txt"), "", "", false, "only the root in common"},
		{abs("x.txt"), abs("y.txt"), "", "", false, "both in the root"},
		{abs("a", "x.txt"), abs("a", "x.txt"), "", "", false, "the same file"},
	} {
		ra, rb, ok := commonRel(tc.a, tc.b)
		if ra != tc.ra || rb != tc.rb || ok != tc.ok {
			t.Errorf("%s: commonRel(%q, %q) = %q, %q, %v; want %q, %q, %v", tc.describe, tc.a, tc.b, ra, rb, ok, tc.ra, tc.rb, tc.ok)
		}
	}
	if runtime.GOOS == "windows" {
		if _, _, ok := commonRel(`C:\a\x.txt`, `D:\a\x.txt`); ok {
			t.Error("different volumes have no common folder")
		}
	}
}

func TestRepoRel(t *testing.T) {
	dir := realPath(t.TempDir())
	repo := filepath.Join(dir, "repo")
	worktree := filepath.Join(dir, "worktree")
	mkdirs(t, filepath.Join(repo, ".git"), filepath.Join(repo, "src", "pkg"), filepath.Join(worktree, "sub"), filepath.Join(dir, "plain"))
	write(t, worktree, ".git", "gitdir: ../repo/.git/worktrees/w\n") // a worktree's .git is a file
	for _, tc := range []struct {
		path string
		want string
		ok   bool
	}{
		{filepath.Join(repo, "src", "pkg", "a.go"), "src/pkg/a.go", true},
		{filepath.Join(repo, "top.txt"), "top.txt", true},
		{filepath.Join(worktree, "sub", "b.txt"), "sub/b.txt", true},
		{filepath.Join(dir, "plain", "c.txt"), "", false},
	} {
		got, ok := repoRel(tc.path)
		if got != tc.want || ok != tc.ok {
			t.Errorf("repoRel(%q) = %q, %v; want %q, %v", tc.path, got, ok, tc.want, tc.ok)
		}
	}
}

func TestRealPath(t *testing.T) {
	dir := realPath(t.TempDir())
	target := write(t, dir, "target.txt", "x\n")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	if got := realPath(link); got != target {
		t.Errorf("realPath(link) = %q, want %q", got, target)
	}
	gone := filepath.Join(dir, "gone.txt")
	if got := realPath(gone); got != gone {
		t.Errorf("realPath of a missing file = %q, want it unchanged", got)
	}
}

// choicesText summarises choices as "kind=text" or "kind!reason".
func choicesText(cs []CopyChoice) []string {
	var out []string
	for _, c := range cs {
		if c.Text != "" {
			out = append(out, c.Kind+"="+c.Text)
		} else {
			out = append(out, c.Kind+"!"+c.Reason)
		}
		if c.Label == "" {
			out = append(out, c.Kind+" has no label")
		}
	}
	return out
}

func TestDiffCopyChoices(t *testing.T) {
	dir := realPath(t.TempDir())
	repo := filepath.Join(dir, "repo")
	mkdirs(t, filepath.Join(repo, ".git"), filepath.Join(repo, "path-a"), filepath.Join(repo, "path-b"))
	a := write(t, filepath.Join(repo, "path-a"), "file-a.txt", "a\n")
	b := write(t, filepath.Join(repo, "path-b"), "other-file.txt", "b\n")
	s, err := LoadDiff(a, b)
	if err != nil {
		t.Fatal(err)
	}
	check := func(side string, want ...string) {
		t.Helper()
		cs, err := s.CopyChoices(side)
		if err != nil {
			t.Fatal(err)
		}
		if got := choicesText(cs); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", side, got, want)
		}
	}
	check("left", "name=file-a.txt", "common=path-a/file-a.txt", "repo=path-a/file-a.txt", "full="+a)
	check("right", "name=other-file.txt", "common=path-b/other-file.txt", "repo=path-b/other-file.txt", "full="+b)
	if _, err := s.CopyChoices("result"); err == nil {
		t.Error("a diff has no result pane")
	}

	// Load switches the pane's file; outside the repository the
	// repository choice is disabled.
	outside := write(t, dir, "outside.txt", "c\n")
	if _, err := s.OpenSide("left", outside); err != nil {
		t.Fatal(err)
	}
	check("left", "name=outside.txt", "common=outside.txt", "repo!"+reasonNoRepo, "full="+outside)
	check("right", "name=other-file.txt", "common=repo/path-b/other-file.txt", "repo=path-b/other-file.txt", "full="+b)

	// The same file on both sides has no common folder.
	same, err := LoadDiff(a, a)
	if err != nil {
		t.Fatal(err)
	}
	cs, _ := same.CopyChoices("left")
	if got := choicesText(cs)[1]; got != "common!"+reasonSameFile {
		t.Errorf("same file: %q", got)
	}
}

func TestDiffCopyChoicesResolveSymlinks(t *testing.T) {
	dir := realPath(t.TempDir())
	repo := filepath.Join(dir, "repo")
	mkdirs(t, filepath.Join(repo, ".git"), filepath.Join(repo, "src"), filepath.Join(dir, "tmp"))
	target := write(t, filepath.Join(repo, "src"), "f.go", "package f\n")
	link := filepath.Join(dir, "tmp", "f.go")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	other := write(t, filepath.Join(dir, "tmp"), "g.go", "package g\n")
	s, err := LoadDiff(other, link)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := s.CopyChoices("right")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"name=f.go", "common=repo/src/f.go", "repo=src/f.go", "full=" + target}
	if got := choicesText(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("a link into a working tree:\n got %q\nwant %q", got, want)
	}
}

func TestDirEntryCopyChoices(t *testing.T) {
	dir := realPath(t.TempDir())
	left, right := filepath.Join(dir, "left"), filepath.Join(dir, "right")
	mkdirs(t, filepath.Join(left, "sub"), filepath.Join(right, "sub"))
	write(t, filepath.Join(left, "sub"), "f.txt", "one\n")
	r := write(t, filepath.Join(right, "sub"), "f.txt", "two\n")
	write(t, filepath.Join(right, "sub"), "new.txt", "new\n")
	s, err := StartDirDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Entry("sub/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	cs, _ := d.CopyChoices("right")
	want := []string{"name=f.txt", "common=sub/f.txt", "repo!" + reasonNoRepo, "full=" + r}
	if got := choicesText(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("entry: common folder is the entry path:\n got %q\nwant %q", got, want)
	}

	// A side missing from the comparison: its name and entry path only.
	added, err := s.Entry("sub/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	cs, _ = added.CopyChoices("left")
	want = []string{"name=new.txt", "common=sub/new.txt", "repo!" + reasonMissing, "full!" + reasonMissing}
	if got := choicesText(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("missing side:\n got %q\nwant %q", got, want)
	}

	// After Load the window no longer shows the entry: the general rule.
	other := write(t, dir, "other.txt", "x\n")
	if _, err := d.OpenSide("left", other); err != nil {
		t.Fatal(err)
	}
	cs, _ = d.CopyChoices("right")
	if got := choicesText(cs)[1]; got != "common=right/sub/f.txt" {
		t.Errorf("untied entry: common = %q, want right/sub/f.txt", got)
	}
}

func TestMergeCopyChoices(t *testing.T) {
	dir := realPath(t.TempDir())
	mkdirs(t, filepath.Join(dir, ".git"), filepath.Join(dir, "pkg"))
	base := write(t, dir, "base", "a\n")
	out := filepath.Join(dir, "pkg", "main.go")
	s, err := LoadMerge(base, base, base, out, false)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := s.CopyChoices("result")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"name=main.go", "repo=pkg/main.go", "full=" + out}
	if got := choicesText(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("merge result (no common folder):\n got %q\nwant %q", got, want)
	}
	for _, pane := range []string{"left", "right", "local"} {
		if _, err := s.CopyChoices(pane); err == nil || !strings.Contains(err.Error(), pane) {
			t.Errorf("CopyChoices(%q) = %v, want an error naming the pane", pane, err)
		}
	}
}

func TestShowChangesCopyChoices(t *testing.T) {
	dir := conflictRepo(t, map[string][3]string{"theirs-deleted.txt": {"base\n", "base mine\n", gone}})
	s, err := StartResolve(dir, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Changes("theirs-deleted.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range []string{"left", "right"} {
		cs, err := d.CopyChoices(side)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"name=theirs-deleted.txt", "repo=theirs-deleted.txt", "full=" + realPath(filepath.Join(dir, "theirs-deleted.txt"))}
		if got := choicesText(cs); !reflect.DeepEqual(got, want) {
			t.Errorf("Show changes %s (no common folder):\n got %q\nwant %q", side, got, want)
		}
	}
}

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEntryChoices(t *testing.T) {
	dir := realPath(t.TempDir())
	repo := filepath.Join(dir, "repo")
	mkdirs(t, filepath.Join(repo, ".git"), filepath.Join(repo, "src"), filepath.Join(dir, "tmp", "src"), filepath.Join(dir, "plain", "src"))
	inRepo := write(t, filepath.Join(repo, "src"), "f.go", "package f\n")
	tmp := write(t, filepath.Join(dir, "tmp", "src"), "f.go", "package f // old\n")
	plain := write(t, filepath.Join(dir, "plain", "src"), "f.go", "package f // plain\n")
	link := filepath.Join(dir, "tmp", "src", "link.go")
	if err := os.Symlink(inRepo, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	tests := []struct {
		name string
		e    dirdiff.Entry
		want []string
	}{
		{"right side in a working tree (git difftool -d: a symlink)",
			dirdiff.Entry{Path: "src/f.go", Left: tmp, Right: link},
			[]string{"name=f.go", "entry=src/f.go", "repo=src/f.go", "left=" + tmp, "right=" + inRepo}},
		{"the right side is preferred for the repository",
			dirdiff.Entry{Path: "src/f.go", Left: plain, Right: inRepo},
			[]string{"name=f.go", "entry=src/f.go", "repo=src/f.go", "left=" + plain, "right=" + inRepo}},
		{"the left side when the right is not in a repository",
			dirdiff.Entry{Path: "src/f.go", Left: inRepo, Right: plain},
			[]string{"name=f.go", "entry=src/f.go", "repo=src/f.go", "left=" + inRepo, "right=" + plain}},
		{"deleted: no right file",
			dirdiff.Entry{Path: "src/f.go", Left: tmp},
			[]string{"name=f.go", "entry=src/f.go", "repo!" + reasonNoRepo, "left=" + tmp, "right!" + reasonMissing}},
		{"added in a repository: no left file",
			dirdiff.Entry{Path: "src/f.go", Right: inRepo},
			[]string{"name=f.go", "entry=src/f.go", "repo=src/f.go", "left!" + reasonMissing, "right=" + inRepo}},
	}
	for _, tt := range tests {
		if got := choicesText(entryChoices(tt.e)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

func TestDirDiffRowCopyChoices(t *testing.T) {
	dir := realPath(t.TempDir())
	left, right := filepath.Join(dir, "left"), filepath.Join(dir, "right")
	mkdirs(t, filepath.Join(left, "sub"), filepath.Join(right, "sub"))
	l := write(t, filepath.Join(left, "sub"), "f.txt", "one\n")
	r := write(t, filepath.Join(right, "sub"), "f.txt", "two\n")
	s, err := StartDirDiff(left, right)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := s.RowCopyChoices("sub/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"name=f.txt", "entry=sub/f.txt", "repo!" + reasonNoRepo, "left=" + l, "right=" + r}
	if got := choicesText(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("RowCopyChoices:\n got %q\nwant %q", got, want)
	}
	if _, err := s.RowCopyChoices("sub/none.txt"); err == nil {
		t.Error("an unknown path: no error")
	}
}

func TestResolveRowCopyChoices(t *testing.T) {
	dir := conflictRepo(t, map[string][3]string{
		"sub/both.txt":      {"base\n", "mine\n", "theirs\n"},
		"yours-deleted.txt": {"base\n", gone, "base theirs\n"},
	})
	s, err := StartResolve(dir, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	top := s.View().Paths[0]
	cs, err := s.RowCopyChoices("sub/both.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"name=both.txt", "repo=sub/both.txt", "full=" + filepath.Join(top, "sub", "both.txt")}
	if got := choicesText(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("text conflict:\n got %q\nwant %q", got, want)
	}

	// Deleted on disk (a modify/delete file removed by hand): the
	// working-tree path all the same.
	if err := os.Remove(filepath.Join(top, "yours-deleted.txt")); err != nil {
		t.Fatal(err)
	}
	cs, err = s.RowCopyChoices("yours-deleted.txt")
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"name=yours-deleted.txt", "repo=yours-deleted.txt", "full=" + filepath.Join(top, "yours-deleted.txt")}
	if got := choicesText(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("deleted on disk:\n got %q\nwant %q", got, want)
	}
	if _, err := s.RowCopyChoices("none.txt"); err == nil {
		t.Error("an unknown path: no error")
	}
}

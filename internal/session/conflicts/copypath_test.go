package conflicts

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
)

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
		want := []string{"name=theirs-deleted.txt", "repo=theirs-deleted.txt", "full=" + evalSymlinks(t, filepath.Join(dir, "theirs-deleted.txt"))}
		if got := choicesText(cs); !reflect.DeepEqual(got, want) {
			t.Errorf("Show changes %s (no common folder):\n got %q\nwant %q", side, got, want)
		}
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

// choicesText summarises choices as "kind=text" or "kind!reason".
func choicesText(cs []session.CopyChoice) []string {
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

// evalSymlinks is p with symlinks resolved, as copy choices give it.
func evalSymlinks(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

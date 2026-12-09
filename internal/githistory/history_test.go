package githistory

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

func open(t *testing.T) (*Repo, *testrepo.HistoryRepo) {
	t.Helper()
	h := testrepo.History(t)
	r, err := Open(h.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, h
}

func TestResolve(t *testing.T) {
	r, h := open(t)

	c, err := r.Resolve("main")
	if err != nil {
		t.Fatal(err)
	}
	if c.Hash != h.Commit["empty"] || c.Short != c.Hash[:7] || c.Subject != "Nothing changed" {
		t.Errorf("main = %+v", c)
	}
	if c.Author != "t" || c.Email != "t@example.invalid" || c.Date.IsZero() {
		t.Errorf("main author/date = %q %q %v", c.Author, c.Email, c.Date)
	}
	if want := []Ref{{"main", RefHead}}; !hasRefs(c.Refs, want...) {
		t.Errorf("main refs = %v, want to include %v", c.Refs, want)
	}

	m, err := r.Resolve(h.Commit["merge"])
	if err != nil {
		t.Fatal(err)
	}
	if !m.IsMerge() || !reflect.DeepEqual(m.Parents, []string{h.Commit["main2"], h.Commit["feat"]}) {
		t.Errorf("merge parents = %v", m.Parents)
	}

	tag, err := r.Resolve("v1") // an annotated tag resolves to its commit
	if err != nil {
		t.Fatal(err)
	}
	if tag.Hash != h.Commit["change"] || !hasRefs(tag.Refs, Ref{"v1", RefTag}) {
		t.Errorf("v1 = %s %v", tag.Hash, tag.Refs)
	}

	root, err := r.Resolve("HEAD~4")
	if err != nil || root.Hash != h.Commit["root"] || len(root.Parents) != 0 {
		t.Errorf("root = %+v, %v", root, err)
	}
}

func hasRefs(got []Ref, want ...Ref) bool {
	for _, w := range want {
		found := false
		for _, g := range got {
			found = found || g == w
		}
		if !found {
			return false
		}
	}
	return true
}

func TestResolveUnknown(t *testing.T) {
	r, _ := open(t)
	for _, rev := range []string{"", "nope", "-x", "--all", "HEAD^{tree}", "HEAD:README.md", "main..feature"} {
		if _, err := r.Resolve(rev); !errors.Is(err, gitexec.ErrUnknownRevision) {
			t.Errorf("Resolve(%q) = %v, want ErrUnknownRevision", rev, err)
		}
	}
}

func TestMessage(t *testing.T) {
	r, h := open(t)
	got, err := r.Message(h.Commit["merge"])
	if err != nil || got != "Merge branch 'feature'" {
		t.Errorf("Message(merge) = %q, %v", got, err)
	}
}

func byPath(cs []Change) map[string]Change {
	m := make(map[string]Change, len(cs))
	for _, c := range cs {
		m[c.Path] = c
	}
	return m
}

func TestChanges(t *testing.T) {
	r, h := open(t)
	cs, err := r.Changes(h.Commit["root"], h.Commit["change"], nil)
	if err != nil {
		t.Fatal(err)
	}
	m := byPath(cs)
	if len(cs) != 8 {
		t.Errorf("%d changes, want 8: %+v", len(cs), cs)
	}
	for path, status := range map[string]string{
		"README.md": "M", "docs/new.txt": "A", "data.bin": "A", "legacy/Old.java": "D",
		"src/Checkout.java": "R", "run.sh": "M", "vendor/lib": "A", "link": "A",
	} {
		if m[path].Status != status {
			t.Errorf("%s status = %q, want %q", path, m[path].Status, status)
		}
	}
	if c := m["README.md"]; c.Added != 2 || c.Deleted != 0 {
		t.Errorf("README.md counts = +%d -%d, want +2 -0", c.Added, c.Deleted)
	}
	if c := m["src/Checkout.java"]; c.OldPath != "src/Cart.java" || c.Score < 50 || c.Score > 99 || c.Added != 2 || c.Deleted != 2 {
		t.Errorf("rename = %+v", c)
	}
	if c := m["data.bin"]; c.Added != -1 || c.Deleted != -1 {
		t.Errorf("binary counts = %d %d, want -1 -1", c.Added, c.Deleted)
	}
	if c := m["legacy/Old.java"]; c.Mode != "000000" || c.OldMode != "100644" || c.Deleted != 1 {
		t.Errorf("deleted = %+v", c)
	}
	if c := m["run.sh"]; !c.ModeOnly() || c.OldMode != "100644" || c.Mode != "100755" {
		t.Errorf("run.sh = %+v, want a mode-only change 100644 -> 100755", c)
	}
	if !m["vendor/lib"].IsSubmodule() {
		t.Errorf("vendor/lib = %+v, want a submodule", m["vendor/lib"])
	}
	if runtime.GOOS != "windows" && !m["link"].IsSymlink() {
		t.Errorf("link = %+v, want a symlink", m["link"])
	}
	for i := 1; i < len(cs); i++ {
		if cs[i-1].Path > cs[i].Path {
			t.Errorf("not sorted: %q before %q", cs[i-1].Path, cs[i].Path)
		}
	}
}

func TestChangesPathspecs(t *testing.T) {
	r, h := open(t)
	for _, c := range []struct {
		specs []string
		want  []string
	}{
		{[]string{"src"}, []string{"src/Checkout.java"}},
		{[]string{"docs/new.txt"}, []string{"docs/new.txt"}},
		{[]string{"src", "legacy"}, []string{"legacy/Old.java", "src/Checkout.java"}},
		{[]string{"no/such/path"}, []string{}},
	} {
		cs, err := r.Changes(h.Commit["root"], h.Commit["change"], c.specs)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, ch := range cs {
			got = append(got, ch.Path)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("specs %v: %v, want %v", c.specs, got, c.want)
		}
	}
}

func TestChangesOfAMergeAgainstEachParent(t *testing.T) {
	r, h := open(t)
	for parent, want := range map[string]string{h.Commit["main2"]: "feature.txt", h.Commit["feat"]: "main.txt"} {
		cs, err := r.Changes(parent, h.Commit["merge"], nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(cs) != 1 || cs[0].Path != want || cs[0].Status != "A" {
			t.Errorf("against %s: %+v, want %s added", parent[:7], cs, want)
		}
	}
}

func TestChangesNone(t *testing.T) {
	r, h := open(t)
	cs, err := r.Changes(h.Commit["merge"], h.Commit["empty"], nil)
	if err != nil || cs == nil || len(cs) != 0 {
		t.Errorf("empty commit: %v, %v; want an empty, non-nil list", cs, err)
	}
}

func TestRootChanges(t *testing.T) {
	r, h := open(t)
	cs, err := r.RootChanges(h.Commit["root"], nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 7 {
		t.Errorf("%d files in the root commit, want 7: %+v", len(cs), cs)
	}
	for _, c := range cs {
		if c.Status != "A" || c.Mode == "000000" || c.OldMode != "000000" {
			t.Errorf("root change %+v, want an added file", c)
		}
	}
	cs, err = r.RootChanges(h.Commit["root"], []string{"src"})
	if err != nil || len(cs) != 1 || cs[0].Path != "src/Cart.java" {
		t.Errorf("RootChanges(src) = %+v, %v", cs, err)
	}
}

func TestContent(t *testing.T) {
	r, h := open(t)
	for _, c := range []struct{ rev, path, want string }{
		{"root", "README.md", "# shop\n"},
		{"change", "README.md", "# shop\n\nA small shop.\n"},
		{"root", "crlf.txt", "one\r\ntwo\r\n"},   // stored with CRLF, kept
		{"root", "eol.txt", "alpha\r\nbeta\r\n"}, // .gitattributes: text eol=crlf, as a checkout writes it
	} {
		got, err := r.Content(h.Commit[c.rev], c.path)
		if err != nil || string(got) != c.want {
			t.Errorf("Content(%s, %s) = %q, %v; want %q", c.rev, c.path, got, err, c.want)
		}
	}
	if _, err := r.Content(h.Commit["root"], "no-such-file"); err == nil {
		t.Error("Content of a missing file: want an error")
	}
	if _, err := r.Content(h.Commit["change"], "legacy/Old.java"); err == nil {
		t.Error("Content of a file deleted in that commit: want an error")
	}
}

func TestContentTooLarge(t *testing.T) {
	r, h := open(t)
	big := strings.Repeat("a", 5*1024*1024+1)
	if err := os.WriteFile(filepath.Join(h.Dir, "big.txt"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	h.Git("add", "big.txt")
	h.Git("commit", "-q", "-m", "big")
	_, err := r.Content(h.Git("rev-parse", "HEAD"), "big.txt")
	if !errors.Is(err, textio.ErrTooLarge) {
		t.Errorf("Content of 5 MB + 1 = %v, want textio.ErrTooLarge", err)
	}
}

func TestBatchCheck(t *testing.T) {
	r, h := open(t)
	objs := []string{h.Commit["root"] + ":README.md", h.Commit["root"] + ":nope", h.Commit["change"] + ":data.bin", "bad\nname"}
	got, err := r.BatchCheck(objs)
	if err != nil {
		t.Fatal(err)
	}
	if objs[3] != "bad\nname" {
		t.Errorf("BatchCheck changed its argument: %q", objs[3])
	}
	if want := []int64{int64(len("# shop\n")), -1, int64(len("\x00\x01\x02\x03binary")), -1}; !reflect.DeepEqual(got, want) {
		t.Errorf("BatchCheck = %v, want %v", got, want)
	}
	if got, err := r.BatchCheck(nil); err != nil || len(got) != 0 {
		t.Errorf("BatchCheck(nil) = %v, %v", got, err)
	}
}

func TestParseRefs(t *testing.T) {
	got := parseRefs("HEAD -> refs/heads/main, refs/remotes/origin/main, tag: refs/tags/v1, refs/heads/feature/x, refs/stash")
	want := []Ref{
		{"main", RefHead}, {"origin/main", RefRemote}, {"v1", RefTag}, {"feature/x", RefBranch}, {"refs/stash", RefOther},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseRefs = %v, want %v", got, want)
	}
	if got := parseRefs("HEAD"); !reflect.DeepEqual(got, []Ref{{"HEAD", RefHead}}) {
		t.Errorf("detached HEAD = %v", got)
	}
	if got := parseRefs(""); len(got) != 0 {
		t.Errorf("no refs = %v", got)
	}
}

func TestParseRaw(t *testing.T) {
	got, err := parseRaw([]string{
		":100644 100644 aaa bbb M", "a.txt",
		":100644 100644 aaa bbb R087", "old.txt", "new.txt",
		":100644 120000 aaa bbb T", "t",
		":000000 100644 000 bbb A", "added",
		":100644 000000 aaa 000 D", "gone",
		":100644 100644 aaa bbb C075", "src", "copy",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Status: "M", Path: "a.txt", OldMode: "100644", Mode: "100644"},
		{Status: "R", Path: "new.txt", OldPath: "old.txt", Score: 87, OldMode: "100644", Mode: "100644"},
		{Status: "M", Path: "t", OldMode: "100644", Mode: "120000"},
		{Status: "A", Path: "added", OldMode: "000000", Mode: "100644"},
		{Status: "D", Path: "gone", OldMode: "100644", Mode: "000000"},
		{Status: "A", Path: "copy", OldMode: "100644", Mode: "100644"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseRaw =\n%+v\nwant\n%+v", got, want)
	}
	for _, bad := range [][]string{{"junk"}, {":100644 100644 aaa bbb M"}, {":1 2 3"}, {":100644 100644 aaa bbb R50", "only-one"}} {
		if _, err := parseRaw(bad); err == nil {
			t.Errorf("parseRaw(%q): want an error", bad)
		}
	}
}

func TestParseNumstat(t *testing.T) {
	got, err := parseNumstat([]string{"3\t1\ta.txt", "-\t-\tbin", "2\t2\t", "old.txt", "new.txt", "0\t0\tmode"})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{"a.txt": {3, 1}, "bin": {-1, -1}, "new.txt": {2, 2}, "mode": {0, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseNumstat = %v, want %v", got, want)
	}
	for _, bad := range [][]string{{"junk"}, {"x\ty\tp"}, {"1\t1\t", "only"}} {
		if _, err := parseNumstat(bad); err == nil {
			t.Errorf("parseNumstat(%q): want an error", bad)
		}
	}
}

// snapshot hashes every file under dir (.git included) with its mode and
// modification time, and every symlink with its target.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			out[rel] = "dir " + info.Mode().String()
		case info.Mode()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(p)
			out[rel] = "link " + target
		default:
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[rel] = info.Mode().String() + " " + info.ModTime().String() + " " + fmt.Sprintf("%x", sha256.Sum256(data))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Every method only reads: the repository and its working tree are the same
// afterwards, byte for byte (the index included).
func TestOnlyReads(t *testing.T) {
	r, h := open(t)
	before := snapshot(t, h.Dir)

	for _, rev := range []string{"main", "v1", h.Commit["merge"]} {
		if _, err := r.Resolve(rev); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = r.Resolve("nope")
	for _, hash := range h.Commit {
		if _, err := r.Message(hash); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][2]string{{"root", "change"}, {"main2", "merge"}, {"feat", "merge"}, {"merge", "empty"}} {
		if _, err := r.Changes(h.Commit[c[0]], h.Commit[c[1]], nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.RootChanges(h.Commit["root"], nil); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"README.md", "eol.txt", "crlf.txt"} {
		if _, err := r.Content(h.Commit["root"], p); err != nil {
			t.Fatal(err)
		}
	}
	for _, spec := range []string{"", "feature..main", "v1...feature", h.Commit["main2"] + "...feature"} {
		rg, err := r.ParseRange(spec)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Commits(rg, []string{"src"}, 1, 5); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Count(context.Background(), rg, nil); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = r.ParseRange("nope..main")
	for _, three := range []bool{false, true} {
		c, err := r.ParseCompare("v1", "feature", three)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.Ahead(context.Background(), c, []string{"src"}); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = r.ParseCompare("nope", "", false)

	if after := snapshot(t, h.Dir); !reflect.DeepEqual(before, after) {
		for p, v := range after {
			if before[p] != v {
				t.Errorf("%s changed", p)
			}
		}
		for p := range before {
			if _, ok := after[p]; !ok {
				t.Errorf("%s disappeared", p)
			}
		}
	}
}

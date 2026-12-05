package testrepo

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// CrissCross creates a repository whose branches left and right merged
// each other (a criss-cross merge), so they have two merge bases, plus a
// branch other with an unrelated root, and returns it. HEAD is main, at
// left. Commits are made with "git fast-import"; each one's subject is its
// name:
//
//	base   a.txt "base", src/s.txt "s"   (the root)
//	l1     a.txt "left"                  (left, from base)
//	r1     src/r.txt "right"             (right, from base)
//	lm     merge of r1 into l1           (left)
//	rm     merge of l1 into r1           (right)
//	l2     src/l.txt "l2"                (left and main, from lm)
//	r2     b.txt "r2"                    (right, from rm)
//	other  u.txt "unrelated"             (other, a root)
//
// The merge bases of left and right are l1 and r1.
func CrissCross(t testing.TB) *HistoryRepo {
	t.Helper()
	dir, git := setup(t)
	h := &HistoryRepo{Dir: dir, Commit: map[string]string{}, t: t}
	var b strings.Builder
	var names []string
	mark := map[string]int{}
	commit := func(branch, name, from, merge string, files ...string) {
		names = append(names, name)
		n := len(names)
		mark[name] = n
		fmt.Fprintf(&b, "commit refs/heads/%s\nmark :%d\n", branch, n)
		fmt.Fprintf(&b, "author t <t@example.invalid> %d +0000\n", 1700000000+60*n)
		fmt.Fprintf(&b, "committer t <t@example.invalid> %d +0000\n", 1700000000+60*n)
		fmt.Fprintf(&b, "data %d\n%s\n", len(name), name)
		if from != "" {
			fmt.Fprintf(&b, "from :%d\n", mark[from])
		}
		if merge != "" {
			fmt.Fprintf(&b, "merge :%d\n", mark[merge])
		}
		for i := 0; i+1 < len(files); i += 2 {
			fmt.Fprintf(&b, "M 644 inline %s\ndata %d\n%s\n", files[i], len(files[i+1]), files[i+1])
		}
	}
	commit("main", "base", "", "", "a.txt", "base", "src/s.txt", "s")
	commit("left", "l1", "base", "", "a.txt", "left")
	commit("right", "r1", "base", "", "src/r.txt", "right")
	commit("left", "lm", "l1", "r1", "src/r.txt", "right")
	commit("right", "rm", "r1", "l1", "a.txt", "left")
	commit("left", "l2", "lm", "", "src/l.txt", "l2")
	commit("right", "r2", "rm", "", "b.txt", "r2")
	commit("other", "other", "", "", "u.txt", "unrelated")
	cmd := exec.Command("git", "-C", dir, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(b.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
	git(false, "update-ref", "refs/heads/main", "refs/heads/left")
	git(false, "reset", "-q", "--hard")
	for _, name := range names {
		h.Commit[name] = h.Git("rev-parse", "--verify", ":/^"+name+"$")
	}
	return h
}

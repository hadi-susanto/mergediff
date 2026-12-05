package testrepo

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

// Empty creates a repository with no commits (HEAD is an unborn main) and
// returns its directory. It skips the test when git is not installed.
func Empty(t testing.TB) string {
	t.Helper()
	dir, _ := setup(t)
	return dir
}

// Linear creates a repository on branch main with n commits in a row, made
// with "git fast-import" so that hundreds take a moment, and returns it.
// Commit i (from 1) is named "c<i>", has the subject "Commit <i>", sets
// count.txt to i and is dated one minute after the one before. Every tenth
// commit also writes src/ten.txt, and commit 1 carries the tag "start".
func Linear(t testing.TB, n int) *HistoryRepo {
	t.Helper()
	dir, git := setup(t)
	h := &HistoryRepo{Dir: dir, Commit: map[string]string{}, t: t}
	var b strings.Builder
	data := func(s string) { fmt.Fprintf(&b, "data %d\n%s\n", len(s), s) }
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "commit refs/heads/main\nmark :%d\n", i)
		fmt.Fprintf(&b, "author t <t@example.invalid> %d +0000\n", 1700000000+60*i)
		fmt.Fprintf(&b, "committer t <t@example.invalid> %d +0000\n", 1700000000+60*i)
		data(fmt.Sprintf("Commit %d", i))
		if i > 1 {
			fmt.Fprintf(&b, "from :%d\n", i-1)
		}
		b.WriteString("M 644 inline count.txt\n")
		data(fmt.Sprint(i))
		if i%10 == 0 {
			b.WriteString("M 644 inline src/ten.txt\n")
			data(fmt.Sprint(i))
		}
	}
	cmd := exec.Command("git", "-C", dir, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(b.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git fast-import: %v\n%s", err, out)
	}
	git(false, "reset", "-q", "--hard")
	git(false, "tag", "start", "main~"+fmt.Sprint(n-1))
	for i, hash := range strings.Fields(h.Git("rev-list", "--reverse", "main")) {
		h.Commit[fmt.Sprintf("c%d", i+1)] = hash
	}
	return h
}

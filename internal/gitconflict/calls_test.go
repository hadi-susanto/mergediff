package gitconflict

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// gitCalls puts a git on PATH that logs every command line before running
// the real one, for Repos opened after it, and returns a function that
// returns the lines logged since its last call.
func gitCalls(t *testing.T) func() []string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as git")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\nexec '" + real + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	seen := 0
	return func() []string {
		data, _ := os.ReadFile(log)
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		if len(data) == 0 {
			lines = nil
		}
		out := lines[seen:]
		seen = len(lines)
		return out
	}
}

func countCalls(lines []string, sub string) int {
	n := 0
	for _, l := range lines {
		if strings.Contains(l, sub) {
			n++
		}
	}
	return n
}

// TestOperationCached: the Conflicts window asks for the operation on every
// call; once read, it costs no git process while Git's state is unchanged,
// and a change (the merge concluded in a terminal) is seen.
func TestOperationCached(t *testing.T) {
	tr := simpleConflict(t)
	mergeFeature(tr)
	calls := gitCalls(t)
	r := tr.open("")
	calls()
	first := r.Operation()
	if len(calls()) == 0 {
		t.Fatal("the first Operation ran no git")
	}
	if again := r.Operation(); again.Text() != first.Text() {
		t.Errorf("cached Operation = %q, want %q", again.Text(), first.Text())
	}
	if got := calls(); len(got) != 0 {
		t.Errorf("a second Operation ran git: %q", got)
	}
	tr.git("merge", "--abort")
	if op := r.Operation(); op.Kind != OpNone {
		t.Errorf("after merge --abort: Operation = %+v, want none", op)
	}
}

// TestEditedReadsStagesOnce: Edited reads each stage once (not again to
// merge them) and the merge style once per Repo.
func TestEditedReadsStagesOnce(t *testing.T) {
	tr := simpleConflict(t)
	mergeFeature(tr)
	tr.write("a.txt", tr.read("a.txt")+"edited\n")
	calls := gitCalls(t)
	r := tr.open("")
	cs, err := r.List(nil, r.Operation().Sides())
	if err != nil || len(cs) != 1 {
		t.Fatalf("List = %+v, %v", cs, err)
	}
	calls()
	for range 2 {
		if edited, err := r.Edited(&cs[0]); err != nil || !edited {
			t.Fatalf("Edited = %v, %v; want true", edited, err)
		}
	}
	got := calls()
	if n := countCalls(got, "cat-file --filters"); n != 6 {
		t.Errorf("%d stage reads for two Edited calls, want 6 (3 stages each):\n%s", n, strings.Join(got, "\n"))
	}
	if n := countCalls(got, "config --get merge.conflictStyle"); n != 1 {
		t.Errorf("merge.conflictStyle read %d times, want 1", n)
	}
}

package command

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/githistory"
	"github.com/hadi-susanto/mergediff/internal/session/history"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// runCompare checks and runs "mergediff compare ARGS" in f's env.
func runCompare(t *testing.T, f *fake, args ...string) (int, error) {
	t.Helper()
	f.reset()
	cmd, err := Select(parse(t, append([]string{"compare"}, args...)...))
	if err != nil {
		return ExitError, err
	}
	return cmd.Run(f.env)
}

func TestCompare(t *testing.T) {
	h := testrepo.History(t)
	f := newFake(t, 7)

	t.Chdir(filepath.Join(h.Dir, "src"))
	if code, err := runCompare(t, f, "v1", "main"); code != 7 || err != nil {
		t.Fatalf("exit code %d, %v", code, err)
	}
	s, ok := f.opened.(*history.RevCompareSession)
	if !ok || !strings.HasPrefix(s.View().Title, "v1 ↔ main · ") || !strings.HasSuffix(s.View().Title, " · Compare") {
		t.Fatalf("session = %#v", f.opened)
	}
	if n := len(s.Changes()); n != 2 {
		t.Errorf("%d files, want 2", n)
	}
	// PATHs are relative to the working directory: this is src/.
	if _, err := runCompare(t, f, "v1", "--", "."); err != nil {
		t.Fatal(err)
	}
	if info := f.opened.(*history.RevCompareSession).Info(); info.B.Name != "HEAD" || len(info.Paths) != 1 || info.Paths[0] != "src" {
		t.Errorf("info = %+v", info)
	}
	// Identical revisions open the window with nothing listed.
	if code, err := runCompare(t, f, "HEAD"); code != 7 || err != nil || len(f.opened.(*history.RevCompareSession).Changes()) != 0 {
		t.Errorf("identical: %d, %v", code, err)
	}
	if _, err := runCompare(t, f, "feature...main"); err != nil || f.opened.(*history.RevCompareSession).Info().Base == nil {
		t.Errorf("three dots: %v", err)
	}
}

func TestCompareErrors(t *testing.T) {
	h := testrepo.History(t)
	f := newFake(t, 0)

	t.Chdir(h.Dir)
	if code, err := runCompare(t, f, "nope", "main"); code != ExitError || !errors.Is(err, gitexec.ErrUnknownRevision) {
		t.Errorf("unknown revision: %d, %v", code, err)
	}
	c := testrepo.CrissCross(t)
	t.Chdir(c.Dir)
	if code, err := runCompare(t, f, "main...other"); code != ExitError || !errors.Is(err, githistory.ErrNoMergeBase) ||
		!strings.Contains(err.Error(), "main and other have no common ancestor") {
		t.Errorf("no merge base: %d, %v", code, err)
	}
	t.Chdir(testrepo.Empty(t))
	if code, err := runCompare(t, f, "HEAD"); code != ExitError || !errors.Is(err, githistory.ErrNoCommitsYet) {
		t.Errorf("empty repository: %d, %v", code, err)
	}
	t.Chdir(t.TempDir())
	if code, err := runCompare(t, f, "a", "b"); code != ExitError || !errors.Is(err, gitexec.ErrNotWorkTree) {
		t.Errorf("outside a repository: %d, %v", code, err)
	}
}

// A mistake in the arguments of compare prints compare's usage.
func TestCompareUsageErrorsCarryCompareUsage(t *testing.T) {
	for _, args := range [][]string{{"compare"}, {"compare", "a", "b", "c"}, {"compare", "a", "-o", "m"}, {"compare", "a", "--auto-apply"}, {"compare", "a", "-n", "2"}} {
		_, err := newCompare(parse(t, args...), args[1:])
		if ue := wantUsageError(t, err, ""); ue.Usage != compareUsage {
			t.Errorf("%v: Usage is not compareUsage", args)
		}
	}
}

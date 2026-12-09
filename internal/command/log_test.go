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

// runLog checks and runs "mergediff log ARGS" in f's env.
func runLog(t *testing.T, f *fake, args ...string) (int, error) {
	t.Helper()
	f.reset()
	cmd, err := Select(parse(t, append([]string{"log"}, args...)...))
	if err != nil {
		return ExitError, err
	}
	return cmd.Run(f.env)
}

func TestLog(t *testing.T) {
	h := testrepo.History(t)
	f := newFake(t, 7)

	t.Chdir(filepath.Join(h.Dir, "src"))
	if code, err := runLog(t, f); code != 7 || err != nil {
		t.Fatalf("exit code %d, %v", code, err)
	}
	s, ok := f.opened.(*history.LogSession)
	if !ok || !strings.HasPrefix(s.View().Title, "History · ") {
		t.Fatalf("session = %#v", f.opened)
	}
	// PATHs are relative to the working directory: this is src/.
	if code, err := runLog(t, f, "v1", "-n", "1", "--", "."); code != 7 || err != nil {
		t.Fatalf("range: %d, %v", code, err)
	}
	if info := f.opened.(*history.LogSession).Info(); info.Range != "v1" || info.Limit != 1 || len(info.Paths) != 1 || info.Paths[0] != "src" {
		t.Errorf("info = %+v", info)
	}

	// No commits: a message on stdout, exit 0, no window.
	if code, err := runLog(t, f, "main..main"); code != ExitOK || err != nil || f.opened != nil ||
		f.stdout.String() != "mergediff: no commits to show\n" {
		t.Errorf("no commits: %d, %v, %q", code, err, f.stdout.String())
	}
}

func TestLogErrors(t *testing.T) {
	h := testrepo.History(t)
	f := newFake(t, 0)

	t.Chdir(h.Dir)
	if code, err := runLog(t, f, "nope..main"); code != ExitError || !errors.Is(err, gitexec.ErrUnknownRevision) {
		t.Errorf("unknown revision: %d, %v", code, err)
	}
	t.Chdir(testrepo.Empty(t))
	if code, err := runLog(t, f); code != ExitError || !errors.Is(err, githistory.ErrNoCommitsYet) {
		t.Errorf("empty repository: %d, %v", code, err)
	}
	t.Chdir(t.TempDir())
	if code, err := runLog(t, f); code != ExitError || !errors.Is(err, gitexec.ErrNotWorkTree) {
		t.Errorf("outside a repository: %d, %v", code, err)
	}
}

// A mistake in the arguments of log prints log's usage, not the general one.
func TestLogUsageErrorsCarryLogUsage(t *testing.T) {
	for _, args := range [][]string{{"log", "a", "b"}, {"log", "^a"}, {"log", "-o", "m"}, {"log", "--auto-apply"}} {
		_, err := newLog(parse(t, args...), args[1:])
		if ue := wantUsageError(t, err, ""); ue.Usage != logUsage {
			t.Errorf("%v: Usage is not logUsage", args)
		}
	}
}

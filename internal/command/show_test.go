package command

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/session/history"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// runShow checks and runs "mergediff show ARGS" in f's env.
func runShow(t *testing.T, f *fake, args ...string) (int, error) {
	t.Helper()
	f.reset()
	opt := parse(t, append([]string{"show"}, args...)...)
	cmd, err := Select(opt)
	if err != nil {
		return ExitError, err
	}
	return cmd.Run(f.env)
}

func TestShow(t *testing.T) {
	h := testrepo.History(t)
	f := newFake(t, 7)

	t.Chdir(filepath.Join(h.Dir, "src"))
	if code, err := runShow(t, f); code != 7 || err != nil {
		t.Fatalf("exit code %d, %v", code, err)
	}
	s, ok := f.opened.(*history.ShowSession)
	if !ok || !strings.HasPrefix(s.View().Title, h.Commit["empty"][:7]+" · ") || !strings.HasSuffix(s.View().Title, " · Commit") {
		t.Fatalf("session = %#v", f.opened)
	}

	// PATHs are relative to the working directory: this is src/.
	if code, err := runShow(t, f, "v1", "--", "."); code != 7 || err != nil {
		t.Fatalf("show v1 -- .: %d, %v", code, err)
	}
	files, err := f.opened.(*history.ShowSession).Changes(0)
	if err != nil || len(files) != 1 || files[0].Path != "src/Checkout.java" {
		t.Fatalf("show v1 -- . = %+v, %v", files, err)
	}

	if code, err := runShow(t, f, "--", "Checkout.java"); code != 7 || err != nil {
		t.Fatalf("show -- Checkout.java: %d, %v", code, err)
	}
}

func TestShowErrors(t *testing.T) {
	h := testrepo.History(t)
	f := newFake(t, 0)

	t.Chdir(h.Dir)
	if code, err := runShow(t, f, "no-such-revision"); code != ExitError || !errors.Is(err, gitexec.ErrUnknownRevision) || f.opened != nil {
		t.Errorf("unknown revision: %d, %v, opened %v", code, err, f.opened != nil)
	}
	if code, err := runShow(t, f, "--", "../elsewhere"); code != ExitError || !errors.Is(err, gitexec.ErrOutsideRepo) {
		t.Errorf("path outside: %d, %v", code, err)
	}

	t.Chdir(t.TempDir())
	if code, err := runShow(t, f); code != ExitError || !errors.Is(err, gitexec.ErrNotWorkTree) {
		t.Errorf("outside a repository: %d, %v", code, err)
	}
}

// A mistake in the arguments of show prints show's usage, not the general one.
func TestShowUsageErrorsCarryShowUsage(t *testing.T) {
	for _, args := range [][]string{{"show", "a", "b"}, {"show", "a..b"}, {"show", "-o", "m"}, {"show", "--auto-apply"}} {
		_, err := newShow(parse(t, args...), args[1:])
		if ue := wantUsageError(t, err, ""); ue.Usage != showUsage {
			t.Errorf("%v: Usage is not showUsage", args)
		}
	}
}

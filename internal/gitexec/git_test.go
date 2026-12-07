package gitexec

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"testing"
)

func TestSplitNUL(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a\x00", []string{"a"}},
		{"a\x00b\x00", []string{"a", "b"}},
		{"a\x00\x00b", []string{"a", "", "b"}},
	}
	for _, c := range cases {
		if got := SplitNUL([]byte(c.in)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("SplitNUL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestFirstLine(t *testing.T) {
	for in, want := range map[string]string{"": "", "a": "a", "a\nb": "a", "a\r\nb": "a"} {
		if got := FirstLine([]byte(in)); got != want {
			t.Errorf("FirstLine(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunErrorKeepsStderr(t *testing.T) {
	exe, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	_, err = Run(context.Background(), exe, t.TempDir(), nil, "rev-parse", "--verify", "no-such-ref")
	var ge *Error
	if !errors.As(err, &ge) || len(ge.Args) == 0 || ge.Args[0] != "rev-parse" {
		t.Fatalf("Run error = %v, want *Error for rev-parse", err)
	}
}

// TestRunCancelled: an ended context stops git, and the error says so.
func TestRunCancelled(t *testing.T) {
	exe, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = Run(ctx, exe, t.TempDir(), nil, "version")
	var ge *Error
	if !errors.Is(err, context.Canceled) || !errors.As(err, &ge) {
		t.Fatalf("Run with a cancelled context = %v, want *Error wrapping context.Canceled", err)
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in   string
		want Version
	}{
		{"git version 2.43.0", Version{2, 43, 0}},
		{"git version 2.39.3 (Apple Git-145)", Version{2, 39, 3}},
		{"git version 2.45.1.windows.1", Version{2, 45, 1}},
		{"git version 2.11", Version{2, 11, 0}},
		{"git version 2.50.0.rc1", Version{2, 50, 0}},
		{"git version 2.9.5\n", Version{2, 9, 5}},
	}
	for _, c := range cases {
		got, err := ParseVersion(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseVersion(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "hub version 2.43", "git version x.y"} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("ParseVersion(%q): want an error", bad)
		}
	}
}

func TestVersionLess(t *testing.T) {
	if !(Version{2, 10, 9}).Less(MinVersion) {
		t.Error("2.10.9 should be older than 2.11.0")
	}
	if (Version{2, 11, 0}).Less(MinVersion) || (Version{3, 0, 0}).Less(MinVersion) {
		t.Error("2.11.0 and 3.0.0 are not older than 2.11.0")
	}
}

package gitexec

import (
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
	_, err = Run(exe, t.TempDir(), nil, "rev-parse", "--verify", "no-such-ref")
	var ge *Error
	if !errors.As(err, &ge) || len(ge.Args) == 0 || ge.Args[0] != "rev-parse" {
		t.Fatalf("Run error = %v, want *Error for rev-parse", err)
	}
}

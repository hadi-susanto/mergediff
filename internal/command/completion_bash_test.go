package command

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// testShell returns the shell to run completion tests with: the one envVar
// names (the test fails if it is missing, so CI cannot skip it silently), or
// name on PATH (the test is skipped without it).
func testShell(t *testing.T, envVar, name string) string {
	t.Helper()
	if p := os.Getenv(envVar); p != "" {
		path, err := exec.LookPath(p)
		if err != nil {
			t.Fatalf("%s=%s: %v", envVar, p, err)
		}
		return path
	}
	if runtime.GOOS == "windows" {
		t.Skipf("set %s to test on Windows", envVar) // bash on PATH may be WSL's
	}
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("%s not installed (set %s)", name, envVar)
	}
	return path
}

// bashDriver loads the script, sets up compopt as $MODE says and runs
// _mergediff on the words given as arguments, the last one being the word
// under the cursor. It prints COMPREPLY, one candidate per line.
const bashDriver = `
source "$SCRIPT" || exit 1
case "$MODE" in
  stub) compopt() { printf '%s\n' "$*" >>"$COMPOPT_LOG"; } ;; # bash 4+: record
  old) enable -n compopt 2>/dev/null ;; # behave like bash 3.2, which has none
esac
COMP_WORDS=("$@")
COMP_CWORD=$(($# - 1))
COMP_LINE="$*"
COMP_POINT=${#COMP_LINE}
_mergediff
printf '%s\n' "${COMPREPLY[@]}"
`

type bashRun struct {
	bash, script, home string
	mode               string // "stub" or "old"
}

// complete runs _mergediff in dir on words (after "mergediff") and returns
// the candidates and the compopt calls. Anything on stderr fails the test.
func (r bashRun) complete(t *testing.T, dir string, env []string, words ...string) (cands, compopt []string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "compopt.log")
	cmd := exec.Command(r.bash, append([]string{"--norc", "--noprofile", "-c", bashDriver, "x", "mergediff"}, words...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+r.home, "LC_ALL=C", "SCRIPT="+filepath.ToSlash(r.script), "MODE="+r.mode, "COMPOPT_LOG="+filepath.ToSlash(log))
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%q: %v\n%s", words, err, stderr.String())
	}
	if stderr.Len() > 0 {
		t.Errorf("%q: stderr %q", words, stderr.String())
	}
	cands = lines(stdout.String())
	if b, err := os.ReadFile(log); err == nil {
		compopt = lines(string(b))
	}
	return cands, compopt
}

// lines splits s into its non-empty lines.
func lines(s string) []string {
	var ls []string
	for l := range strings.SplitSeq(s, "\n") {
		if l != "" {
			ls = append(ls, l)
		}
	}
	return ls
}

func TestCompletionBash(t *testing.T) {
	bash := testShell(t, "MERGEDIFF_TEST_BASH", "bash")
	out, err := exec.Command(bash, "--norc", "--noprofile", "-c", `echo "$BASH_VERSION"`).Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bash %s (%s)", strings.TrimSpace(string(out)), bash)

	scriptPath := filepath.Join(t.TempDir(), "mergediff.bash")
	if err := os.WriteFile(scriptPath, []byte(script(t, "bash")), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bash, "-n", filepath.ToSlash(scriptPath)).CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v\n%s", err, out)
	}
	reg, err := exec.Command(bash, "--norc", "--noprofile", "-c", `source "$1" && complete -p mergediff`, "x", filepath.ToSlash(scriptPath)).Output()
	if err != nil || strings.TrimSpace(string(reg)) != "complete -o bashdefault -o default -F _mergediff mergediff" {
		t.Errorf("registration %q, %v", reg, err)
	}

	repo := testrepo.History(t)
	history := repo.Dir
	// A valid branch name the shell would run if inserted unquoted.
	evil := "evil$(touch${IFS}pwned)"
	repo.Git("branch", evil)
	// Through the environment: Git Bash brace-expands arguments it gets from
	// Windows programs.
	q := exec.Command(bash, "--norc", "--noprofile", "-c", `printf '%q' "$EVIL"`)
	q.Env = append(os.Environ(), "EVIL="+evil)
	quoted, err := q.Output()
	if err != nil {
		t.Fatal(err)
	}
	conflicted := testrepo.Conflicted(t)
	outside := t.TempDir()
	noRepo := []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(outside)}
	home := t.TempDir()

	exact := []struct {
		name  string
		words []string // after "mergediff"; the last is under the cursor
		want  []string
	}{
		{"theme values", []string{"--theme", ""}, []string{"system", "light", "dark"}},
		{"theme= values", []string{"--theme", "="}, []string{"system", "light", "dark"}},
		{"theme=d", []string{"--theme", "=", "d"}, []string{"dark"}},
		{"window-state after a subcommand", []string{"show", "--window-state", "m"}, []string{"maximized"}},
		{"settings commands", []string{"settings", ""}, []string{"get", "help", "list", "path", "set", "unset"}},
		{"settings keys", []string{"settings", "get", ""}, []string{"theme", "window-state"}},
		{"settings set values", []string{"settings", "set", "window-state", ""}, []string{"normal", "maximized"}},
		{"settings set value after the value", []string{"settings", "set", "theme", "dark", ""}, nil},
		{"settings list takes no key", []string{"settings", "list", ""}, nil},
		{"help topics", []string{"help", ""}, []string{"compare", "completion", "log", "resolve", "settings", "show"}},
		{"completion shells", []string{"completion", ""}, completionShells()},
		{"version", []string{"version", ""}, nil},
		{"compare ma", []string{"compare", "ma"}, []string{"main"}},
		{"compare main...fe", []string{"compare", "main...fe"}, []string{"main...feature"}},
		{"compare second revision", []string{"compare", "main", "fe"}, []string{"feature"}},
		{"compare no revision after a range", []string{"compare", "main..feature", ""}, nil},
		{"compare no third revision", []string{"compare", "main", "feature", ""}, nil},
		{"log v", []string{"log", "v"}, []string{"v1"}},
		{"log range", []string{"log", "v1..fe"}, []string{"v1..feature"}},
		{"show takes no range", []string{"show", "main..fe"}, nil},
		{"show one revision", []string{"show", "v1", ""}, nil},
		{"^REV", []string{"log", "^ma"}, nil},
		{"@{", []string{"show", "main@{"}, nil},
		{"after a value flag", []string{"--theme", "dark", "compare", "ma"}, []string{"main"}},
		{"after a value flag with =", []string{"--theme", "=", "dark", "show", "ma"}, []string{"main"}},
		{"-n takes a number", []string{"log", "-n", ""}, nil},
		{"-o takes a file", []string{"-o", ""}, nil},
		{"after --", []string{"log", "--", "ma"}, nil},
		{"after -- at the top level", []string{"--", "co"}, nil},
		{"./ is a file", []string{"./co"}, nil},
		{"later top-level words are files", []string{"a.txt", "co"}, nil},
		{"a reserved word as a later path", []string{"a.txt", "show", "ma"}, nil},
		{"log flags", []string{"log", "-"}, []string{"--max-count", "-n", "--help", "-h", "--version", "-v", "--theme", "--window-state"}},
		{"show flags", []string{"show", "--"}, []string{"--help", "--version", "--theme", "--window-state"}},
		{"settings flags", []string{"settings", "-"}, []string{"--help", "-h"}},
		{"completion flags", []string{"completion", "-"}, []string{"--help", "-h"}},
		{"help flags", []string{"help", "-"}, nil},
		{"top-level flags", []string{"--"}, []string{"--output", "--auto-apply", "--help", "--version", "--theme", "--window-state"}},
	}
	for _, mode := range []string{"stub", "old"} {
		r := bashRun{bash: bash, script: scriptPath, home: home, mode: mode}
		t.Run(mode, func(t *testing.T) {
			for _, tt := range exact {
				t.Run(tt.name, func(t *testing.T) {
					got, _ := r.complete(t, history, nil, tt.words...)
					if !slices.Equal(got, tt.want) {
						t.Errorf("%q = %q, want %q", tt.words, got, tt.want)
					}
				})
			}

			t.Run("first word: commands and files", func(t *testing.T) {
				got, compopt := r.complete(t, history, nil, "s")
				dir := "src"
				if mode == "old" {
					dir = "src/"
				}
				for _, w := range []string{"settings", "show", dir} {
					if !slices.Contains(got, w) {
						t.Errorf("s = %q, want %q among them", got, w)
					}
				}
				if mode == "stub" && !slices.Contains(compopt, "-o filenames") {
					t.Errorf("compopt calls %q, want -o filenames", compopt)
				}
			})
			t.Run("first word: no command matches", func(t *testing.T) {
				if got, _ := r.complete(t, history, nil, "sr"); got != nil {
					t.Errorf("sr = %q, want nothing (readline completes the file)", got)
				}
			})
			t.Run("revisions", func(t *testing.T) {
				got, compopt := r.complete(t, history, nil, "log", "main..")
				for _, w := range []string{"main..HEAD", "main..main", "main..feature", "main..v1"} {
					if !slices.Contains(got, w) {
						t.Errorf("main.. = %q, want %q among them", got, w)
					}
				}
				for _, w := range got {
					if !strings.HasPrefix(w, "main..") {
						t.Errorf("main.. offers %q", w)
					}
				}
				if compopt != nil {
					t.Errorf("compopt calls %q for revisions", compopt)
				}
			})
			t.Run("a ref name is quoted", func(t *testing.T) {
				if got, _ := r.complete(t, history, nil, "log", "main..ev"); !slices.Equal(got, []string{"main.." + string(quoted)}) {
					t.Errorf("main..ev = %q, want %q", got, "main.."+string(quoted))
				}
			})
			t.Run("merge heads", func(t *testing.T) {
				got, _ := r.complete(t, conflicted, nil, "show", "M")
				if !slices.Equal(got, []string{"MERGE_HEAD"}) {
					t.Errorf("M = %q, want MERGE_HEAD", got)
				}
			})
			t.Run("resolve paths", func(t *testing.T) {
				if got, _ := r.complete(t, conflicted, nil, "resolve", ""); !slices.Equal(got, []string{"a.txt", "sub/b.txt"}) {
					t.Errorf("resolve = %q, want the conflicted paths", got)
				}
				if got, _ := r.complete(t, conflicted, nil, "resolve", "--auto-apply", "s"); !slices.Equal(got, []string{"sub/b.txt"}) {
					t.Errorf("resolve s = %q", got)
				}
				if got, _ := r.complete(t, filepath.Join(conflicted, "sub"), nil, "resolve", ""); !slices.Equal(got, []string{"b.txt"}) {
					t.Errorf("resolve in sub = %q, want b.txt (relative to the cwd)", got)
				}
			})
			t.Run("outside a repository", func(t *testing.T) {
				for _, words := range [][]string{{"show", ""}, {"log", "main.."}, {"compare", "a", ""}, {"resolve", ""}} {
					if got, _ := r.complete(t, outside, noRepo, words...); got != nil {
						t.Errorf("%q = %q, want nothing", words, got)
					}
				}
			})
		})
	}
}

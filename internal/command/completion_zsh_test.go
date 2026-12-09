package command

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// zshSetup runs in the interactive zsh on the pseudo-terminal: it loads the
// completion system and the script (from $fpath, or sourced after compinit),
// makes Tab complete, and replaces compadd with a function that prints the
// matches it is given instead of adding them. After one completion the
// shell prints COMPDONE and exits.
const zshSetup = `
PROMPT='' RPROMPT='' PS2=''
HISTFILE=/dev/null
[[ -n $MERGEDIFF_FPATH ]] && fpath=($MERGEDIFF_FPATH $fpath)
autoload -Uz compinit
compinit -u -D
[[ -n $MERGEDIFF_SOURCE ]] && source $MERGEDIFF_SOURCE
bindkey '^M' undefined
bindkey '^J' undefined
bindkey '^I' complete-word
zstyle ':completion:*' insert-tab false
_mergediff_test_done() { print -r -- COMPDONE }
comppostfuncs=(_mergediff_test_done exit)
compadd() {
  # compsys's own queries (-O, -A, -D) go to the builtin unchanged.
  if [[ ${@[1,(i)(-|--)]} == *-(O|A|D)\ * ]]; then
    builtin compadd "$@"
    return
  fi
  local -a __hits
  local __h
  builtin compadd -A __hits "$@"
  for __h in $__hits; do
    print -r -- "MATCH:$IPREFIX$__h:END"
  done
}
print -r -- SETUP-OK
`

// zshDriver starts an interactive zsh on a pseudo-terminal (zsh/zpty),
// runs the setup file $1 in it, types the line $2 and Tab, and prints what
// the terminal shows until that shell exits.
const zshDriver = `
zmodload zsh/zpty || exit 3
zpty z zsh -f -i || exit 4
zpty -w z "source ${(q)1}"
typeset line
integer n=0
while :; do
  zpty -r z line || { print -u2 -r -- "the shell ended during setup"; exit 5 }
  [[ $line == *SETUP-OK* ]] && break
  (( ++n > 1000 )) && { print -u2 -r -- "no setup"; exit 6 }
done
zpty -n -w z "$2"$'\t'
while zpty -r z line; do
  print -rn -- "$line"
done
exit 0
`

var zshMatch = regexp.MustCompile(`MATCH:(.*?):END`)

type zshRun struct {
	zsh, setup, home string
	env              []string // how the script is loaded
}

// complete completes line in dir and returns the matches, sorted.
func (r zshRun) complete(t *testing.T, dir string, env []string, line string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.zsh, "-f", "-c", zshDriver, "x", r.setup, line)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+r.home, "TERM=xterm", "LC_ALL=C")
	cmd.Env = append(append(cmd.Env, r.env...), env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	out := stdout.String()
	if err != nil || !strings.Contains(out, "COMPDONE") {
		t.Fatalf("%q: %v (no COMPDONE: the completion did not run)\nstdout %q\nstderr %q", line, err, out, stderr.String())
	}
	var got []string
	for _, m := range zshMatch.FindAllStringSubmatch(out, -1) {
		got = append(got, m[1])
	}
	slices.Sort(got)
	return slices.Compact(got)
}

// zshScript writes the zsh script to a new directory as _mergediff and
// returns its path.
func zshScript(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "_mergediff")
	if err := os.WriteFile(p, []byte(script(t, "zsh")), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCompletionZshSyntax(t *testing.T) {
	zsh := testShell(t, "MERGEDIFF_TEST_ZSH", "zsh")
	if out, err := exec.Command(zsh, "-n", zshScript(t)).CombinedOutput(); err != nil {
		t.Fatalf("zsh -n: %v\n%s", err, out)
	}
}

func TestCompletionZsh(t *testing.T) {
	zsh := testShell(t, "MERGEDIFF_TEST_ZSH", "zsh")
	out, err := exec.Command(zsh, "-f", "-c", `print -r -- $ZSH_VERSION; zmodload zsh/zpty`).CombinedOutput()
	if err != nil {
		t.Fatalf("zsh without zsh/zpty: %v\n%s", err, out)
	}
	t.Logf("zsh %s (%s)", strings.TrimSpace(string(out)), zsh)

	scriptPath := zshScript(t)
	setup := filepath.Join(t.TempDir(), "setup.zsh")
	if err := os.WriteFile(setup, []byte(zshSetup), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := testrepo.History(t)
	history := repo.Dir
	evil := "evil$(touch${IFS}pwned)"
	repo.Git("branch", evil)
	conflicted := testrepo.Conflicted(t)
	outside := t.TempDir()
	noRepo := []string{"GIT_CEILING_DIRECTORIES=" + filepath.Dir(outside)}
	home := t.TempDir()

	sorted := func(w ...string) []string { return slices.Sorted(slices.Values(w)) }
	exact := []struct {
		dir, line string
		env       []string
		want      []string
	}{
		{history, "mergediff --theme ", nil, sorted("system", "light", "dark")},
		{history, "mergediff --theme=d", nil, []string{"--theme=dark"}},
		{history, "mergediff show --window-state m", nil, []string{"maximized"}},
		{history, "mergediff settings ", nil, sorted("get", "help", "list", "path", "set", "unset")},
		{history, "mergediff settings get ", nil, sorted("theme", "window-state")},
		{history, "mergediff settings set window-state ", nil, sorted("normal", "maximized")},
		{history, "mergediff settings list ", nil, nil},
		{history, "mergediff help ", nil, sorted("compare", "completion", "log", "resolve", "settings", "show")},
		{history, "mergediff completion ", nil, completionShells()},
		{history, "mergediff version ", nil, nil},
		{history, "mergediff compare ma", nil, []string{"main"}},
		{history, "mergediff compare main...fe", nil, []string{"main...feature"}},
		{history, "mergediff compare main fe", nil, []string{"feature"}},
		{history, "mergediff compare main..feature ", nil, nil},
		{history, "mergediff log v1..fe", nil, []string{"v1..feature"}},
		// compadd quotes the match it inserts: the command is not run.
		{history, "mergediff log main..ev", nil, []string{`main..evil\$\(touch\$\{IFS\}pwned\)`}},
		{history, "mergediff show main..fe", nil, nil},
		{history, "mergediff show v1 ", nil, nil},
		{history, "mergediff log ^ma", nil, nil},
		{history, "mergediff --theme dark compare ma", nil, []string{"main"}},
		{history, "mergediff log -n ", nil, nil},
		{history, "mergediff log -", nil, sorted("--max-count", "-n", "--help", "-h", "--version", "-v", "--theme", "--window-state")},
		{history, "mergediff settings -", nil, sorted("--help", "-h")},
		{history, "mergediff help -", nil, nil},
		{conflicted, "mergediff show M", nil, []string{"MERGE_HEAD"}},
		{conflicted, "mergediff resolve ", nil, sorted("a.txt", "sub/b.txt")},
		{filepath.Join(conflicted, "sub"), "mergediff resolve ", nil, []string{"b.txt"}},
		{outside, "mergediff show ", noRepo, nil},
		{outside, "mergediff log main..", noRepo, nil},
	}
	contains := []struct {
		dir, line string
		want      []string
	}{
		{history, "mergediff s", []string{"settings", "show", "src"}},
		{history, "mergediff co", []string{"compare", "completion"}},
		{history, "mergediff log main..", []string{"main..HEAD", "main..main", "main..feature", "main..v1"}},
		{history, "mergediff log -- R", []string{"README.md"}},
		{history, "mergediff -o R", []string{"README.md"}},
	}

	// Saved in $fpath, the way the README installs it.
	r := zshRun{zsh: zsh, setup: setup, home: home, env: []string{"MERGEDIFF_FPATH=" + filepath.Dir(scriptPath)}}
	for _, tt := range exact {
		t.Run(tt.line, func(t *testing.T) {
			if got := r.complete(t, tt.dir, tt.env, tt.line); !slices.Equal(got, tt.want) {
				t.Errorf("%q = %q, want %q", tt.line, got, tt.want)
			}
		})
	}
	for _, tt := range contains {
		t.Run(tt.line, func(t *testing.T) {
			got := r.complete(t, tt.dir, nil, tt.line)
			for _, w := range tt.want {
				if !slices.Contains(got, w) {
					t.Errorf("%q = %q, want %q among them", tt.line, got, w)
				}
			}
			for _, w := range got {
				if strings.Contains(tt.line, "..") && !strings.HasPrefix(w, "main..") {
					t.Errorf("%q offers %q", tt.line, w)
				}
			}
		})
	}

	// Sourced after compinit, the other way the README loads it.
	t.Run("sourced", func(t *testing.T) {
		r := zshRun{zsh: zsh, setup: setup, home: home, env: []string{"MERGEDIFF_SOURCE=" + scriptPath}}
		if got := r.complete(t, history, nil, "mergediff compare main...fe"); !slices.Equal(got, []string{"main...feature"}) {
			t.Errorf("compare main...fe = %q", got)
		}
		if got := r.complete(t, history, nil, "mergediff --window-state "); !slices.Equal(got, sorted("normal", "maximized")) {
			t.Errorf("--window-state = %q", got)
		}
	})
}

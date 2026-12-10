package command

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// The README's Git aliases start with a no-op ": git log ;" so that Git's
// own shell completion completes them like that Git command (spec 16, D2).
// These tests take the alias lines from the README itself and complete
// them through Git's bash completion and zsh's _git.

var readmeAlias = regexp.MustCompile(`(?m)^git config --global alias\.(showgui|loggui|comparegui) '(.*)'$`)

// gitAliasRepo returns a History repository whose (test-only) global Git
// config holds the README's showgui, loggui and comparegui aliases.
func gitAliasRepo(t *testing.T) string {
	t.Helper()
	readme, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	aliases := readmeAlias.FindAllStringSubmatch(string(readme), -1)
	if len(aliases) != 3 {
		t.Fatalf("README has %d of the showgui, loggui and comparegui alias lines", len(aliases))
	}
	dir := testrepo.History(t).Dir // sets GIT_CONFIG_GLOBAL to a file of its own
	for _, a := range aliases {
		if !strings.HasPrefix(a[2], "!f() { : git ") {
			t.Errorf("README alias %s has no completion hint: %s", a[1], a[2])
		}
		if out, err := exec.Command("git", "config", "--file", os.Getenv("GIT_CONFIG_GLOBAL"), "alias."+a[1], a[2]).CombinedOutput(); err != nil {
			t.Fatalf("set alias %s: %v\n%s", a[1], err, out)
		}
	}
	return dir
}

// gitAliasCases are the lines completed, and a match each must offer.
var gitAliasCases = []struct{ line, want string }{
	{"git loggui ma", "main"},
	{"git loggui main..fe", "main..feature"},
	{"git showgui v", "v1"},
	{"git comparegui fe", "feature"},
}

// gitCompletionBash returns Git's bash completion script, or skips the test.
func gitCompletionBash(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("MERGEDIFF_TEST_GIT_COMPLETION"); p != "" {
		return p
	}
	for _, p := range []string{
		"/usr/share/bash-completion/completions/git",                                        // Debian, Ubuntu
		"/usr/local/share/bash-completion/completions/git",                                  //
		"/opt/homebrew/etc/bash_completion.d/git-completion.bash",                           // Homebrew git
		"/usr/local/etc/bash_completion.d/git-completion.bash",                              //
		"/Library/Developer/CommandLineTools/usr/share/git-core/git-completion.bash",        // Apple's git
		"/Applications/Xcode.app/Contents/Developer/usr/share/git-core/git-completion.bash", //
		`C:\Program Files\Git\mingw64\share\git\completion\git-completion.bash`,             // Git for Windows
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skip("Git's bash completion not found (set MERGEDIFF_TEST_GIT_COMPLETION)")
	return ""
}

// gitAliasBashDriver loads Git's completion and runs it on the words given
// as arguments, as bash would for "git ...<Tab>".
const gitAliasBashDriver = `
source "$GIT_COMPLETION" >/dev/null 2>&1 || exit 1
compopt() { :; } # only valid while bash is completing
COMP_WORDS=("$@")
COMP_CWORD=$(($# - 1))
COMP_LINE="$*"
COMP_POINT=${#COMP_LINE}
__git_wrap__git_main
printf '%s\n' "${COMPREPLY[@]}"
`

func TestCompletionGitAliasBash(t *testing.T) {
	bash := testShell(t, "MERGEDIFF_TEST_BASH", "bash")
	gitCompletion := gitCompletionBash(t)
	t.Logf("Git's completion: %s", gitCompletion)
	dir := gitAliasRepo(t)
	for _, tt := range gitAliasCases {
		t.Run(tt.line, func(t *testing.T) {
			cmd := exec.Command(bash, append([]string{"--norc", "--noprofile", "-c", gitAliasBashDriver, "x"}, strings.Fields(tt.line)...)...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "LC_ALL=C", "GIT_COMPLETION="+filepath.ToSlash(gitCompletion))
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("%v\n%s", err, stderr.String())
			}
			var got []string
			for _, l := range lines(stdout.String()) {
				got = append(got, strings.TrimSpace(l)) // Git adds the trailing space itself
			}
			if !slices.Contains(got, tt.want) {
				t.Errorf("%q = %q, want %q among them (stderr %q)", tt.line, got, tt.want, stderr.String())
			}
		})
	}
}

func TestCompletionGitAliasZsh(t *testing.T) {
	zsh := testShell(t, "MERGEDIFF_TEST_ZSH", "zsh")
	setup := filepath.Join(t.TempDir(), "setup.zsh")
	if err := os.WriteFile(setup, []byte(zshSetup), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := gitAliasRepo(t)
	r := zshRun{zsh: zsh, setup: setup, home: t.TempDir()} // zsh's own _git, no mergediff script
	for _, tt := range gitAliasCases {
		t.Run(tt.line, func(t *testing.T) {
			if got := r.complete(t, dir, nil, tt.line); !slices.Contains(got, tt.want) {
				t.Errorf("%q = %q, want %q among them", tt.line, got, tt.want)
			}
		})
	}
}

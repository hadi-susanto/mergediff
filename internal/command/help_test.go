package command

import (
	"strings"
	"testing"
)

func TestUsageListsSettingsFlags(t *testing.T) {
	for _, want := range []string{"--theme system|light|dark\n", "light/dark setting (default system)", "--window-state normal|maximized\n", "(default normal)"} {
		if !strings.Contains(Usage, want) {
			t.Errorf("usage is missing %q:\n%s", want, Usage)
		}
	}
}

func TestUsageExplainsReservedWords(t *testing.T) {
	for _, want := range []string{"help, version, settings, resolve, show, log, compare and completion are reserved\nwords", "mergediff -- help other.txt", "mergediff -o MERGED -- help local remote"} {
		if !strings.Contains(Usage, want) {
			t.Errorf("usage is missing %q", want)
		}
	}
}

func TestHelp(t *testing.T) {
	tests := []struct {
		args []string // after "help"
		want string   // substring of stdout
	}{
		{nil, "mergediff resolve [--auto-apply]"},
		{[]string{"settings"}, "mergediff settings unset KEY"},
		{[]string{"resolve"}, "no conflicts to resolve"},
		{[]string{"show"}, "A merge commit compares with its first parent"},
		{[]string{"log"}, "-n, --max-count N"},
		{[]string{"compare"}, "the merge base of A and B against B"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			f := newFake(t, 99)
			cmd, err := newHelp(parse(t, "help"), tt.args)
			if err != nil {
				t.Fatal(err)
			}
			if code, err := cmd.Run(f.env); code != ExitOK || err != nil || !strings.Contains(f.stdout.String(), tt.want) {
				t.Fatalf("code %d, err %v, stdout %q", code, err, f.stdout.String())
			}
		})
	}
}

// A command's help is its own: it does not repeat the general usage.
func TestCommandHelpIsDedicated(t *testing.T) {
	for topic, text := range map[string]string{"resolve": resolveUsage, "show": showUsage, "log": logUsage, "compare": compareUsage} {
		if text == Usage || strings.Contains(text, "mergediff LEFT RIGHT") {
			t.Errorf("help %s is the general usage", topic)
		}
		for _, want := range []string{"Usage:\n  mergediff " + topic, "Exit codes:", "Window settings (--theme, --window-state) work as with any window:\nsee mergediff --help."} {
			if !strings.Contains(text, want) {
				t.Errorf("help %s is missing %q", topic, want)
			}
		}
	}
}

func TestHelpErrors(t *testing.T) {
	tests := []struct {
		args []string
		msg  string
	}{
		{[]string{"help", "nope"}, `unknown help topic "nope" (known: compare, completion, log, resolve, settings, show)`},
		{[]string{"help", "settings", "resolve"}, "help takes at most one topic, got 2"},
		{[]string{"help", "-o", "m"}, "-o is not valid with help"},
		{[]string{"help", "--auto-apply"}, "--auto-apply is not valid with help"},
		{[]string{"help", "--theme", "dark"}, "--theme is not valid with help"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			opt := parse(t, tt.args...)
			_, err := newHelp(opt, opt.Positionals()[1:])
			if ue := wantUsageError(t, err, tt.msg); ue.Usage != "" {
				t.Errorf("Usage = %q, want the general one", ue.Usage)
			}
		})
	}
}

// help ignores --help (it prints its topic) and takes no other option.
func TestHelpFlags(t *testing.T) {
	if cmd, err := newHelp(parse(t, "help", "--help"), []string{"show"}); err != nil || cmd != (Help{text: showUsage}) {
		t.Errorf("help show --help = %#v, %v; want the show usage", cmd, err)
	}
	for _, args := range [][]string{{"help", "--version"}, {"help", "show", "-v"}} {
		opt := parse(t, args...)
		_, err := newHelp(opt, opt.Positionals()[1:])
		wantUsageError(t, err, "--version is not valid with help")
	}
}

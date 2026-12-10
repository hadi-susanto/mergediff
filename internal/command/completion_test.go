package command

import (
	"errors"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/config"
)

// script returns the completion script for shell, or fails the test.
func script(t *testing.T, shell string) string {
	t.Helper()
	f := newFake(t, 99)
	if code, err := (Completion{shell: shell}).Run(f.env); code != ExitOK || err != nil {
		t.Fatalf("completion %s: code %d, err %v", shell, code, err)
	}
	return f.stdout.String()
}

func TestCompletionSelect(t *testing.T) {
	for _, shell := range completionShells() {
		if cmd, err := Select(parse(t, "completion", shell)); err != nil || cmd != (Completion{shell: shell}) {
			t.Errorf("completion %s = %#v, %v", shell, cmd, err)
		}
	}
	if cmd, err := Select(parse(t, "completion", "--help")); err != nil || cmd != (Help{text: completionUsage}) {
		t.Errorf("completion --help = %#v, %v; want its usage", cmd, err)
	}
	if cmd, err := Select(parse(t, "help", "completion")); err != nil || cmd != (Help{text: completionUsage}) {
		t.Errorf("help completion = %#v, %v; want its usage", cmd, err)
	}
	if !strings.Contains(completionUsage, "Usage:\n  mergediff completion SHELL") ||
		!strings.Contains(completionUsage, "source <(mergediff completion bash)") {
		t.Errorf("completion usage:\n%s", completionUsage)
	}
}

func TestCompletionErrors(t *testing.T) {
	shells := orList(completionShells())
	for _, tt := range []struct {
		args []string
		msg  string
	}{
		{[]string{"completion"}, "completion takes one shell (" + shells + "), got 0"},
		{[]string{"completion", "bash", "zsh"}, "completion takes one shell (" + shells + "), got 2"},
		{[]string{"completion", "pwsh"}, `unsupported shell "pwsh": expected ` + shells},
		{[]string{"completion", "bash", "-o", "m"}, "-o is not valid with completion"},
		{[]string{"completion", "bash", "--auto-apply"}, "--auto-apply is not valid with completion"},
		{[]string{"completion", "bash", "-n", "3"}, "-n is only valid with log"},
		{[]string{"completion", "bash", "--theme", "dark"}, "--theme is not valid with completion"},
		{[]string{"completion", "bash", "--version"}, "--version is not valid with completion"},
	} {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			_, err := Select(parse(t, tt.args...))
			if ue := wantUsageError(t, err, tt.msg); ue.Usage != completionUsage {
				t.Errorf("Usage is not completionUsage")
			}
		})
	}
}

func TestOrList(t *testing.T) {
	for in, want := range map[string]string{"": "", "bash": "bash", "bash zsh": "bash or zsh", "bash fish zsh": "bash, fish or zsh"} {
		if got := orList(strings.Fields(in)); got != want {
			t.Errorf("orList(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestCompletionScriptsHaveEveryWord checks each script names every reserved
// word, help topic, settings command, flag, setting key and value: they are
// generated, so a new one cannot be forgotten.
func TestCompletionScriptsHaveEveryWord(t *testing.T) {
	var want []string
	for w := range subcommands {
		want = append(want, w)
	}
	for w := range helpTopics {
		want = append(want, w)
	}
	for w := range settingsArgs {
		want = append(want, w)
	}
	for _, fl := range cliargs.Flags() {
		want = append(want, names(fl)...)
	}
	for _, s := range config.Registry {
		want = append(want, s.Key)
		want = append(want, s.Values...)
	}
	for _, shell := range completionShells() {
		s := script(t, shell)
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Errorf("%s script is missing %q", shell, w)
			}
		}
		if strings.Contains(s, "\r") {
			t.Errorf("%s script has a carriage return", shell) // the shells reject CRLF
		}
		if strings.Contains(s, "<no value>") {
			t.Errorf("%s script uses a missing template field", shell)
		}
	}
}

// TestCompletionDataFlags checks the per-command flags come from each
// command's flags value: -n only with log, --version not with settings.
func TestCompletionDataFlags(t *testing.T) {
	d := newCompletionData()
	got := map[string]string{"": strings.Join(d.TopFlags, " ")}
	for _, c := range d.Commands {
		got[c.Name] = strings.Join(c.Flags, " ")
	}
	for cmd, flags := range got {
		if strings.Contains(" "+flags+" ", " -n ") != (cmd == "log") {
			t.Errorf("%q flags %q: -n only with log", cmd, flags)
		}
	}
	for _, cmd := range []string{"settings", "help", "completion"} {
		if strings.Contains(got[cmd], "--version") {
			t.Errorf("%s offers --version", cmd)
		}
	}
	if strings.Contains(got["help"], "--help") {
		t.Errorf("help offers --help, which it ignores")
	}
	if len(d.Commands) != len(subcommands) {
		t.Errorf("%d commands, want %d", len(d.Commands), len(subcommands))
	}
	if strings.Join(d.FileFlags, " ") != "--output -o" {
		t.Errorf("FileFlags = %q", d.FileFlags)
	}
}

type failWriter struct{}

var errWrite = errors.New("closed pipe")

func (failWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestCompletionWriteError(t *testing.T) {
	f := newFake(t, 99)
	f.env.Stdout = failWriter{}
	if code, err := (Completion{shell: "bash"}).Run(f.env); code != ExitError || !errors.Is(err, errWrite) {
		t.Fatalf("code %d, err %v; want 2 and the write error", code, err)
	}
}

func TestUsageListsCompletionShells(t *testing.T) {
	want := "  mergediff completion " + strings.Join(completionShells(), "|") + " "
	if !strings.Contains(Usage, want) || !strings.Contains(Usage, "print a shell completion script\n") {
		t.Errorf("usage is missing %q", want)
	}
}

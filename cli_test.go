package main

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cliCase is one command line and what it must do.
type cliCase struct {
	name   string
	args   []string
	code   int
	out    []string // substrings of stdout
	notOut []string // not in stdout
	err    []string // substrings of stderr
	title  string   // the window's title ("" = no window)
	window int      // the window's exit code
}

// TestCommandLine is the command line as a user sees it: help and version,
// usage errors (exit 2, the message and usage on stderr, nothing on
// stdout), the settings, help and completion subcommands, reserved words
// as file names and options before "--". It runs in make check and CI;
// scripts/e2e/cli.sh keeps the checks that need the real binary or window.
func TestCommandLine(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "help", "version", "settings", "resolve", "show", "log", "compare"} {
		writeFile(t, dir, name, name+"\n")
	}
	if err := os.Mkdir(filepath.Join(dir, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	const general = "mergediff LEFT RIGHT" // only in the general usage
	const settingsUsage = "mergediff settings get KEY"
	tests := []cliCase{
		// help and version
		{name: "--help", args: []string{"--help"}, out: []string{"Usage:", general}},
		{name: "-h", args: []string{"-h"}, out: []string{"Usage:"}},
		{name: "-h after paths wins", args: []string{"a.txt", "b.txt", "-h"}, out: []string{"Usage:"}},
		{name: "--version", args: []string{"--version"}, out: []string{"mergediff 2026-11-19 (a1b2c3d)\n"}},
		{name: "-v", args: []string{"-v"}, out: []string{"mergediff 2026-11-19 (a1b2c3d)\n"}},
		{name: "resolve --help", args: []string{"resolve", "--help"}, out: []string{"no conflicts to resolve"}, notOut: []string{general}},
		{name: "show --help", args: []string{"show", "--help"}, out: []string{"first parent"}, notOut: []string{general}},
		{name: "log --help", args: []string{"log", "--help"}, out: []string{"--max-count N"}, notOut: []string{general}},
		{name: "compare --help", args: []string{"compare", "--help"}, out: []string{"the merge base of A and B against B"}, notOut: []string{general}},
		{name: "completion --help", args: []string{"completion", "--help"}, out: []string{"mergediff completion SHELL"}, notOut: []string{general}},

		// help and version subcommands
		{name: "help", args: []string{"help"}, out: []string{
			"mergediff resolve", "mergediff compare A [B]", "mergediff completion bash|zsh",
			"resolve, show, log, compare, settings or completion",
		}},
		{name: "help settings", args: []string{"help", "settings"}, out: []string{settingsUsage}, notOut: []string{"mergediff resolve"}},
		{name: "help resolve", args: []string{"help", "resolve"}, out: []string{"no conflicts to resolve"}, notOut: []string{general}},
		{name: "help show", args: []string{"help", "show"}, out: []string{"first parent"}, notOut: []string{general}},
		{name: "help log", args: []string{"help", "log"}, out: []string{"A...B"}, notOut: []string{general}},
		{name: "help compare", args: []string{"help", "compare"}, out: []string{"mergediff compare A [B]"}, notOut: []string{general}},
		{name: "help completion", args: []string{"help", "completion"}, out: []string{"mergediff completion SHELL"}, notOut: []string{general}},
		{name: "version", args: []string{"version"}, out: []string{"mergediff 2026-11-19 (a1b2c3d)\n"}},
		{name: "version --help", args: []string{"version", "--help"}, out: []string{"Usage:", general}},

		// settings
		{name: "settings --help", args: []string{"settings", "--help"}, out: []string{settingsUsage}},
		{name: "settings nope", args: []string{"settings", "nope"}, code: 2, err: []string{settingsUsage}},

		// reserved words as file names, options before "--"
		{name: "-- settings b.txt", args: []string{"--", "settings", "b.txt"}, title: "settings ↔ b.txt · Diff"},
		{name: "./resolve b.txt", args: []string{"./resolve", "b.txt"}, title: "resolve ↔ b.txt · Diff"},
		{name: "-- show b.txt", args: []string{"--", "show", "b.txt"}, title: "show ↔ b.txt · Diff"},
		{name: "-- log b.txt", args: []string{"--", "log", "b.txt"}, title: "log ↔ b.txt · Diff"},
		{name: "./compare b.txt", args: []string{"./compare", "b.txt"}, title: "compare ↔ b.txt · Diff"},
		{name: "-- help version", args: []string{"--", "help", "version"}, title: "help ↔ version · Diff"},
		{name: "settings not first", args: []string{"b.txt", "settings"}, title: "b.txt ↔ settings · Diff"},
		{name: "-o M -- B L R", args: []string{"-o", "m.txt", "--", "help", "a.txt", "b.txt"}, title: "m.txt · Merge", window: 1, code: 1},
	}
	// Usage errors: exit 2, "mergediff: MSG", the usage, nothing on stdout.
	usageErrors := []struct {
		msg   string
		args  []string
		usage string // a line of the usage shown ("" = only that one is)
	}{
		{"expected 2 files or directories", []string{"a.txt"}, ""},
		{"unknown option --nope", []string{"a.txt", "b.txt", "--nope"}, ""},
		{"-o is only valid for a 3-way merge", []string{"a.txt", "b.txt", "-o", "m.txt"}, ""},
		{"--auto-apply is only valid for a 3-way merge", []string{"a.txt", "b.txt", "--auto-apply"}, ""},
		{"a 3-way merge needs -o MERGED", []string{"a.txt", "a.txt", "b.txt"}, ""},
		{"-o needs a file name", []string{"a.txt", "a.txt", "b.txt", "-o"}, ""},
		{"-o given more than once", []string{"a.txt", "a.txt", "b.txt", "-o", "m", "-o", "n"}, ""},
		{"--theme: invalid value", []string{"a.txt", "b.txt", "--theme", "blue"}, ""},
		{"--theme given more than once", []string{"--theme", "dark", "a.txt", "b.txt", "--theme=light"}, ""},
		{"--auto-apply does not take a value", []string{"a.txt", "a.txt", "b.txt", "-o", "m", "--auto-apply=yes"}, ""},
		{"-o is not valid with resolve", []string{"resolve", "-o", "m.txt"}, ""},
		{"-o is not valid with show", []string{"show", "-o", "m.txt"}, ""},
		{"--auto-apply is not valid with show", []string{"show", "--auto-apply"}, ""},
		{"show takes one revision, got 2", []string{"show", "a", "b"}, ""},
		{"show takes one revision, not the range", []string{"show", "a..b"}, ""},
		{"-o is not valid with log", []string{"log", "-o", "m.txt"}, ""},
		{"log takes one range, got 2", []string{"log", "a", "b"}, ""},
		{"-n needs a number of commits (1 or more)", []string{"log", "-n", "x"}, ""},
		{"-n is only valid with log", []string{"a.txt", "b.txt", "-n", "2"}, ""},
		{"-n is only valid with log", []string{"show", "-n", "2"}, ""},
		{"-n is only valid with log", []string{"compare", "a", "-n", "2"}, ""},
		{"compare needs a revision", []string{"compare"}, ""},
		{"compare takes two revisions at most, got 3", []string{"compare", "a", "b", "c"}, ""},
		{"-o is not valid with compare", []string{"compare", "a", "-o", "m.txt"}, ""},
		{"LEFT dir is a directory but RIGHT a.txt is a file", []string{"dir", "a.txt"}, ""},
		{"LEFT a.txt is a file but RIGHT dir is a directory", []string{"a.txt", "dir"}, ""},
		{"version takes no arguments", []string{"version", "x"}, ""},
		{`unknown help topic "nope"`, []string{"help", "nope"}, ""},
		{"-o is not valid with help", []string{"help", "-o", "m.txt"}, ""},
		{`unsupported shell "fish": expected bash or zsh`, []string{"completion", "fish"}, "mergediff completion SHELL"},
		// settings rejects the window flags, pointing at settings set
		{"--theme is not valid with settings; to save it, use: mergediff settings set theme dark", []string{"settings", "list", "--theme", "dark"}, settingsUsage},
		{"--theme is not valid with settings", []string{"--theme", "dark", "settings", "list"}, settingsUsage},
		{"-o is not valid with settings", []string{"settings", "-o", "m.txt"}, settingsUsage},
		{"--auto-apply is not valid with settings", []string{"settings", "path", "--auto-apply"}, settingsUsage},
	}
	for _, u := range usageErrors {
		tests = append(tests, cliCase{name: "usage: " + strings.Join(u.args, " "), args: u.args, code: 2,
			err: []string{"mergediff: " + u.msg, "\n\nUsage:", cmp.Or(u.usage, "Usage:")}})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, stdout, stderr, opened := fakeEnv(t, tt.window)
			config, _ := env.ConfigPath()
			if code := run(tt.args, env); code != tt.code {
				t.Fatalf("exit code %d, want %d (stderr %q)", code, tt.code, stderr.String())
			}
			switch {
			case tt.title == "" && *opened != nil:
				t.Fatalf("a window opened: %q", (*opened).View().Title)
			case tt.title != "" && *opened == nil:
				t.Fatalf("no window, want %q", tt.title)
			case tt.title != "" && (*opened).View().Title != tt.title:
				t.Errorf("window %q, want %q", (*opened).View().Title, tt.title)
			}
			for _, s := range tt.out {
				if !strings.Contains(stdout.String(), s) {
					t.Errorf("stdout %q, want %q in it", stdout.String(), s)
				}
			}
			for _, s := range tt.notOut {
				if strings.Contains(stdout.String(), s) {
					t.Errorf("stdout has %q, want it left out", s)
				}
			}
			for _, s := range tt.err {
				if !strings.Contains(stderr.String(), s) {
					t.Errorf("stderr %q, want %q in it", stderr.String(), s)
				}
			}
			if tt.code == 2 && stdout.Len() != 0 {
				t.Errorf("stdout %q, want nothing on a usage error", stdout.String())
			}
			if tt.code != 2 && stderr.Len() != 0 {
				t.Errorf("stderr %q, want nothing", stderr.String())
			}
			// No command here writes the config file or MERGED.
			if _, err := os.Stat(config); err == nil {
				t.Errorf("config file %s written", config)
			}
			if _, err := os.Stat("m.txt"); err == nil {
				t.Error("m.txt written")
			}
		})
	}
}

// TestSettingsPath: settings path prints the config file's path, the only
// output.
func TestSettingsPath(t *testing.T) {
	env, stdout, stderr, _ := fakeEnv(t, 0)
	config, _ := env.ConfigPath()
	if code := run([]string{"settings", "path"}, env); code != 0 || stdout.String() != config+"\n" || stderr.Len() != 0 {
		t.Errorf("settings path: exit %d, stdout %q, stderr %q; want 0 and %q", code, stdout.String(), stderr.String(), config+"\n")
	}
}

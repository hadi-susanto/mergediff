package command

import (
	"reflect"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
)

func TestSelect(t *testing.T) {
	theme := func(v string) []cliargs.Setting { return []cliargs.Setting{{Key: "theme", Value: v}} }
	tests := []struct {
		name string
		args []string
		want Command
	}{
		// Ported from the old parseArgs tests.
		{"git mergetool order", []string{"B", "L", "R", "-o", "M"}, Merge{base: "B", local: "L", remote: "R", output: "M"}},
		{"output first", []string{"-o", "M", "B", "L", "R"}, Merge{base: "B", local: "L", remote: "R", output: "M"}},
		{"auto apply", []string{"B", "L", "R", "-o", "M", "--auto-apply"},
			Merge{base: "B", local: "L", remote: "R", output: "M", autoApply: true}},
		{"settings flags anywhere", []string{"--theme", "dark", "B", "L", "R", "-o", "M", "--window-state=maximized"},
			Merge{base: "B", local: "L", remote: "R", output: "M",
				settings: []cliargs.Setting{{Key: "theme", Value: "dark"}, {Key: "window-state", Value: "maximized"}}}},
		{"diff", []string{"a.txt", "b.txt"}, Diff{left: "a.txt", right: "b.txt"}},
		{"diff with a theme", []string{"a", "b", "--theme=system"}, Diff{left: "a", right: "b", settings: theme("system")}},
		{"double dash allows dash paths", []string{"--", "-a", "-b"}, Diff{left: "-a", right: "-b"}},
		{"single dash is a path", []string{"-", "b"}, Diff{left: "-", right: "b"}},
		{"help", []string{"--help"}, Help{}},
		{"short help wins over paths", []string{"a", "-h"}, Help{}},
		{"help wins over version", []string{"-v", "-h"}, Help{}},
		{"version", []string{"--version"}, Version{}},
		{"short version", []string{"-v", "a"}, Version{}},
		{"no args is scratch", nil, Scratch{}},
		{"scratch with a theme", []string{"--theme", "dark"}, Scratch{settings: theme("dark")}},
		{"settings subcommand", []string{"settings", "set", "theme", "dark"}, Settings{sub: "set", args: []string{"theme", "dark"}}},
		{"settings defaults to list", []string{"settings"}, Settings{sub: "list", args: []string{}}},
		{"settings with --help is the subcommand's", []string{"settings", "--help"}, Help{text: settingsUsage}},
		{"./settings is a path", []string{"./settings", "b"}, Diff{left: "./settings", right: "b"}},
		{"settings after -- is a path", []string{"--", "settings", "b"}, Diff{left: "settings", right: "b"}},
		{"resolve", []string{"resolve"}, Resolve{paths: []string{}}},
		{"resolve with paths and options", []string{"resolve", "src", "--auto-apply", "--theme", "dark", "--", "-x"},
			Resolve{autoApply: true, paths: []string{"src", "-x"}, settings: theme("dark")}},
		{"resolve with a path named settings", []string{"resolve", "settings"}, Resolve{paths: []string{"settings"}}},
		{"resolve --help", []string{"resolve", "--help"}, Help{text: resolveUsage}},
		{"./resolve is a path", []string{"./resolve", "b"}, Diff{left: "./resolve", right: "b"}},
		{"resolve after -- is a path", []string{"--", "resolve", "b"}, Diff{left: "resolve", right: "b"}},
		{"resolve not first is a path", []string{"a", "resolve"}, Diff{left: "a", right: "resolve"}},

		{"show", []string{"show"}, Show{}},
		{"show a revision", []string{"show", "HEAD~3"}, Show{rev: "HEAD~3"}},
		{"show with paths", []string{"show", "--", "src", "pom.xml"}, Show{paths: []string{"src", "pom.xml"}}},
		{"show a revision and paths", []string{"show", "v1", "--", "src"}, Show{rev: "v1", paths: []string{"src"}}},
		{"show with a theme", []string{"--theme", "dark", "show", "v1"}, Show{rev: "v1", settings: theme("dark")}},
		{"show --help", []string{"show", "--help"}, Help{text: showUsage}},
		{"show --version", []string{"show", "--version"}, Version{}},
		{"help show", []string{"help", "show"}, Help{text: showUsage}},
		{"compare A B", []string{"compare", "main", "feature"}, Compare{a: "main", b: "feature"}},
		{"compare A", []string{"compare", "v1"}, Compare{a: "v1"}},
		{"compare A..B", []string{"compare", "main..feature"}, Compare{a: "main", b: "feature"}},
		{"compare A...B", []string{"compare", "main...feature"}, Compare{a: "main", b: "feature", threeDot: true}},
		{"compare A..", []string{"compare", "main.."}, Compare{a: "main", b: "HEAD"}},
		{"compare ..B", []string{"compare", "..feature"}, Compare{a: "HEAD", b: "feature"}},
		{"compare with paths", []string{"compare", "a", "b", "--", "src"}, Compare{a: "a", b: "b", paths: []string{"src"}}},
		{"compare with a theme", []string{"--theme", "dark", "compare", "v1"}, Compare{a: "v1", settings: theme("dark")}},
		{"compare --help", []string{"compare", "--help"}, Help{text: compareUsage}},
		{"compare --version", []string{"compare", "--version"}, Version{}},
		{"help compare", []string{"help", "compare"}, Help{text: compareUsage}},
		{"help log", []string{"help", "log"}, Help{text: logUsage}},
		{"log --help", []string{"log", "--help"}, Help{text: logUsage}},
		{"log -v", []string{"log", "-v"}, Version{}},
		{"log", []string{"log"}, Log{}},
		{"log a range, -n and paths", []string{"log", "a..b", "-n", "5", "--", "src", "x"}, Log{spec: "a..b", limit: 5, paths: []string{"src", "x"}}},
		{"log paths only", []string{"log", "--", "src"}, Log{paths: []string{"src"}}},
		{"log with a setting", []string{"log", "--theme", "dark"}, Log{settings: []cliargs.Setting{{Key: "theme", Value: "dark"}}}},
		{"./show is a path", []string{"./show", "b"}, Diff{left: "./show", right: "b"}},

		// New: help and version subcommands, reserved words after options.
		{"help subcommand", []string{"help"}, Help{}},
		{"help settings", []string{"help", "settings"}, Help{text: settingsUsage}},
		{"help resolve", []string{"help", "resolve"}, Help{text: resolveUsage}},
		{"version subcommand", []string{"version"}, Version{}},
		{"version --help", []string{"version", "--help"}, Help{}},
		{"subcommand after an option", []string{"--auto-apply", "resolve"}, Resolve{autoApply: true, paths: []string{}}},
		{"reserved word before --", []string{"resolve", "--", "help"}, Resolve{paths: []string{"help"}}},
		{"-- help b", []string{"--", "help", "b"}, Diff{left: "help", right: "b"}},
		{"-- help version", []string{"--", "help", "version"}, Diff{left: "help", right: "version"}},
		{"options before --", []string{"-o", "M", "--", "help", "L", "R"}, Merge{base: "help", local: "L", remote: "R", output: "M"}},
		{"help not first is a path", []string{"a", "help"}, Diff{left: "a", right: "help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Select(parse(t, tt.args...))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestSelectErrors(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		msg      string // substring of the message
		settings bool   // the settings usage, not the general one
	}{
		// Ported from the old parseArgs tests.
		{"output without paths", []string{"-o", "m"}, "-o and --auto-apply need BASE LOCAL REMOTE", false},
		{"auto apply without paths", []string{"--auto-apply"}, "-o and --auto-apply need BASE LOCAL REMOTE", false},
		{"one path", []string{"a"}, "got 1", false},
		{"four paths", []string{"a", "b", "c", "d", "-o", "m"}, "got 4", false},
		{"merge without output", []string{"b", "l", "r"}, "needs -o", false},
		{"output in diff", []string{"a", "b", "-o", "m"}, "only valid for a 3-way merge", false},
		{"auto apply in diff", []string{"a", "b", "--auto-apply"}, "only valid for a 3-way merge", false},
		{"resolve with output", []string{"resolve", "-o", "m"}, "-o is not valid with resolve", false},

		// New.
		{"help with an unknown topic", []string{"help", "nope"}, `unknown help topic "nope"`, false},
		{"version with an argument", []string{"version", "x"}, "version takes no arguments", false},
		{"settings list --theme dark", []string{"settings", "list", "--theme", "dark"}, "--theme is not valid with settings", true},
		{"--theme dark settings list", []string{"--theme", "dark", "settings", "list"}, "--theme is not valid with settings", true},
		{"settings -o", []string{"settings", "-o", "m"}, "-o is not valid with settings", true},
		{"one path after --", []string{"--", "help"}, "got 1", false},
		{"show with output", []string{"show", "-o", "m"}, "-o is not valid with show", false},
		{"show with auto apply", []string{"show", "--auto-apply"}, "--auto-apply is not valid with show", false},
		{"show two revisions", []string{"show", "a", "b"}, "show takes one revision, got 2", false},
		{"show paths without --", []string{"show", "v1", "src"}, "put PATHs after --", false},
		{"show a range", []string{"show", "a..b"}, "not the range", false},
		{"show a three-dot range", []string{"show", "a...b"}, "not the range", false},
		{"log with output", []string{"log", "-o", "m"}, "-o is not valid with log", false},
		{"log with auto apply", []string{"log", "--auto-apply"}, "--auto-apply is not valid with log", false},
		{"log two ranges", []string{"log", "a", "b"}, "log takes one range, got 2", false},
		{"log ^REV", []string{"log", "^a"}, "^REV is not supported", false},
		{"-n with a diff", []string{"a", "b", "-n", "3"}, "-n is only valid with log", false},
		{"-n with a merge", []string{"b", "l", "r", "-o", "m", "-n", "3"}, "-n is only valid with log", false},
		{"-n with scratch", []string{"-n", "3"}, "-n is only valid with log", false},
		{"-n with resolve", []string{"resolve", "-n", "3"}, "-n is only valid with log", false},
		{"-n with show", []string{"show", "-n", "3"}, "-n is only valid with log", false},
		{"-n with compare", []string{"compare", "a", "-n", "3"}, "-n is only valid with log", false},
		{"compare with output", []string{"compare", "a", "-o", "m"}, "-o is not valid with compare", false},
		{"compare with auto apply", []string{"compare", "a", "--auto-apply"}, "--auto-apply is not valid with compare", false},
		{"compare without a revision", []string{"compare"}, "compare needs a revision", false},
		{"compare without a revision, paths", []string{"compare", "--", "src"}, "compare needs a revision", false},
		{"compare three revisions", []string{"compare", "a", "b", "c"}, "two revisions at most, got 3", false},
		{"compare a range and a revision", []string{"compare", "a..b", "c"}, "not both", false},
		{"compare a revision and a range", []string{"compare", "a", "b...c"}, "not both", false},
		{"compare ^REV", []string{"compare", "^a", "b"}, "^REV is not supported", false},
		{"show an empty revision", []string{"show", ""}, "show: an empty revision", false},
		{"show ^REV", []string{"show", "^a"}, "^REV is not supported", false},
		{"log an empty range", []string{"log", ""}, "log: an empty revision", false},
		{"compare an empty revision", []string{"compare", "a", ""}, "compare: an empty revision", false},
		{"-n with settings", []string{"settings", "-n", "3"}, "-n is only valid with log", true},
		{"-n with help", []string{"help", "-n", "3"}, "-n is only valid with log", false},
		{"-n with version", []string{"version", "-n", "3"}, "-n is only valid with log", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Select(parse(t, tt.args...))
			ue := wantUsageError(t, err, tt.msg)
			if got := ue.Usage == settingsUsage; got != tt.settings {
				t.Errorf("settings usage = %v, want %v", got, tt.settings)
			}
		})
	}
}

// TestSelectReservedWords checks every reserved word is a subcommand only
// as the first positional before "--".
func TestSelectReservedWords(t *testing.T) {
	for word := range subcommands {
		if cmd, err := Select(parse(t, "--", word, "b")); err != nil || !reflect.DeepEqual(cmd, Diff{left: word, right: "b"}) {
			t.Errorf("-- %s b = %#v, %v; want a diff", word, cmd, err)
		}
		if cmd, err := Select(parse(t, "./"+word, "b")); err != nil || !reflect.DeepEqual(cmd, Diff{left: "./" + word, right: "b"}) {
			t.Errorf("./%s b = %#v, %v; want a diff", word, cmd, err)
		}
		if cmd, err := Select(parse(t, "a", word)); err != nil || !reflect.DeepEqual(cmd, Diff{left: "a", right: word}) {
			t.Errorf("a %s = %#v, %v; want a diff", word, cmd, err)
		}
		alone := []string{word}
		switch word { // needs an argument
		case "compare":
			alone = append(alone, "main")
		case "completion":
			alone = append(alone, "bash")
		}
		if cmd, err := Select(parse(t, alone...)); err != nil {
			t.Errorf("%s alone: %v", word, err)
		} else if _, isDiff := cmd.(Diff); isDiff {
			t.Errorf("%s alone = %#v; want the subcommand", word, cmd)
		}
	}
}

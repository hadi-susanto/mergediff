package command

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/config"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// fake is an Env whose window records what it was asked to open, and
// whose config file is in a fresh temporary directory.
type fake struct {
	env            Env
	stdout, stderr bytes.Buffer
	opened         session.Session
	cfg            config.Config
	configPath     string
}

func newFake(t *testing.T, code int) *fake {
	t.Helper()
	f := &fake{configPath: filepath.Join(t.TempDir(), "mergediff", "config.toml")}
	f.env = Env{
		Stdout:     &f.stdout,
		Stderr:     &f.stderr,
		Getwd:      os.Getwd,
		ConfigPath: func() (string, error) { return f.configPath, nil },
		Version:    "2026-11-19 (a1b2c3d)",
		OpenWindow: func(s session.Session, c config.Config) int { f.opened, f.cfg = s, c; return code },
	}
	return f
}

// reset forgets the previous run's output and window.
func (f *fake) reset() {
	f.stdout.Reset()
	f.stderr.Reset()
	f.opened = nil
}

// parse parses args or fails the test.
func parse(t *testing.T, args ...string) cliargs.Option {
	t.Helper()
	opt, err := cliargs.Parse(args)
	if err != nil {
		t.Fatalf("Parse(%q): %v", args, err)
	}
	return opt
}

// wantUsageError checks that err is a *UsageError whose message contains
// msg, and returns it.
func wantUsageError(t *testing.T, err error, msg string) *UsageError {
	t.Helper()
	var ue *UsageError
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v, want a usage error", err)
	}
	if !strings.Contains(ue.Msg, msg) {
		t.Fatalf("err = %q, want it to mention %q", ue.Msg, msg)
	}
	return ue
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// commandFlags is every command's flags value, by command word ("" is the
// command line without a subcommand).
var commandFlags = map[string]flags{
	"": windowFlags, "help": helpFlags, "version": versionFlags, "settings": settingsFlags,
	"resolve": resolveFlags, "show": showFlags, "log": logFlags, "compare": compareFlags,
}

// TestFlagsAcceptsEveryFlag checks every command's flags value answers for
// every flag of cliargs (accepts panics on one it does not handle) and that
// every subcommand has one.
func TestFlagsAcceptsEveryFlag(t *testing.T) {
	for word := range subcommands {
		if _, ok := commandFlags[word]; !ok {
			t.Errorf("subcommand %s has no entry in commandFlags", word)
		}
	}
	for word, f := range commandFlags {
		for _, fl := range cliargs.Flags() {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%q accepts %s: %v", word, fl.Long, r)
					}
				}()
				f.accepts(fl)
			}()
		}
	}
}

// flagArgs is fl given on a command line, with a value when it takes one.
func flagArgs(fl cliargs.FlagInfo) []string {
	switch {
	case !fl.TakesValue:
		return []string{fl.Long}
	case len(fl.Values) > 0:
		return []string{fl.Long, fl.Values[0]}
	}
	return []string{fl.Long, "1"}
}

// TestFlagsMatchSelect checks each flags value says what Select does: a flag
// it accepts is not a usage error, any other is (but --help, which every
// command takes, if only to ignore it).
func TestFlagsMatchSelect(t *testing.T) {
	// args a command is valid with, before the flag under test.
	valid := map[string][]string{
		"":         {"b", "l", "r", "-o", "m"}, // a merge takes every window flag
		"help":     {"help"},
		"version":  {"version"},
		"settings": {"settings", "path"},
		"resolve":  {"resolve"},
		"show":     {"show"},
		"log":      {"log"},
		"compare":  {"compare", "main"},
	}
	for word, f := range commandFlags {
		for _, fl := range cliargs.Flags() {
			args := append(slices.Clone(valid[word]), flagArgs(fl)...)
			if word == "" && fl.Long == "--output" {
				args = append([]string{"b", "l", "r"}, flagArgs(fl)...)
			}
			_, err := Select(parse(t, args...))
			var ue *UsageError
			want := f.accepts(fl) || fl.Long == "--help" // help ignores --help: valid, not offered
			if got := !errors.As(err, &ue); got != want {
				t.Errorf("%q: accepts(%s) = %v, but Select(%q) = %v", word, fl.Long, f.accepts(fl), args, err)
			}
		}
	}
}

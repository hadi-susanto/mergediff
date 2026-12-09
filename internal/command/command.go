// Package command holds mergediff's commands: Select picks one from a
// parsed command line (internal/cliargs) and checks its arguments, and
// Run executes it. It never imports Wails: the window is opened through
// Env.OpenWindow, which main supplies.
package command

import (
	"fmt"
	"io"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/config"
	"github.com/hadi-susanto/mergediff/internal/session"
)

// Process exit codes.
const (
	ExitOK     = 0 // merge saved and resolved, or diff closed
	ExitCancel = 1 // cancelled, or closed with unresolved conflicts / unsaved changes
	ExitError  = 2 // usage or I/O error
)

// Command is one thing mergediff can do. Run returns the exit code, or an
// error that main reports with exit code 2 (with the usage text for a
// *UsageError). A command writes its normal output to env.Stdout itself.
type Command interface {
	Run(env Env) (int, error)
}

// Env is what commands need from the process. main supplies the real
// ones; tests supply fakes.
type Env struct {
	Stdout, Stderr io.Writer
	Getwd          func() (string, error)
	// ConfigPath locates the config file; an error means there is none
	// (settings then use their defaults when a window opens).
	ConfigPath func() (string, error)
	// Version is the build version, e.g. "2026-11-19 (a1b2c3d)".
	Version string
	// OpenWindow opens the main window and blocks until it closes,
	// returning the exit code.
	OpenWindow func(session.Session, config.Config) int
}

// UsageError is a command-line mistake. main prints "mergediff: Msg", a
// blank line and Usage (the general usage text when empty), and exits 2.
type UsageError struct {
	Msg   string
	Usage string
}

func (e *UsageError) Error() string { return e.Msg }

// usageFor is a usage error that prints usage (a command's own; "" is
// the general one).
func usageFor(usage, format string, args ...any) *UsageError {
	return &UsageError{Msg: fmt.Sprintf(format, args...), Usage: usage}
}

func usagef(format string, args ...any) error { return usageFor("", format, args...) }

// errMaxCount is the message for -n given to a command other than log.
const errMaxCount = "-n is only valid with log"

// revProblem checks a revision or range given to show, log or compare (cmd)
// and returns what is wrong with it, or "". An empty one would otherwise
// quietly mean HEAD, and ^REV is git log syntax mergediff does not take.
func revProblem(cmd, rev string) string {
	switch {
	case rev == "":
		return cmd + ": an empty revision"
	case strings.HasPrefix(rev, "^"):
		return "^REV is not supported: use A..B"
	}
	return ""
}

// flags says which of the options -o, --auto-apply, -n and the settings
// flags a command takes; the others are usage errors (rejectFlags).
type flags struct {
	cmd   string // the command, as named in the messages
	usage string // the usage printed with the error ("" is the general one)
	// outputWhy, when set, says why -o is not valid (": it only reads
	// the repository").
	outputWhy string
	autoApply bool // takes --auto-apply
	maxCount  bool // takes -n
	settings  bool // takes the settings flags
	// settingsHint points a rejected settings flag at "settings set".
	settingsHint bool
}

// rejectFlags returns a usage error naming the first option of opt that
// f's command does not take, in the order -o, --auto-apply, -n, the
// settings flags; nil when there is none.
func rejectFlags(opt cliargs.Option, f flags) error {
	s := opt.Settings()
	switch {
	case opt.HasOutput():
		return usageFor(f.usage, "-o is not valid with %s%s", f.cmd, f.outputWhy)
	case opt.AutoApply() && !f.autoApply:
		return usageFor(f.usage, "--auto-apply is not valid with %s", f.cmd)
	case opt.MaxCount() > 0 && !f.maxCount:
		return usageFor(f.usage, errMaxCount)
	case len(s) > 0 && !f.settings && f.settingsHint:
		// Point at the command that does what the flag would.
		return usageFor(f.usage, "--%s is not valid with %s; to save it, use: mergediff settings set %s %s",
			s[0].Key, f.cmd, s[0].Key, s[0].Value)
	case len(s) > 0 && !f.settings:
		return usageFor(f.usage, "--%s is not valid with %s", s[0].Key, f.cmd)
	}
	return nil
}

// splitPaths splits a Git command's positionals (args, after the command
// word) at "--": what comes before it, and the PATHs after it.
func splitPaths(opt cliargs.Option, args []string) (before, paths []string) {
	// DashDash is an index into the positionals, which started with the
	// command word.
	if dd := opt.DashDash(); dd >= 0 {
		return args[:dd-1], args[dd-1:]
	}
	return args, nil
}

// readOnly is why -o is not valid with a command that only reads Git.
const readOnly = ": it only reads the repository"

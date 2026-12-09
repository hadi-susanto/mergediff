// Package cliargs splits mergediff's command line into flags and positional
// arguments. It knows the flags (one table, including the settings flags of
// config.Registry) but nothing about commands: which command runs and which
// arguments it accepts is decided by internal/command.
package cliargs

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/config"
)

// Option is a parsed command line. It is immutable: its fields are
// unexported and the slice getters return copies.
type Option struct {
	positionals []string
	// dashDash is the index in positionals of the first argument after
	// "--" (len(positionals) when nothing followed it), or -1 without "--".
	dashDash int
	// output is the -o / --output value; Parse rejects an empty one, so
	// "" means the flag was not given.
	output string
	// maxCount is the -n / --max-count value; Parse rejects one below 1, so
	// 0 means the flag was not given.
	maxCount  int
	autoApply bool
	help      bool
	version   bool
	settings  []Setting
}

// Setting is one --KEY VALUE settings flag.
type Setting struct{ Key, Value string }

// Positionals returns the arguments that are not flags, in order,
// including those after "--".
func (o Option) Positionals() []string { return slices.Clone(o.positionals) }

// DashDash returns the index in Positionals of the first argument given
// after "--", or -1 when there was no "--". A positional before that index
// may be a subcommand; one at or after it is always a path.
func (o Option) DashDash() int { return o.dashDash }

// Output returns the -o / --output value ("" when not given).
func (o Option) Output() string { return o.output }

// HasOutput reports whether -o / --output was given.
func (o Option) HasOutput() bool { return o.output != "" }

// MaxCount returns the -n / --max-count value (0 when not given).
func (o Option) MaxCount() int { return o.maxCount }

// AutoApply reports whether --auto-apply was given.
func (o Option) AutoApply() bool { return o.autoApply }

// Help reports whether -h / --help was given.
func (o Option) Help() bool { return o.help }

// Version reports whether -v / --version was given.
func (o Option) Version() bool { return o.version }

// Settings returns the settings flags in the order given.
func (o Option) Settings() []Setting { return slices.Clone(o.settings) }

// UsageError is a command-line mistake: main reports it with the usage text
// and exit code 2.
type UsageError struct {
	Msg string
	Err error // the cause, if any (e.g. config.ErrBadValue)
}

func (e *UsageError) Error() string { return e.Msg }

func (e *UsageError) Unwrap() error { return e.Err }

// usagef formats a UsageError; a %w argument becomes its cause.
func usagef(format string, args ...any) error {
	err := fmt.Errorf(format, args...)
	return &UsageError{Msg: err.Error(), Err: errors.Unwrap(err)}
}

// flag is one entry of the flag table.
type flag struct {
	takesValue bool
	// missing is the message when a value-taking flag has none.
	missing string
	// set records the flag; name is as typed (e.g. "-o" or "--output").
	set func(o *Option, name, value string) error
}

var (
	autoApply = flag{set: func(o *Option, _, _ string) error { o.autoApply = true; return nil }}
	help      = flag{set: func(o *Option, _, _ string) error { o.help = true; return nil }}
	version   = flag{set: func(o *Option, _, _ string) error { o.version = true; return nil }}
)

var output = flag{takesValue: true, missing: "%s needs a file name", set: func(o *Option, name, value string) error {
	if value == "" {
		return usagef("%s needs a file name", name)
	}
	if o.output != "" {
		return usagef("%s given more than once", name)
	}
	o.output = value
	return nil
}}

var maxCount = flag{takesValue: true, missing: "%s needs a number", set: func(o *Option, name, value string) error {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return usagef("%s needs a number of commits (1 or more), got %q", name, value)
	}
	if o.maxCount != 0 {
		return usagef("%s given more than once", name)
	}
	o.maxCount = n
	return nil
}}

// gitLogOptions are git log options people may try with mergediff log; the
// error for one says what log takes instead.
var gitLogOptions = map[string]bool{
	"--author": true, "--since": true, "--until": true, "--after": true, "--before": true,
	"--grep": true, "-S": true, "-G": true, "--all": true, "--graph": true, "--oneline": true,
	"--first-parent": true, "--follow": true, "-p": true, "--patch": true, "--stat": true,
}

// entry is one flag of the table, under its names.
type entry struct {
	long, short string // "--output", "-o" ("" when none)
	f           flag
}

// table is every flag but the settings flags, which come from
// config.Registry. Parsing (lookup) and the listing (Flags) both read it.
var table = []entry{
	{"--output", "-o", output},
	{"--max-count", "-n", maxCount},
	{"--auto-apply", "", autoApply},
	{"--help", "-h", help},
	{"--version", "-v", version},
}

// FlagInfo describes one flag (for shell completion).
type FlagInfo struct {
	Long, Short string // "--output", "-o" ("" when none)
	TakesValue  bool
	Setting     bool     // a config.Registry flag
	Values      []string // a settings flag's allowed values
}

// Flags returns every flag: the table's in order, then the settings flags
// in registry order.
func Flags() []FlagInfo {
	var fs []FlagInfo
	for _, e := range table {
		fs = append(fs, FlagInfo{Long: e.long, Short: e.short, TakesValue: e.f.takesValue})
	}
	for _, s := range config.Registry {
		if s.Flag {
			fs = append(fs, FlagInfo{Long: "--" + s.Key, TakesValue: true, Setting: true, Values: slices.Clone(s.Values)})
		}
	}
	return fs
}

// lookup returns the flag a name (without "=value") stands for.
func lookup(name string) (flag, bool) {
	for _, e := range table {
		if name == e.long || (e.short != "" && name == e.short) {
			return e.f, true
		}
	}
	key, ok := strings.CutPrefix(name, "--")
	if !ok {
		return flag{}, false
	}
	s, err := config.Lookup(key)
	if err != nil || !s.Flag {
		return flag{}, false
	}
	return settingFlag(s), true
}

// settingFlag is the --KEY VALUE flag of a registered setting.
func settingFlag(s config.Setting) flag {
	return flag{
		takesValue: true,
		missing:    "%s needs a value (" + strings.Join(s.Values, ", ") + ")",
		set: func(o *Option, name, value string) error {
			if err := s.Validate(value); err != nil {
				return usagef("%s: %w", name, err)
			}
			if slices.ContainsFunc(o.settings, func(x Setting) bool { return x.Key == s.Key }) {
				return usagef("%s given more than once", name)
			}
			o.settings = append(o.settings, Setting{s.Key, value})
			return nil
		},
	}
}

// Parse splits args (without the program name) into flags and positional
// arguments. Flags may appear before, between or after the positionals,
// because Git's mergetool command puts "-o MERGED" last; "--" ends the
// flags and "-" alone is positional.
func Parse(args []string) (Option, error) {
	o := Option{dashDash: -1}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			o.dashDash = len(o.positionals)
			o.positionals = append(o.positionals, args[i+1:]...)
			return o, nil
		case arg == "-" || !strings.HasPrefix(arg, "-"):
			o.positionals = append(o.positionals, arg)
			continue
		}
		name, value, inline := strings.Cut(arg, "=")
		f, ok := lookup(name)
		switch {
		case !ok:
			if gitLogOptions[name] {
				return Option{}, usagef("unknown option %s: mergediff log takes only a range, -n and PATHs; its window filters the commits it lists", arg)
			}
			return Option{}, usagef("unknown option %s", arg)
		case inline && !f.takesValue:
			return Option{}, usagef("%s does not take a value", name)
		case !inline && f.takesValue:
			if i+1 >= len(args) {
				return Option{}, usagef(f.missing, name)
			}
			i++
			value = args[i]
		}
		if err := f.set(&o, name, value); err != nil {
			return Option{}, err
		}
	}
	return o, nil
}

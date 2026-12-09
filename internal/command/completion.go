package command

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"text/template"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
	"github.com/hadi-susanto/mergediff/internal/config"
)

// Completion is "mergediff completion SHELL": it prints SHELL's completion
// script, generated from the commands, flags and settings it completes.
type Completion struct{ shell string }

// completionTemplates holds one script template per shell,
// completion/mergediff.SHELL.tmpl.
//
//go:embed completion/*.tmpl
var completionTemplates embed.FS

// completionShells returns the shells that have a template, sorted.
func completionShells() []string {
	names, err := fs.Glob(completionTemplates, "completion/mergediff.*.tmpl")
	if err != nil {
		panic(err) // only for a malformed pattern
	}
	shells := make([]string, len(names))
	for i, n := range names {
		shells[i] = strings.TrimSuffix(strings.TrimPrefix(path.Base(n), "mergediff."), ".tmpl")
	}
	return shells
}

// completionInstall is the usage's line for loading each shell's script.
var completionInstall = map[string]string{
	"bash": `bash  source <(mergediff completion bash)      (in ~/.bashrc to keep it)`,
	"zsh":  `zsh   mergediff completion zsh > "${fpath[1]}/_mergediff"`,
	"fish": `fish  mergediff completion fish > ~/.config/fish/completions/mergediff.fish`,
}

// completionUsage is "mergediff help completion" and "mergediff completion
// --help".
var completionUsage = makeCompletionUsage()

func makeCompletionUsage() string {
	var install strings.Builder
	for _, sh := range completionShells() {
		fmt.Fprintf(&install, "  %s\n", completionInstall[sh])
	}
	return `Usage:
  mergediff completion SHELL

Prints the completion script for SHELL (` + orList(completionShells()) + `) on stdout. Once it is
loaded, Tab completes mergediff's commands, options and settings and, for
show, log and compare, Git revisions and ranges (inside a Git working tree).
Generate it again after upgrading mergediff.

Load it:
` + install.String() + `
The README's "Shell completion" section has the full setup.

Exit codes:
  0  the script was printed
  2  usage error, or the script could not be written
`
}

// orList joins words as "a", "a or b", "a, b or c".
func orList(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " or " + words[len(words)-1]
}

var completionFlags = flags{cmd: "completion", usage: completionUsage, help: true}

// newCompletion checks "mergediff completion SHELL"; args are the
// positionals after "completion". It must not read subcommands, whose
// initializer refers to it.
func newCompletion(opt cliargs.Option, args []string) (Command, error) {
	if cmd, err := checkFlags(opt, completionFlags); cmd != nil || err != nil {
		return cmd, err
	}
	shells := completionShells()
	switch {
	case len(args) != 1:
		return nil, usageFor(completionUsage, "completion takes one shell (%s), got %d", orList(shells), len(args))
	case !slices.Contains(shells, args[0]):
		return nil, usageFor(completionUsage, "unsupported shell %q: expected %s", args[0], orList(shells))
	}
	return Completion{shell: args[0]}, nil
}

// Run writes the script to env.Stdout. It is generated in full first, so a
// template mistake writes nothing.
func (c Completion) Run(env Env) (int, error) {
	name := "mergediff." + c.shell + ".tmpl"
	tmpl, err := template.New(name).
		Funcs(template.FuncMap{
			"words": func(w []string) string { return strings.Join(w, " ") },
			"alt":   func(w []string) string { return strings.Join(w, "|") },
		}).
		ParseFS(completionTemplates, "completion/"+name)
	if err != nil {
		return ExitError, fmt.Errorf("completion %s: %w", c.shell, err)
	}
	var b bytes.Buffer
	if err := tmpl.Execute(&b, newCompletionData()); err != nil {
		return ExitError, fmt.Errorf("completion %s: %w", c.shell, err)
	}
	if _, err := env.Stdout.Write(b.Bytes()); err != nil {
		return ExitError, fmt.Errorf("write the %s completion script: %w", c.shell, err)
	}
	return ExitOK, nil
}

// completionData is what the templates complete, from the data the commands
// themselves use. Flag lists hold every name of each flag ("--output",
// "-o").
type completionData struct {
	Subcommands      []string // the reserved words
	HelpTopics       []string
	SettingsCommands []string
	Settings         []completionSetting // every setting (settings get / set / unset)
	Shells           []string
	TopFlags         []string            // the flags valid without a subcommand
	Commands         []completionCommand // each subcommand's flags
	ValueFlags       []string            // the flags that take a value
	FileFlags        []string            // the flags whose value is a file
	SettingFlags     []completionSetting // the --KEY flags, by key
}

type completionCommand struct {
	Name  string
	Flags []string
}

type completionSetting struct {
	Key    string
	Values []string
}

// subcommandFlags is each subcommand's flags value.
var subcommandFlags = map[string]flags{
	"help": helpFlags, "version": versionFlags, "settings": settingsFlags, "resolve": resolveFlags,
	"show": showFlags, "log": logFlags, "compare": compareFlags, "completion": completionFlags,
}

func newCompletionData() completionData {
	d := completionData{
		Subcommands:      slices.Sorted(maps.Keys(subcommands)),
		HelpTopics:       slices.Sorted(maps.Keys(helpTopics)),
		SettingsCommands: slices.Sorted(maps.Keys(settingsArgs)),
		Shells:           completionShells(),
		TopFlags:         flagNames(windowFlags),
	}
	for _, s := range config.Registry {
		d.Settings = append(d.Settings, completionSetting{s.Key, s.Values})
	}
	for _, name := range d.Subcommands {
		d.Commands = append(d.Commands, completionCommand{name, flagNames(subcommandFlags[name])})
	}
	for _, fl := range cliargs.Flags() {
		if !fl.TakesValue {
			continue
		}
		d.ValueFlags = append(d.ValueFlags, names(fl)...)
		switch {
		case fl.Setting:
			d.SettingFlags = append(d.SettingFlags, completionSetting{strings.TrimPrefix(fl.Long, "--"), fl.Values})
		case fl.Long == "--output":
			d.FileFlags = append(d.FileFlags, names(fl)...)
		}
	}
	return d
}

// flagNames returns every name of the flags f's command takes.
func flagNames(f flags) []string {
	var ns []string
	for _, fl := range cliargs.Flags() {
		if f.accepts(fl) {
			ns = append(ns, names(fl)...)
		}
	}
	return ns
}

// names returns fl's long name, then its short one if it has one.
func names(fl cliargs.FlagInfo) []string {
	if fl.Short == "" {
		return []string{fl.Long}
	}
	return []string{fl.Long, fl.Short}
}

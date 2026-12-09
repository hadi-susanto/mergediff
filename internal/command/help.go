package command

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
)

// Help prints the general usage, or a command's own.
type Help struct{ text string }

// Run prints the help text.
func (h Help) Run(env Env) (int, error) {
	text := h.text
	if text == "" {
		text = Usage
	}
	fmt.Fprint(env.Stdout, text)
	return ExitOK, nil
}

// helpTopics are the topics "mergediff help TOPIC" knows.
var helpTopics = map[string]string{
	"settings":   settingsUsage,
	"resolve":    resolveUsage,
	"show":       showUsage,
	"log":        logUsage,
	"compare":    compareUsage,
	"completion": completionUsage,
}

// helpFlags: help prints its topic whatever --help says, and takes no
// other option.
var helpFlags = flags{cmd: "help"}

// newHelp checks "mergediff help [TOPIC]"; args are the positionals after
// "help".
func newHelp(opt cliargs.Option, args []string) (Command, error) {
	if err := rejectFlags(opt, helpFlags); err != nil {
		return nil, err
	}
	switch len(args) {
	case 0:
		return Help{}, nil
	case 1:
		if text, ok := helpTopics[args[0]]; ok {
			return Help{text: text}, nil
		}
		return nil, usagef("unknown help topic %q (known: %s)", args[0], strings.Join(slices.Sorted(maps.Keys(helpTopics)), ", "))
	}
	return nil, usagef("help takes at most one topic, got %d", len(args))
}

package command

import (
	"fmt"

	"github.com/hadi-susanto/mergediff/internal/cliargs"
)

// Version prints "mergediff <version>".
type Version struct{}

// Run prints the version.
func (Version) Run(env Env) (int, error) {
	fmt.Fprintf(env.Stdout, "mergediff %s\n", env.Version)
	return ExitOK, nil
}

// versionFlags: --help shows the general usage; --version is the command
// itself.
var versionFlags = flags{cmd: "version", help: true, version: true}

// newVersion checks "mergediff version"; --help shows the general usage.
func newVersion(opt cliargs.Option, args []string) (Command, error) {
	if cmd, err := checkFlags(opt, versionFlags); cmd != nil || err != nil {
		return cmd, err
	}
	if len(args) > 0 {
		return nil, usagef("version takes no arguments, got %d", len(args))
	}
	return Version{}, nil
}

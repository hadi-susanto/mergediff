package command

import (
	"fmt"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/config"
)

// Usage is the general help text; the settings flags come from
// config.Registry, the completion shells from the embedded templates.
var Usage = `Usage:
  mergediff BASE LOCAL REMOTE -o MERGED [--auto-apply]    3-way merge
  mergediff LEFT RIGHT                                    2-way diff (editable)
  mergediff LEFTDIR RIGHTDIR                              compare two directories (git difftool -d)
  mergediff                                               scratch diff: paste text into both panes
  mergediff resolve [--auto-apply] [--] [PATH...]         list Git's merge conflicts and resolve them
  mergediff show [REV] [-- PATH...]                       show one Git commit: its files and their diffs
  mergediff log [RANGE] [-n N] [-- PATH...]               browse Git history: commits, their files and diffs
  mergediff compare A [B] [-- PATH...]                    compare two Git revisions: the files that differ
  mergediff settings [list | get KEY | set KEY VALUE | unset KEY | path]
                                                          view or change saved settings
` + fmt.Sprintf("  %-56s%s\n", "mergediff completion "+strings.Join(completionShells(), "|"), "print a shell completion script") + `  mergediff help [COMMAND]                                this help, or one command's help
  mergediff version | --version                           print the version
  mergediff --help

help, version, settings, resolve, show, log, compare and completion are reserved
words: as the first path they name a command. For a file with one of these names,
put -- before the paths (preferred) or write ./NAME; options go before --:
  mergediff -- help other.txt
  mergediff -o MERGED -- help local remote

mergediff help COMMAND (or COMMAND --help) describes one command in full:
resolve, show, log, compare, settings or completion.

Options:
  -o, --output MERGED   file the merge result is written to (required for a merge)
  -n, --max-count N     log: at most N commits
      --auto-apply      apply all non-conflicting changes when a merge opens
  -h, --help            show this help
  -v, --version         print the version
      --                end of options (for paths starting with "-")

` + settingsFlagsUsage() + `
Exit codes:
  0  merge saved with all conflicts resolved, diff, directory, scratch, show,
     log or compare window closed, settings command done, no conflicts left
     when resolve closes (or none to resolve), log with no commits to show
  1  cancelled, or closed with unresolved conflicts or unsaved changes
  2  usage or I/O error; resolve, show, log, compare: not in a Git working
     tree, Git missing or older than 2.11; show, log, compare: unknown
     revision; log, compare: no commits yet; compare: no merge base
`

// windowSettingsNote is the line a command's own help has in place of the
// settings flags, which the general usage describes.
func windowSettingsNote() string {
	var keys []string
	for _, s := range config.Registry {
		if s.Flag {
			keys = append(keys, "--"+s.Key)
		}
	}
	return "Window settings (" + strings.Join(keys, ", ") + ") work as with any window:\nsee mergediff --help.\n"
}

// settingsFlagsUsage describes the --KEY VALUE flags of the registered settings.
func settingsFlagsUsage() string {
	var b strings.Builder
	b.WriteString("Settings (override the config file for this run):\n")
	for _, s := range config.Registry {
		if !s.Flag {
			continue
		}
		fmt.Fprintf(&b, "      --%s %s\n", s.Key, strings.Join(s.Values, "|"))
		fmt.Fprintf(&b, "                        %s (default %s)\n", s.Doc, s.Default)
	}
	return b.String()
}

const settingsUsage = `Usage:
  mergediff settings [list]           show every setting, its value and where it comes from
  mergediff settings get KEY          print one setting's value
  mergediff settings set KEY VALUE    save a setting in the config file
  mergediff settings unset KEY        remove a setting from the config file (back to its default)
  mergediff settings path             print the config file location

Comments and other lines in the config file are kept when it is changed.
`

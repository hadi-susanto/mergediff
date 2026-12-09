package session

import (
	"path/filepath"
	"strings"
)

// The kinds of window: the last part of every View.Title, one word each.
const (
	KindMerge     = "Merge"
	KindDiff      = "Diff"
	KindScratch   = "Scratch"
	KindFolders   = "Folders"
	KindConflicts = "Conflicts"
	KindChanges   = "Changes"
	KindCommit    = "Commit"
	KindHistory   = "History"
	KindCompare   = "Compare"
)

// Title is a window's title (View.Title): its subject, most specific part
// first, then its kind, joined by " · ", e.g. "main.go · Diff". Scratch has
// no subject: "Scratch". The window layer adds the app name.
func Title(kind string, subject ...string) string {
	return strings.Join(append(subject, kind), " · ")
}

// PairName names two files or folders by their base names: one name when
// both are equal, else "left ↔ right". Relative paths ("." included) are
// named after the folder they resolve to.
func PairName(left, right string) string {
	l, r := baseName(left), baseName(right)
	if l == r {
		return l
	}
	return l + " ↔ " + r
}

func baseName(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return filepath.Base(p)
}

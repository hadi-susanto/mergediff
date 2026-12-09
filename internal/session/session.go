// Package session loads what a window shows and serves its calls: the
// texts, chunks, initial result, language and line-ending style of a diff
// or merge, or a directory comparison. Each kind of window has its own
// type (DiffSession, ReadOnlyDiffSession, ScratchSession, MergeSession,
// DirDiffSession) behind the Session interface; the frontend gets their
// View. The Git windows build on it in session/history (show, log,
// compare) and session/conflicts (resolve); this package imports no Git
// package.
package session

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/merge"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

// Mode is the kind of session, for the frontend to pick its view.
type Mode string

const (
	Merge Mode = "merge"
	Diff  Mode = "diff"
	// Scratch is an editable two-way diff without files: the user pastes
	// text into both panes and compares it with Compare.
	Scratch Mode = "scratch"
	// DirDiff lists the files that differ between two directories.
	DirDiff Mode = "dirdiff"
	// Resolve lists a Git working tree's merge conflicts (mergediff resolve).
	// It stays in this block: the bindings generator orders constants from
	// different files differently from run to run.
	Resolve Mode = "resolve"
	// Show lists the files one Git commit changed (mergediff show).
	Show Mode = "show"
	// Log browses a range of Git commits (mergediff log).
	Log Mode = "log"
	// RevCompare lists the files that differ between two Git revisions
	// (mergediff compare); "Compare" is taken by the text comparison.
	RevCompare Mode = "compare"
)

// Session is what a window shows.
type Session interface {
	// View is what the frontend gets.
	View() View
	// ExitCode is the process exit code when the main window showing the
	// session closes. code is what Quit set (0 when it was not called);
	// quit reports whether it was.
	ExitCode(code int, quit bool) int
}

// The process exit codes ExitCode returns (as in internal/command, which
// imports this package).
const (
	ExitOK     = 0
	ExitCancel = 1
	ExitError  = 2
)

// ErrCannotOpen is returned for a file that cannot be shown as a text diff
// or merge: a directory comparison's error, symlink to a directory or
// large file, or a conflict of the wrong kind.
var ErrCannotOpen = errors.New("cannot be opened")

// Compare diffs two texts the way a diff session diffs LEFT and RIGHT.
// CRLF line endings are normalised first, so pasted Windows text compares
// equal to the same text with LF endings.
func Compare(left, right string) ([]merge.Chunk, error) {
	l, err := textio.Decode([]byte(left))
	if err != nil {
		return nil, fmt.Errorf("left text: %w", err)
	}
	r, err := textio.Decode([]byte(right))
	if err != nil {
		return nil, fmt.Errorf("right text: %w", err)
	}
	return diffChunks(l.Text, r.Text), nil
}

// diffChunks compares LEFT and RIGHT (LF text). The chunks are Unchanged or
// RemoteOnly, with Base ranges equal to Local ranges.
func diffChunks(left, right string) []merge.Chunk {
	ll, rl := textio.SplitLines(left), textio.SplitLines(right)
	return nonNil(merge.Merge(ll, ll, rl))
}

// DiffTexts are the panes of a diff of LEFT and RIGHT (LF text).
func DiffTexts(left, right, language string, eol textio.EOL) *Texts {
	return &Texts{Left: left, Right: right, Chunks: diffChunks(left, right), Language: language, EOL: eol.Name()}
}

func diffTitle(left, right string) string {
	l, r := filepath.Base(left), filepath.Base(right)
	if l == r {
		return l
	}
	return l + " ↔ " + r
}

// nonNil makes an empty chunk list serialise as [] rather than null.
func nonNil(chunks []merge.Chunk) []merge.Chunk {
	if chunks == nil {
		return []merge.Chunk{}
	}
	return chunks
}

// languages maps lower-case file extensions (and a few file names) to the
// language identifiers the frontend understands.
var languages = map[string]string{
	".go": "go", ".mod": "go",
	".js": "javascript", ".mjs": "javascript", ".cjs": "javascript", ".jsx": "javascript",
	".ts": "typescript", ".mts": "typescript", ".cts": "typescript", ".tsx": "typescript",
	".py": "python", ".pyi": "python",
	".rs":   "rust",
	".java": "java", ".kt": "kotlin", ".kts": "kotlin",
	".c": "cpp", ".h": "cpp", ".cc": "cpp", ".cpp": "cpp", ".cxx": "cpp", ".hpp": "cpp", ".hh": "cpp",
	".cs":  "csharp",
	".php": "php",
	".rb":  "ruby",
	".sh":  "shell", ".bash": "shell", ".zsh": "shell",
	".html": "html", ".htm": "html", ".vue": "html", ".svelte": "html",
	".css": "css", ".scss": "css", ".less": "css",
	".json": "json", ".jsonc": "json",
	".md": "markdown", ".markdown": "markdown",
	".xml": "xml", ".svg": "xml", ".xsd": "xml", ".plist": "xml", ".csproj": "xml",
	".yml": "yaml", ".yaml": "yaml",
	".toml":   "toml",
	".sql":    "sql",
	".swift":  "swift",
	".groovy": "groovy", ".gradle": "groovy",
	// Names without an extension.
	"dockerfile": "dockerfile", "containerfile": "dockerfile",
	"jenkinsfile": "groovy",
	"gemfile":     "ruby", "rakefile": "ruby", "vagrantfile": "ruby", "podfile": "ruby",
	".bashrc": "shell", ".bash_profile": "shell", ".zshrc": "shell", ".zprofile": "shell",
	".profile": "shell", ".envrc": "shell",
}

// Language returns the language identifier for path from its name, or ""
// if the name says nothing. Git's temporary mergetool files
// (main_LOCAL_123.go) keep the extension, so this works on them too.
func Language(path string) string {
	name := strings.ToLower(filepath.Base(path))
	if lang, ok := languages[name]; ok {
		return lang
	}
	return languages[filepath.Ext(name)]
}

// interpreters maps a shebang's program to a language identifier.
var interpreters = map[string]string{
	"sh": "shell", "bash": "shell", "zsh": "shell", "dash": "shell", "ksh": "shell",
	"python": "python", "python2": "python", "python3": "python",
	"node": "javascript", "deno": "typescript",
	"ruby": "ruby", "php": "php", "groovy": "groovy",
}

// DetectLanguage returns the language identifier for a file: from its name
// (Language), else from its first line (a shebang, an XML declaration,
// <?php, an HTML doctype), else "".
func DetectLanguage(path, text string) string {
	if lang := Language(path); lang != "" {
		return lang
	}
	first, _, _ := strings.Cut(text, "\n")
	first = strings.TrimSpace(strings.TrimPrefix(first, "\uFEFF"))
	lower := strings.ToLower(first)
	switch {
	case strings.HasPrefix(first, "#!"):
		return interpreters[shebangProgram(first[2:])]
	case strings.HasPrefix(lower, "<?xml"):
		return "xml"
	case strings.HasPrefix(lower, "<?php"):
		return "php"
	case strings.HasPrefix(lower, "<!doctype html"), strings.HasPrefix(lower, "<html"):
		return "html"
	}
	return ""
}

// Detect is DetectLanguage on path with the first text that tells.
func Detect(path string, texts ...string) string {
	if lang := Language(path); lang != "" {
		return lang
	}
	for _, t := range texts {
		if lang := DetectLanguage(path, t); lang != "" {
			return lang
		}
	}
	return ""
}

// shebangProgram is the program a shebang runs: "/usr/bin/env -S python3 -u"
// and "/usr/bin/python3.12" both give "python3".
func shebangProgram(line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	prog := filepath.Base(fields[0])
	if prog == "env" {
		prog = ""
		for _, f := range fields[1:] {
			if !strings.HasPrefix(f, "-") && !strings.Contains(f, "=") {
				prog = filepath.Base(f)
				break
			}
		}
	}
	// python3.12 → python3
	if i := strings.IndexByte(prog, '.'); i > 0 {
		prog = prog[:i]
	}
	return prog
}

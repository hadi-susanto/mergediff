package session

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/dirdiff"
)

// CopyChoice is one way to copy a pane's file path (the copy menu in a pane
// header). Text is what is copied; when it is empty the choice is disabled
// and Reason says why.
type CopyChoice struct {
	Kind   string `json:"kind"` // CopyName, CopyCommon, CopyRepo, CopyFull, CopyEntry, CopyLeft or CopyRight
	Label  string `json:"label"`
	Text   string `json:"text"`
	Reason string `json:"reason"`
}

// Copy choice kinds, in the order the menu lists them.
const (
	CopyName     = "name"     // the file name (the default)
	CopyCommon   = "common"   // the path below the folder both panes' files share
	CopyRepo     = "repo"     // the path from the top of the Git working tree
	CopyFull     = "full"     // the absolute path
	CopyEntry    = "entry"    // a directory comparison's entry path
	CopyLeft     = "left"     // a directory comparison's left file, absolute
	CopyRight    = "right"    // a directory comparison's right file, absolute
	CopyRevision = "revision" // a Git commit's file as "<short>:<path>"
)

// The copy choices' labels, and the reasons one is disabled.
const (
	labelName     = "File name"
	labelCommon   = "Path from common folder"
	labelRepo     = "Path from repository root"
	labelFull     = "Full path"
	labelEntry    = "Path in the comparison"
	labelLeft     = "Full path (left)"
	labelRight    = "Full path (right)"
	labelRevision = "Path at revision"

	reasonNoCommon = "no common folder"
	reasonSameFile = "both panes are the same file"
	reasonNoRepo   = "not in a Git repository"
	reasonMissing  = "the file does not exist on this side"
)

// labels are the copy choices' labels by kind.
var labels = map[string]string{
	CopyName: labelName, CopyCommon: labelCommon, CopyRepo: labelRepo, CopyFull: labelFull,
	CopyEntry: labelEntry, CopyLeft: labelLeft, CopyRight: labelRight, CopyRevision: labelRevision,
}

// NewChoice is the copy choice of kind (a Copy constant) copying text.
func NewChoice(kind, text string) CopyChoice {
	return CopyChoice{Kind: kind, Label: labels[kind], Text: text}
}

// MissingChoice is the disabled copy choice of kind for a side the file is
// missing from.
func MissingChoice(kind string) CopyChoice {
	return CopyChoice{Kind: kind, Label: labels[kind], Reason: reasonMissing}
}

// PathChoices lists the copy choices of a pane showing the file at path
// where a common folder makes no sense (a merge's result, both panes the
// same file): name, path from the repository root, full path.
func PathChoices(path string) []CopyChoice {
	return copyChoices(copyPane{path: path, hideCommon: true})
}

// paneResult names a merge window's result pane.
const paneResult = "result"

// copyPane describes the file behind a pane for copyChoices.
type copyPane struct {
	path  string // the file; "" for a side missing from a directory comparison
	other string // the other pane's file, for the common folder; "" if none
	// entry is the path in a directory comparison ("/" separators); when
	// set it is the common-folder path, and the name of a missing side.
	entry      string
	hideCommon bool // the window has only one file (merge, Show changes)
}

// copyChoices lists the copy choices for p: file name, common folder
// (unless hidden), repository and full path. Symlinks are resolved first,
// so a link into a working tree copies the real file's paths.
func copyChoices(p copyPane) []CopyChoice {
	real := ""
	if p.path != "" {
		real = realPath(p.path)
	}
	out := []CopyChoice{{Kind: CopyName, Label: labelName}}
	if real != "" {
		out[0].Text = filepath.Base(real)
	} else {
		out[0].Text = path.Base(p.entry)
	}

	if !p.hideCommon {
		c := CopyChoice{Kind: CopyCommon, Label: labelCommon}
		switch {
		case p.entry != "":
			c.Text = p.entry
		case real == "" || p.other == "":
			c.Reason = reasonNoCommon
		default:
			other := realPath(p.other)
			if other == real {
				c.Reason = reasonSameFile
			} else if rel, _, ok := commonRel(real, other); ok {
				c.Text = rel
			} else {
				c.Reason = reasonNoCommon
			}
		}
		out = append(out, c)
	}

	repo := CopyChoice{Kind: CopyRepo, Label: labelRepo}
	full := CopyChoice{Kind: CopyFull, Label: labelFull}
	if real == "" {
		repo.Reason, full.Reason = reasonMissing, reasonMissing
	} else {
		if rel, ok := repoRel(real); ok {
			repo.Text = rel
		} else {
			repo.Reason = reasonNoRepo
		}
		full.Text = real
	}
	return append(out, repo, full)
}

// realPath is p made absolute with symlinks resolved, or only absolute when
// they cannot be resolved (e.g. the file is gone).
func realPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

// commonRel returns absolute paths a and b relative to the deepest folder
// both are in, with "/" separators. Folders are compared by whole path
// elements (/a/bc and /a/b share /a). ok is false when they share only the
// filesystem root, are on different volumes, or are the same file.
func commonRel(a, b string) (relA, relB string, ok bool) {
	if a == b || filepath.VolumeName(a) != filepath.VolumeName(b) {
		return "", "", false
	}
	da := splitDir(filepath.Dir(a))
	db := splitDir(filepath.Dir(b))
	n := 0
	for n < len(da) && n < len(db) && da[n] == db[n] {
		n++
	}
	if n == 0 {
		return "", "", false
	}
	root := filepath.VolumeName(a) + string(filepath.Separator) + filepath.Join(da[:n]...)
	ra, errA := filepath.Rel(root, a)
	rb, errB := filepath.Rel(root, b)
	if errA != nil || errB != nil {
		return "", "", false
	}
	return filepath.ToSlash(ra), filepath.ToSlash(rb), true
}

// splitDir splits an absolute folder into its elements, without the volume
// and root ("/a/b" → ["a", "b"], "/" → []).
func splitDir(dir string) []string {
	rest := strings.TrimPrefix(dir, filepath.VolumeName(dir))
	var out []string
	for _, e := range strings.Split(rest, string(filepath.Separator)) {
		if e != "" {
			out = append(out, e)
		}
	}
	return out
}

// repoRel returns absolute path p relative to the top of the Git working
// tree containing it, with "/" separators: the nearest folder above p
// holding a .git entry (a directory, or a file for worktrees and
// submodules). No git process is run.
func repoRel(p string) (string, bool) {
	for dir := filepath.Dir(p); ; {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return "", false
			}
			return filepath.ToSlash(rel), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// CopyChoices lists the copy choices for the file behind side ("left" or
// "right"): its current file (Load switches it), or the entry path of a
// directory comparison while the window still shows that entry.
func (s *DiffSession) CopyChoices(side string) ([]CopyChoice, error) {
	i, err := sideIndex(side)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := copyPane{path: s.sides[i].path, other: s.sides[1-i].path}
	if !s.untied {
		p.entry = s.entry
	}
	return copyChoices(p), nil
}

// CopyChoices lists the copy choices for the result pane ("result"), the
// MERGED file. There is no common folder: a merge has one file.
func (s *MergeSession) CopyChoices(pane string) ([]CopyChoice, error) {
	if pane != paneResult {
		return nil, fmt.Errorf("copy path: unknown pane %q", pane)
	}
	return PathChoices(s.output), nil
}

// entryChoices lists the copy choices for a directory comparison's entry:
// file name, entry path, repository path (from the right file, else the
// left one) and each side's full path. Symlinks are resolved, so git
// difftool -d's working-tree side gives its real paths.
func entryChoices(e dirdiff.Entry) []CopyChoice {
	left, right := "", ""
	if e.Left != "" {
		left = realPath(e.Left)
	}
	if e.Right != "" {
		right = realPath(e.Right)
	}
	repo := CopyChoice{Kind: CopyRepo, Label: labelRepo, Reason: reasonNoRepo}
	for _, p := range []string{right, left} {
		if p == "" {
			continue
		}
		if rel, ok := repoRel(p); ok {
			repo.Text, repo.Reason = rel, ""
			break
		}
	}
	side := func(kind, label, p string) CopyChoice {
		if p == "" {
			return CopyChoice{Kind: kind, Label: label, Reason: reasonMissing}
		}
		return CopyChoice{Kind: kind, Label: label, Text: p}
	}
	return []CopyChoice{
		{Kind: CopyName, Label: labelName, Text: path.Base(e.Path)},
		{Kind: CopyEntry, Label: labelEntry, Text: e.Path},
		repo,
		side(CopyLeft, labelLeft, left),
		side(CopyRight, labelRight, right),
	}
}

// RowCopyChoices lists the copy choices for the comparison's entry at path
// (waiting for the comparison, like Entry).
func (s *DirDiffSession) RowCopyChoices(path string) ([]CopyChoice, error) {
	e, err := s.findEntry(path)
	if err != nil {
		return nil, err
	}
	return entryChoices(e), nil
}

package session

import (
	"fmt"
	"path/filepath"

	"github.com/hadi-susanto/mergediff/internal/merge"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

// MergeSession is a 3-way merge: git mergetool's files, or a text
// conflict opened from the Conflicts window.
type MergeSession struct {
	view   View
	eol    textio.EOL // the style the result is written in
	output string     // MERGED
	// saveTo, when set, saves the result instead of writing output: a
	// merge opened from the Conflicts window writes the working-tree file
	// and runs git add.
	saveTo func(text string, eol textio.EOL, force bool) error
}

// View returns what the frontend shows.
func (s *MergeSession) View() View { return s.view }

// ExitCode: closing a merge without Quit (no Save) counts as cancelled.
func (s *MergeSession) ExitCode(code int, quit bool) int {
	if !quit {
		return ExitCancel
	}
	return code
}

// LoadMerge loads the three inputs of a merge whose result goes to output.
// A missing or empty BASE path is treated as an empty file. With autoApply
// the initial result already contains every non-conflicting change;
// otherwise it is the base text.
func LoadMerge(base, local, remote, output string, autoApply bool) (*MergeSession, error) {
	b, err := textio.ReadOptional(base)
	if err != nil {
		return nil, fmt.Errorf("read BASE: %w", err)
	}
	l, err := textio.ReadFile(local)
	if err != nil {
		return nil, fmt.Errorf("read LOCAL: %w", err)
	}
	r, err := textio.ReadFile(remote)
	if err != nil {
		return nil, fmt.Errorf("read REMOTE: %w", err)
	}
	return NewMerge(b, l, r, MergeOptions{
		Paths: []string{base, local, remote, output}, Title: Title(KindMerge, filepath.Base(output)), Output: output, AutoApply: autoApply,
	}), nil
}

// MergeOptions describe a merge window beyond its three texts.
type MergeOptions struct {
	Paths     []string // BASE LOCAL REMOTE MERGED, for the view
	Title     string   // the window title (View.Title)
	Output    string   // the file the result is saved to (MERGED)
	AutoApply bool     // the non-conflicting changes are applied at start
	// LeftLabel and RightLabel name the side panes when not by file name
	// (branches).
	LeftLabel, RightLabel string
	// EditedOnDisk: Output was edited since Git stopped.
	EditedOnDisk bool
	// Save, when set, writes the result instead of writing Output (a
	// conflict resolved from the Conflicts window: written and added).
	Save func(text string, eol textio.EOL, force bool) error
}

// NewMerge builds a merge session from the three decoded texts.
func NewMerge(b, l, r textio.File, o MergeOptions) *MergeSession {
	paths, title, output, autoApply := o.Paths, o.Title, o.Output, o.AutoApply
	bl, ll, rl := textio.SplitLines(b.Text), textio.SplitLines(l.Text), textio.SplitLines(r.Text)
	chunks := merge.Merge(bl, ll, rl)
	initial := b.Text
	if autoApply {
		initial = merge.ApplyNonConflicting(bl, ll, rl, chunks, merge.FromBoth)
	}
	eol := textio.DetectEOL(l, b)
	m := &MergeSession{
		view: View{
			Mode:  Merge,
			Paths: paths,
			Title: title,
			Text: &Texts{
				Left:     l.Text,
				Right:    r.Text,
				Chunks:   nonNil(chunks),
				Language: Detect(output, l.Text, r.Text, b.Text),
				EOL:      eol.Name(),
			},
			Merge: &MergeView{Base: b.Text, InitialResult: initial, AutoApplied: autoApply, EditedOnDisk: o.EditedOnDisk},
		},
		eol:    eol,
		output: output,
		saveTo: o.Save,
	}
	m.view.Text.LeftLabel, m.view.Text.RightLabel = o.LeftLabel, o.RightLabel
	return m
}

// Save writes the merge result (LF text, as the editor produces it) to
// MERGED in the detected line-ending style. A merge from the Conflicts
// window whose working-tree file changed on disk since the window opened
// (or last saved) fails with ErrChangedOnDisk unless force is set; MERGED
// is mergediff's own output, so force does not matter there.
func (s *MergeSession) Save(result string, force bool) error {
	if s.saveTo != nil {
		return s.saveTo(result, s.eol, force)
	}
	if err := textio.WriteFile(s.output, result, s.eol); err != nil {
		return fmt.Errorf("save MERGED: %w", err)
	}
	return nil
}

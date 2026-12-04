package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/hadi-susanto/mergediff/internal/textio"
)

// PaneFile is a file loaded into one pane of a diff (OpenSide): what the
// pane shows and how it is saved. An empty Path means nothing was loaded
// (the file dialog was cancelled).
type PaneFile struct {
	Path     string `json:"path"`
	Name     string `json:"name"`     // the file name, for the pane header
	Text     string `json:"text"`     // LF line endings
	Language string `json:"language"` // detected from the name and text; "" = plain text
	EOL      string `json:"eol"`      // "LF" | "CRLF", the style Save writes
	Saveable bool   `json:"saveable"` // Save writes the file (false in scratch)
}

// ErrTooLarge is returned for a file over textio.MaxOpenSize.
var ErrTooLarge = errors.New("larger than 5 MB")

// readText reads path as a diff pane's text: a regular file of at most
// textio.MaxOpenSize (ErrTooLarge), valid UTF-8 (textio's errors
// otherwise), with its stamp. Every file a diff window shows comes
// through here: the command line, a directory comparison's entry (its
// size may have changed since the comparison) and Load.
func readText(path string) (textio.File, textio.Stamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return textio.File{}, textio.Stamp{}, err
	}
	if info.IsDir() {
		return textio.File{}, textio.Stamp{}, fmt.Errorf("%s is a directory", path)
	}
	if info.Size() > textio.MaxOpenSize {
		return textio.File{}, textio.Stamp{}, fmt.Errorf("%s is %w", path, ErrTooLarge)
	}
	return textio.ReadFileStamp(path)
}

// readPane reads path for a pane (readText) and describes it.
func readPane(path string) (PaneFile, textio.File, textio.Stamp, error) {
	f, st, err := readText(path)
	if err != nil {
		return PaneFile{}, textio.File{}, textio.Stamp{}, err
	}
	pf := PaneFile{
		Path:     path,
		Name:     filepath.Base(path),
		Text:     f.Text,
		Language: DetectLanguage(path, f.Text),
		EOL:      textio.DetectEOL(f).Name(),
	}
	return pf, f, st, nil
}

// OpenSide switches side ("left" or "right") to the file at path: the pane
// shows its text, and SaveSide writes to it from now on, in its own line
// endings, checking it for changes on disk. A window opened from a
// directory comparison is no longer tied to its entry (Untied). On error
// the side is unchanged.
func (s *DiffSession) OpenSide(side, path string) (PaneFile, error) {
	i, err := sideIndex(side)
	if err != nil {
		return PaneFile{}, err
	}
	s.mu.Lock()
	readonly := s.sides[i] == nil
	s.mu.Unlock()
	if readonly {
		return PaneFile{}, notSaveable{"these are Git's versions, not files"}
	}
	pf, f, st, err := readPane(path)
	if err != nil {
		return PaneFile{}, err
	}
	pf.Saveable = true
	eol := textio.DetectEOL(f)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sides[i] = &diffSide{path: path, eol: eol, stamp: st}
	s.untied = true
	// The view follows, so a reload shows the loaded file on this side
	// (compared with the other side as it was loaded).
	t := *s.view.Text
	paths := slices.Clone(s.view.Paths)
	paths[i] = path
	if i == 0 {
		t.Left, t.LeftEOL, t.LeftSaveable = f.Text, eol.Name(), true
	} else {
		t.Right, t.RightEOL, t.RightSaveable = f.Text, eol.Name(), true
	}
	t.Chunks = diffChunks(t.Left, t.Right)
	s.view.Text, s.view.Paths = &t, paths
	return pf, nil
}

// Untied reports whether a pane was switched to another file with
// OpenSide: a window opened from a directory comparison then no longer
// shows its entry, so saving does not refresh the list.
func (s *DiffSession) Untied() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.untied
}

// SidePath returns the file behind side, "" if none (a missing side, Show
// changes, or an unknown side): where the file dialog starts.
func (s *DiffSession) SidePath(side string) string {
	i, err := sideIndex(side)
	if err != nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sides[i] == nil {
		return ""
	}
	return s.sides[i].path
}

// OpenSide reads the file at path into side ("left" or "right"): the
// text only, which stays scratch text (SaveSide still refuses).
func (s *ScratchSession) OpenSide(side, path string) (PaneFile, error) {
	i, err := sideIndex(side)
	if err != nil {
		return PaneFile{}, err
	}
	pf, _, _, err := readPane(path)
	if err != nil {
		return PaneFile{}, err
	}
	s.mu.Lock()
	s.paths[i] = path
	s.mu.Unlock()
	return pf, nil
}

// SidePath returns the file last loaded into side, "" if none.
func (s *ScratchSession) SidePath(side string) string {
	i, err := sideIndex(side)
	if err != nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paths[i]
}

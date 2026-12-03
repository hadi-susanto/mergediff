package session

import (
	"errors"
	"fmt"
	"sync"

	"github.com/hadi-susanto/mergediff/internal/textio"
)

// DiffSession is a two-way diff: two files (editable and saved per side),
// a file of a directory comparison, or a modify/delete conflict's changes
// (read-only: Git stages, not files).
type DiffSession struct {
	view View

	mu sync.Mutex
	// sides are the files behind the left and right panes; nil for a
	// diff that is not of files (Show changes).
	sides [2]*diffSide
	// untied: a pane was switched to another file (OpenSide).
	untied bool
	// entry is the path ("/" separators) of the directory comparison's
	// entry the window shows; "" when not opened from a comparison.
	entry string
}

// diffSide is the file behind one pane of a diff.
type diffSide struct {
	path  string
	eol   textio.EOL   // the style the file is written in
	stamp textio.Stamp // what was read or last written, to detect changes on disk
	// refused, when set, is why the side cannot be saved (e.g. the file
	// does not exist on this side of a directory comparison).
	refused string
}

var (
	// ErrNotSaveable is returned for a save the session refuses: scratch
	// text, a side missing in a directory comparison. Check it with
	// errors.Is; the message says why.
	ErrNotSaveable = errors.New("cannot be saved")
	// ErrChangedOnDisk is returned when a file changed on disk since it was
	// loaded or last saved; saving again with force overwrites it.
	ErrChangedOnDisk = errors.New("changed on disk since it was opened")
)

// notSaveable is an ErrNotSaveable whose message is only the reason.
type notSaveable struct{ reason string }

func (e notSaveable) Error() string        { return e.reason }
func (e notSaveable) Is(target error) bool { return target == ErrNotSaveable }

// Pane sides, as the frontend names them.
const (
	SideLeft  = "left"
	SideRight = "right"
)

func sideIndex(side string) (int, error) {
	switch side {
	case SideLeft:
		return 0, nil
	case SideRight:
		return 1, nil
	}
	return 0, fmt.Errorf("unknown side %q", side)
}

// View returns what the frontend shows.
func (s *DiffSession) View() View { return s.view }

// ExitCode: closing a diff ends normally, unless Quit said otherwise.
func (s *DiffSession) ExitCode(code int, quit bool) int { return code }

// LoadDiff loads LEFT and RIGHT for a two-way diff whose panes can be
// edited and saved.
func LoadDiff(left, right string) (*DiffSession, error) {
	l, ls, err := textio.ReadFileStamp(left)
	if err != nil {
		return nil, fmt.Errorf("read LEFT: %w", err)
	}
	r, rs, err := textio.ReadFileStamp(right)
	if err != nil {
		return nil, fmt.Errorf("read RIGHT: %w", err)
	}
	s := &DiffSession{
		view: View{
			Mode:  Diff,
			Paths: []string{left, right},
			Title: diffTitle(left, right),
			Text:  diffTexts(l.Text, r.Text, detect(right, r.Text, l.Text), textio.DetectEOL(r, l)),
		},
		sides: [2]*diffSide{
			{path: left, eol: textio.DetectEOL(l, r), stamp: ls},
			{path: right, eol: textio.DetectEOL(r, l), stamp: rs},
		},
	}
	s.describeSides()
	return s, nil
}

// LoadPair loads two files for a diff opened from a directory comparison.
// An empty path is a file missing on that side: it shows as empty text and
// cannot be saved. title names the window, e.g. the file's relative path.
func LoadPair(left, right, title string) (*DiffSession, error) {
	var files [2]textio.File
	var sides [2]*diffSide
	for i, path := range []string{left, right} {
		if path == "" {
			files[i] = textio.File{EOL: textio.LF}
			sides[i] = &diffSide{refused: "this file does not exist on this side"}
			continue
		}
		f, st, err := textio.ReadFileStamp(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", [2]string{"LEFT", "RIGHT"}[i], err)
		}
		files[i] = f
		sides[i] = &diffSide{path: path, stamp: st}
	}
	l, r := files[0], files[1]
	sides[0].eol, sides[1].eol = textio.DetectEOL(l, r), textio.DetectEOL(r, l)
	s := &DiffSession{
		view: View{
			Mode:  Diff,
			Paths: []string{left, right},
			Title: title,
			Text:  diffTexts(l.Text, r.Text, detect(title, r.Text, l.Text), textio.DetectEOL(r, l)),
		},
		sides: sides,
	}
	s.describeSides()
	return s, nil
}

// describeSides fills the view's per-side fields from s.sides.
func (s *DiffSession) describeSides() {
	t := s.view.Text
	t.Editable = true
	l, r := s.sides[0], s.sides[1]
	t.LeftEOL, t.RightEOL = l.eol.Name(), r.eol.Name()
	t.LeftSaveable, t.RightSaveable = l.refused == "", r.refused == ""
}

// SaveSide writes text (LF, as the editor has it) to the file behind side
// ("left" or "right") in that file's line-ending style. A file changed on
// disk since it was loaded or last saved fails with ErrChangedOnDisk unless
// force is set. A side that cannot be saved fails with ErrNotSaveable.
func (s *DiffSession) SaveSide(side, text string, force bool) error {
	i, err := sideIndex(side)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.sides[i]
	switch {
	case f == nil:
		return notSaveable{"these are Git's versions, not files"}
	case f.refused != "":
		return notSaveable{f.refused}
	}
	if !force {
		same, err := f.stamp.Unchanged(f.path)
		if err != nil {
			return fmt.Errorf("check %s: %w", f.path, err)
		}
		if !same {
			return fmt.Errorf("%s %w", f.path, ErrChangedOnDisk)
		}
	}
	st, err := textio.WriteFileAtomic(f.path, text, f.eol)
	if err != nil {
		return err
	}
	f.stamp = st
	return nil
}

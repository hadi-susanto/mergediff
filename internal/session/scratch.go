package session

import (
	"sync"

	"github.com/hadi-susanto/mergediff/internal/merge"
	"github.com/hadi-susanto/mergediff/internal/textio"
)

// ScratchSession is the editable two-way diff of pasted text (mergediff
// without arguments); the frontend compares with Compare.
type ScratchSession struct {
	view View

	mu sync.Mutex
	// paths are the files last loaded into each pane (OpenSide), where
	// the next file dialog starts.
	paths [2]string
}

// View returns what the frontend shows.
func (s *ScratchSession) View() View { return s.view }

// ExitCode: closing the scratch window ends normally.
func (s *ScratchSession) ExitCode(code int, quit bool) int { return code }

// NewScratch returns an empty scratch session (mergediff without arguments).
func NewScratch() *ScratchSession {
	return &ScratchSession{
		view: View{
			Mode:  Scratch,
			Paths: []string{},
			Title: Title(KindScratch),
			Text: &Texts{
				Chunks:   []merge.Chunk{},
				EOL:      textio.LF.Name(),
				Editable: true,
				LeftEOL:  textio.LF.Name(),
				RightEOL: textio.LF.Name(),
			},
		},
	}
}

// SaveSide is refused: scratch text is not a file. (A future Save As
// changes only this method; the frontend already shows the refusal.)
func (s *ScratchSession) SaveSide(side, text string, force bool) error {
	if _, err := sideIndex(side); err != nil {
		return err
	}
	return notSaveable{"saving scratch text is not supported yet"}
}

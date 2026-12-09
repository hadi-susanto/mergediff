package conflicts

import (
	"fmt"
	"path"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// conflictChoices lists the copy choices for a conflicted file: file name,
// its path in the repository (rel, "/" separators) and abs, the
// working-tree file, which may be gone (modify/delete).
func conflictChoices(rel, abs string) []session.CopyChoice {
	return []session.CopyChoice{
		session.NewChoice(session.CopyName, path.Base(rel)),
		session.NewChoice(session.CopyRepo, rel),
		session.NewChoice(session.CopyFull, abs),
	}
}

// RowCopyChoices lists the copy choices for the listed conflict at path.
func (s *ResolveSession) RowCopyChoices(path string) ([]session.CopyChoice, error) {
	s.mu.Lock()
	_, ok := s.rows[path]
	s.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("%s: not in the conflicts list", path)
	}
	return conflictChoices(path, s.repo.Abs(path)), nil
}

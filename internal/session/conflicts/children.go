package conflicts

import (
	"strings"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// Child builds a conflict's merge window (KeyMerge) or a modify/delete
// conflict's changes (KeyChanges).
func (s *ResolveSession) Child(key string) (session.Session, error) {
	if path, ok := strings.CutPrefix(key, session.KeyMerge); ok {
		return session.AsChild(s.Merge(path))
	}
	if path, ok := strings.CutPrefix(key, session.KeyChanges); ok {
		return session.AsChild(s.Changes(path))
	}
	return nil, session.UnknownChild(key)
}

package history

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// parentPath splits "<n>:<path>" (the rest of a commit key).
func parentPath(key, rest string) (int, string, error) {
	n, path, ok := strings.Cut(rest, ":")
	parent, err := strconv.Atoi(n)
	if !ok || err != nil {
		return 0, "", fmt.Errorf("child window %q: no parent number", key)
	}
	return parent, path, nil
}

// Child builds a file window of the commit (KeyCommit).
func (s *ShowSession) Child(key string) (session.Session, error) {
	if rest, ok := strings.CutPrefix(key, session.KeyCommit); ok {
		parent, path, err := parentPath(key, rest)
		if err != nil {
			return nil, err
		}
		return session.AsChild(s.OpenFile(parent, path))
	}
	return nil, session.UnknownChild(key)
}

// Child builds a file window of a listed commit (KeyLogFile) or the commit
// in a Show window (KeyShow).
func (s *LogSession) Child(key string) (session.Session, error) {
	if rest, ok := strings.CutPrefix(key, session.KeyLogFile); ok {
		hash, rest, _ := strings.Cut(rest, ":")
		parent, path, err := parentPath(key, rest)
		if err != nil {
			return nil, err
		}
		return session.AsChild(s.OpenFile(hash, parent, path))
	}
	if hash, ok := strings.CutPrefix(key, session.KeyShow); ok {
		return session.AsChild(s.ShowFor(hash))
	}
	return nil, session.UnknownChild(key)
}

// Child builds a file window (KeyCompare) or one of the counts' Log windows
// (KeyLog, with a range from LogRange).
func (s *RevCompareSession) Child(key string) (session.Session, error) {
	if path, ok := strings.CutPrefix(key, session.KeyCompare); ok {
		return session.AsChild(s.OpenFile(path))
	}
	if spec, ok := strings.CutPrefix(key, session.KeyLog); ok {
		return session.AsChild(s.LogFor(spec))
	}
	return nil, session.UnknownChild(key)
}

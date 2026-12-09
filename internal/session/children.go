package session

import (
	"fmt"
	"strconv"
	"strings"
)

// Parent is a list window's session: it builds the session of each child
// window its files open in, named by a key.
type Parent interface {
	Session
	// Child builds the session the child window key shows (see the Key
	// constants). An unknown key or a file the list does not hold is an
	// error.
	Child(key string) (Session, error)
}

// Child-window keys, "<kind>:<what>": what a list window's child shows. A
// window is opened once per key and parent.
const (
	KeyEntry   = "entry:"   // + path: a directory comparison's file
	KeyMerge   = "merge:"   // + path: a conflict's merge window
	KeyChanges = "changes:" // + path: a modify/delete conflict's changes
	KeyCommit  = "commit:"  // + parent + ":" + path: a Show window's file (CommitKey)
	KeyLogFile = "logfile:" // + hash + ":" + parent + ":" + path: a Log window's file (LogFileKey)
	KeyShow    = "show:"    // + hash: a Log window's commit in a Show window
	KeyCompare = "compare:" // + path: a compare window's file
	KeyLog     = "log:"     // + range: a compare window's count in a Log window
)

// CommitKey is the key of a Show window's file path compared with the
// commit's parent number parent (0-based).
func CommitKey(parent int, path string) string {
	return KeyCommit + strconv.Itoa(parent) + ":" + path
}

// LogFileKey is the key of a Log window's file path of the listed commit
// hash, compared with its parent number parent.
func LogFileKey(hash string, parent int, path string) string {
	return KeyLogFile + hash + ":" + strconv.Itoa(parent) + ":" + path
}

// unknownChild is the error for a key a list session does not serve.
func unknownChild(key string) error { return fmt.Errorf("child window %q: unknown key", key) }

// parentPath splits "<n>:<path>" (the rest of a commit key).
func parentPath(key, rest string) (int, string, error) {
	n, path, ok := strings.Cut(rest, ":")
	parent, err := strconv.Atoi(n)
	if !ok || err != nil {
		return 0, "", fmt.Errorf("child window %q: no parent number", key)
	}
	return parent, path, nil
}

// child returns s as a Session, or the error: a failed constructor never
// hands back a typed nil inside a non-nil interface.
func child[T Session](s T, err error) (Session, error) {
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Child builds a directory comparison's file window (KeyEntry).
func (s *DirDiffSession) Child(key string) (Session, error) {
	if path, ok := strings.CutPrefix(key, KeyEntry); ok {
		return child(s.Entry(path))
	}
	return nil, unknownChild(key)
}

// Child builds a conflict's merge window (KeyMerge) or a modify/delete
// conflict's changes (KeyChanges).
func (s *ResolveSession) Child(key string) (Session, error) {
	if path, ok := strings.CutPrefix(key, KeyMerge); ok {
		return child(s.Merge(path))
	}
	if path, ok := strings.CutPrefix(key, KeyChanges); ok {
		return child(s.Changes(path))
	}
	return nil, unknownChild(key)
}

// Child builds a file window of the commit (KeyCommit).
func (s *ShowSession) Child(key string) (Session, error) {
	if rest, ok := strings.CutPrefix(key, KeyCommit); ok {
		parent, path, err := parentPath(key, rest)
		if err != nil {
			return nil, err
		}
		return child(s.OpenFile(parent, path))
	}
	return nil, unknownChild(key)
}

// Child builds a file window of a listed commit (KeyLogFile) or the commit
// in a Show window (KeyShow).
func (s *LogSession) Child(key string) (Session, error) {
	if rest, ok := strings.CutPrefix(key, KeyLogFile); ok {
		hash, rest, _ := strings.Cut(rest, ":")
		parent, path, err := parentPath(key, rest)
		if err != nil {
			return nil, err
		}
		return child(s.OpenFile(hash, parent, path))
	}
	if hash, ok := strings.CutPrefix(key, KeyShow); ok {
		return child(s.ShowFor(hash))
	}
	return nil, unknownChild(key)
}

// Child builds a file window (KeyCompare) or one of the counts' Log windows
// (KeyLog, with a range from LogRange).
func (s *RevCompareSession) Child(key string) (Session, error) {
	if path, ok := strings.CutPrefix(key, KeyCompare); ok {
		return child(s.OpenFile(path))
	}
	if spec, ok := strings.CutPrefix(key, KeyLog); ok {
		return child(s.LogFor(spec))
	}
	return nil, unknownChild(key)
}

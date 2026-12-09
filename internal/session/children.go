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

// UnknownChild is the error for a key a list session does not serve.
func UnknownChild(key string) error { return fmt.Errorf("child window %q: unknown key", key) }

// AsChild returns s as a Session, or the error: a failed constructor never
// hands back a typed nil inside a non-nil interface.
func AsChild[T Session](s T, err error) (Session, error) {
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Child builds a directory comparison's file window (KeyEntry).
func (s *DirDiffSession) Child(key string) (Session, error) {
	if path, ok := strings.CutPrefix(key, KeyEntry); ok {
		return AsChild(s.Entry(path))
	}
	return nil, UnknownChild(key)
}

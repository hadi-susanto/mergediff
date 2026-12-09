package session

import (
	"strings"
	"testing"
)

// TestChildUnknownKeys: each list session refuses the keys of other
// windows and malformed ones, without touching its state.
func TestChildUnknownKeys(t *testing.T) {
	for name, tc := range map[string]struct {
		p   Parent
		key string
	}{
		"dir, a merge key":       {&DirDiffSession{}, KeyMerge + "a"},
		"resolve, an entry key":  {&ResolveSession{}, KeyEntry + "a"},
		"show, a log file key":   {&ShowSession{}, LogFileKey("abc", 0, "a")},
		"show, no parent number": {&ShowSession{}, KeyCommit + "a.txt"},
		"log, a commit key":      {&LogSession{}, CommitKey(0, "a")},
		"log, no parent number":  {&LogSession{}, KeyLogFile + "abc:x:a"},
		"compare, a show key":    {&RevCompareSession{}, KeyShow + "abc"},
	} {
		if s, err := tc.p.Child(tc.key); err == nil || s != nil {
			t.Errorf("%s: Child(%q) = %v, %v; want an error", name, tc.key, s, err)
		} else if !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%s: error %q does not name the key", name, err)
		}
	}
}

func TestChildKeys(t *testing.T) {
	if got := CommitKey(1, "a:b.txt"); got != "commit:1:a:b.txt" {
		t.Errorf("CommitKey = %q", got)
	}
	if got := LogFileKey("abc", 0, "src/a.go"); got != "logfile:abc:0:src/a.go" {
		t.Errorf("LogFileKey = %q", got)
	}
	n, path, err := parentPath("k", "2:a:b.txt")
	if n != 2 || path != "a:b.txt" || err != nil {
		t.Errorf("parentPath = %d, %q, %v", n, path, err)
	}
}

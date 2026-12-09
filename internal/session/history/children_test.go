package history

import (
	"strings"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/session"
)

// TestChildUnknownKeys: each list session refuses the keys of other
// windows and malformed ones, naming the key, without touching its state.
func TestChildUnknownKeys(t *testing.T) {
	for name, tc := range map[string]struct {
		p   session.Parent
		key string
	}{
		"show, a log file key":   {&ShowSession{}, session.LogFileKey("abc", 0, "a")},
		"show, no parent number": {&ShowSession{}, session.KeyCommit + "a.txt"},
		"log, a commit key":      {&LogSession{}, session.CommitKey(0, "a")},
		"log, no parent number":  {&LogSession{}, session.KeyLogFile + "abc:x:a"},
		"compare, a show key":    {&RevCompareSession{}, session.KeyShow + "abc"},
	} {
		if s, err := tc.p.Child(tc.key); err == nil || s != nil {
			t.Errorf("%s: Child(%q) = %v, %v; want an error", name, tc.key, s, err)
		} else if !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%s: error %q does not name the key", name, err)
		}
	}
}

func TestParentPath(t *testing.T) {
	n, path, err := parentPath("k", "2:a:b.txt")
	if n != 2 || path != "a:b.txt" || err != nil {
		t.Errorf("parentPath = %d, %q, %v", n, path, err)
	}
}

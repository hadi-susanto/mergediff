package session

import (
	"strings"
	"testing"
)

// TestChildUnknownKeys: a list session refuses the keys of other windows,
// naming the key, without touching its state.
func TestChildUnknownKeys(t *testing.T) {
	var p Parent = &DirDiffSession{}
	if s, err := p.Child(KeyMerge + "a"); err == nil || s != nil || !strings.Contains(err.Error(), KeyMerge+"a") {
		t.Errorf("Child(merge key) = %v, %v; want an error naming the key", s, err)
	}
}

func TestChildKeys(t *testing.T) {
	if got := CommitKey(1, "a:b.txt"); got != "commit:1:a:b.txt" {
		t.Errorf("CommitKey = %q", got)
	}
	if got := LogFileKey("abc", 0, "src/a.go"); got != "logfile:abc:0:src/a.go" {
		t.Errorf("LogFileKey = %q", got)
	}
}

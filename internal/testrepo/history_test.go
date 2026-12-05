package testrepo

import (
	"strings"
	"testing"
)

func TestHistoryShape(t *testing.T) {
	h := History(t)
	if got := strings.Fields(h.Git("rev-list", "--parents", "-n1", h.Commit["merge"])); len(got) != 3 {
		t.Errorf("merge has %d parents, want 2", len(got)-1)
	}
	if got := h.Git("diff-tree", "-r", "-M", "--raw", h.Commit["root"], h.Commit["change"]); !strings.Contains(got, "\tsrc/Cart.java\tsrc/Checkout.java") {
		t.Errorf("change has no rename:\n%s", got)
	}
	if got := h.Git("cat-file", "-t", "v1"); got != "tag" {
		t.Errorf("v1 is a %s, want an annotated tag", got)
	}
	if got := h.Git("ls-tree", h.Commit["change"], "vendor/"); !strings.HasPrefix(got, "160000 commit") {
		t.Errorf("vendor/lib is not a submodule entry: %q", got)
	}
	if got := h.Git("rev-parse", "HEAD^{tree}"); got != h.Git("rev-parse", h.Commit["merge"]+"^{tree}") {
		t.Errorf("the empty commit changed the tree")
	}
}

func TestCrissCrossShape(t *testing.T) {
	h := CrissCross(t)
	bases := strings.Fields(h.Git("merge-base", "--all", "left", "right"))
	if len(bases) != 2 || !(strings.Contains(strings.Join(bases, " "), h.Commit["l1"]) && strings.Contains(strings.Join(bases, " "), h.Commit["r1"])) {
		t.Errorf("merge bases %v, want l1 and r1", bases)
	}
	if got := h.Git("rev-parse", "HEAD"); got != h.Commit["l2"] {
		t.Errorf("HEAD is %s, want l2", got)
	}
	if got := h.Git("rev-list", "--max-parents=0", "other"); got != h.Commit["other"] {
		t.Errorf("other is not a root: %s", got)
	}
	if len(h.Commit) != 8 {
		t.Errorf("%d commits named, want 8", len(h.Commit))
	}
}

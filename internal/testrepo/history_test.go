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

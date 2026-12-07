package githistory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

func TestParseCompare(t *testing.T) {
	r, h := open(t)
	tests := []struct {
		a, b        string
		three       bool
		left, right string // commit names
		a1          string // the left side as typed
		base        bool
	}{
		{"v1", "main", false, "change", "empty", "change", false},
		{"v1", "", false, "change", "empty", "change", false}, // against HEAD
		{"", "v1", false, "empty", "change", "empty", false},
		{"feature", "main", false, "feat", "empty", "feat", false},
		{"feature", "main", true, "feat", "empty", "feat", true}, // feature is merged: the base is feat
		{h.Commit["main2"], "feature", true, "change", "feat", "main2", true},
		{"HEAD", "HEAD", false, "empty", "empty", "empty", false},
	}
	for _, tt := range tests {
		c, err := r.ParseCompare(tt.a, tt.b, tt.three)
		if err != nil {
			t.Errorf("ParseCompare(%q, %q, %v): %v", tt.a, tt.b, tt.three, err)
			continue
		}
		if c.Left.Hash != h.Commit[tt.left] || c.Right.Hash != h.Commit[tt.right] || c.A.Hash != h.Commit[tt.a1] {
			t.Errorf("ParseCompare(%q, %q, %v) = %s, %s (A %s); want %s, %s (A %s)", tt.a, tt.b, tt.three,
				c.Left.Short, c.Right.Short, c.A.Short, tt.left, tt.right, tt.a1)
		}
		if (c.Base != nil) != tt.base || (c.Base != nil && c.Base.Hash != c.Left.Hash) {
			t.Errorf("ParseCompare(%q, %q, %v): base %v", tt.a, tt.b, tt.three, c.Base)
		}
		if c.MultipleBases {
			t.Errorf("ParseCompare(%q, %q, %v): multiple bases", tt.a, tt.b, tt.three)
		}
	}
	c, err := r.ParseCompare("", "", false)
	if err != nil || c.LeftName != "HEAD" || c.RightName != "HEAD" {
		t.Errorf("empty sides: %+v, %v; want HEAD both", c, err)
	}
	// An annotated tag resolves to its commit, the name stays as typed.
	if c, err = r.ParseCompare("v1", "main", false); err != nil || c.LeftName != "v1" || c.RightName != "main" {
		t.Errorf("names: %q, %q, %v", c.LeftName, c.RightName, err)
	}
}

func TestParseCompareCrissCross(t *testing.T) {
	h := testrepo.CrissCross(t)
	r, err := Open(h.Dir)
	if err != nil {
		t.Fatal(err)
	}
	c, err := r.ParseCompare("left", "right", true)
	if err != nil {
		t.Fatal(err)
	}
	if !c.MultipleBases || c.Base == nil || (c.Base.Hash != h.Commit["l1"] && c.Base.Hash != h.Commit["r1"]) {
		t.Errorf("criss-cross: base %v, multiple %v; want l1 or r1, true", c.Base, c.MultipleBases)
	}
	if first := h.Git("merge-base", "left", "right"); c.Base.Hash != first {
		t.Errorf("base %s, want Git's choice %s", c.Base.Hash, first)
	}
	if c.A.Hash != h.Commit["l2"] || c.Right.Hash != h.Commit["r2"] {
		t.Errorf("sides %s %s, want l2 r2", c.A.Short, c.Right.Short)
	}
	if _, err := r.ParseCompare("main", "other", true); !errors.Is(err, ErrNoMergeBase) {
		t.Errorf("unrelated: %v, want ErrNoMergeBase", err)
	}
	// Two dots need no merge base.
	if _, err := r.ParseCompare("main", "other", false); err != nil {
		t.Errorf("unrelated, two dots: %v", err)
	}
	ahead, behind, err := r.Ahead(context.Background(), c, nil)
	// right ^left: r2, rm; left ^right: l2, lm.
	if err != nil || ahead != 2 || behind != 2 {
		t.Errorf("Ahead = %d, %d, %v; want 2, 2", ahead, behind, err)
	}
	// Under src, what git log right ^left -- src lists (history simplification included).
	ahead, behind, err = r.Ahead(context.Background(), c, []string{"src"})
	wantAhead, wantBehind := h.Git("rev-list", "--count", "right", "^left", "--", "src"), h.Git("rev-list", "--count", "left", "^right", "--", "src")
	if err != nil || fmt.Sprint(ahead) != wantAhead || fmt.Sprint(behind) != wantBehind || ahead+behind == 0 {
		t.Errorf("Ahead under src = %d, %d, %v; want %s, %s", ahead, behind, err, wantAhead, wantBehind)
	}
}

func TestAhead(t *testing.T) {
	r, _ := open(t)
	for _, tt := range []struct {
		a, b          string
		three         bool
		specs         []string
		ahead, behind int
	}{
		{"v1", "main", false, nil, 4, 0},
		{"v1", "main", true, nil, 4, 0},
		{"main", "v1", false, nil, 0, 4},
		{"feature", "main", false, nil, 3, 0},
		{"v1", "main", false, []string{"main.txt"}, 1, 0},
		{"HEAD", "HEAD", false, nil, 0, 0},
	} {
		c, err := r.ParseCompare(tt.a, tt.b, tt.three)
		if err != nil {
			t.Fatal(err)
		}
		ahead, behind, err := r.Ahead(context.Background(), c, tt.specs)
		if err != nil || ahead != tt.ahead || behind != tt.behind {
			t.Errorf("Ahead(%s %s %v %v) = %d, %d, %v; want %d, %d", tt.a, tt.b, tt.three, tt.specs, ahead, behind, err, tt.ahead, tt.behind)
		}
	}
}

func TestParseCompareErrors(t *testing.T) {
	r, _ := open(t)
	for _, side := range [][2]string{{"nope", "main"}, {"main", "nope"}, {"HEAD^{tree}", "main"}, {"-x", "main"}} {
		_, err := r.ParseCompare(side[0], side[1], false)
		if !errors.Is(err, gitexec.ErrUnknownRevision) {
			t.Errorf("ParseCompare(%q, %q) = %v, want ErrUnknownRevision", side[0], side[1], err)
		}
	}
	er, err := Open(testrepo.Empty(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := er.ParseCompare("HEAD", "", true); !errors.Is(err, ErrNoCommitsYet) {
		t.Errorf("unborn HEAD: %v, want ErrNoCommitsYet", err)
	}
}

// TestMergeBaseFailure: a merge-base that fails (here a missing object) is an
// error, not "no merge base" (compare) or "nothing to exclude" (log).
func TestMergeBaseFailure(t *testing.T) {
	r, h := open(t)
	root := h.Commit["root"] // the merge base's parent: the tips still resolve
	if err := os.Remove(filepath.Join(h.Dir, ".git", "objects", root[:2], root[2:])); err != nil {
		t.Skipf("root is not a loose object: %v", err)
	}
	spec := h.Commit["feat"] + "..." + h.Commit["main2"]
	if rg, err := r.ParseRange(spec); err == nil {
		t.Errorf("ParseRange(A...B) = %+v, want an error", rg)
	}
	_, err := r.ParseCompare(h.Commit["feat"], h.Commit["main2"], true)
	if err == nil || errors.Is(err, ErrNoMergeBase) {
		t.Errorf("ParseCompare(A...B) = %v, want an error other than ErrNoMergeBase", err)
	}
}

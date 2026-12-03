// Package diff computes line-level and character-level differences.
package diff

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Range is a half-open range of 0-based line indexes [Start, End).
type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Len returns the number of lines in the range.
func (r Range) Len() int { return r.End - r.Start }

// Hunk replaces lines A of the old sequence with lines B of the new one.
// At least one of A and B is non-empty.
type Hunk struct {
	A Range
	B Range
}

// maxLines bounds the input of Lines: go-diff's line mode encodes every
// distinct line as one Unicode code point, so it cannot handle more than
// about 1.1 million distinct lines. Larger inputs get a single hunk.
const maxLines = 1_000_000

// exactBudget bounds the work of an exact diff. Myers' algorithm takes
// about (N+M)·D steps for N+M lines differing in D, so it grows with the
// square of a rewrite: a fully rewritten file of 10,000 lines (4·10^8)
// takes ~0.55 s, one of 100,000 lines about a minute. The estimate is
// from below for D but the bound is worst case: a 10,000-line file with
// hundreds of scattered edits estimates 1.1·10^8 and takes 0.1 s. Over
// the budget (~1.4 s at worst) only heavy rewrites of large files.
const exactBudget = 1_000_000_000

// fallbackTimeout bounds a diff whose work is over exactBudget. go-diff
// then also tries its "half-match" shortcut, and when the deadline passes
// it reports what is left as replaced: valid hunks, maybe not minimal.
// Results then depend on the machine's speed, so the budget keeps
// ordinary edits away from it.
const fallbackTimeout = time.Second

// Lines returns a line diff between a and b, as sorted hunks: minimal
// unless the files differ so much that an exact diff would be slow
// (exactBudget), then still correct but possibly coarser.
// Consecutive hunks are separated by at least one unchanged line.
// Every line except the last must end with "\n", as produced by
// textio.SplitLines; the slices are joined and re-split internally.
func Lines(a, b []string) []Hunk {
	if slices.Equal(a, b) {
		return nil
	}
	if len(a)+len(b) > maxLines {
		return []Hunk{{A: Range{0, len(a)}, B: Range{0, len(b)}}}
	}
	dmp := diffmatchpatch.New()
	ra, rb, _ := dmp.DiffLinesToRunes(strings.Join(a, ""), strings.Join(b, ""))
	// No timeout when the work is small: a timeout also enables a
	// "half-match" shortcut that can return non-minimal diffs.
	dmp.DiffTimeout = 0
	if work(ra, rb) > exactBudget {
		dmp.DiffTimeout = fallbackTimeout
	}
	diffs := dmp.DiffMainRunes(ra, rb, false)

	var hunks []Hunk
	var cur *Hunk
	posA, posB := 0, 0
	for _, d := range diffs {
		n := utf8.RuneCountInString(d.Text) // one rune per line
		if d.Type == diffmatchpatch.DiffEqual {
			cur = nil
			posA += n
			posB += n
			continue
		}
		if cur == nil {
			hunks = append(hunks, Hunk{A: Range{posA, posA}, B: Range{posB, posB}})
			cur = &hunks[len(hunks)-1]
		}
		if d.Type == diffmatchpatch.DiffDelete {
			posA += n
			cur.A.End = posA
		} else {
			posB += n
			cur.B.End = posB
		}
	}
	return hunks
}

// work estimates an exact diff's cost (N+M)·D from below: N+M lines left
// once the common prefix and suffix are trimmed, and for D the lines that
// cannot be matched whatever the alignment (one side has more copies of
// them than the other).
func work(a, b []rune) int {
	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	count := make(map[rune]int, len(a))
	for _, r := range a {
		count[r]++
	}
	for _, r := range b {
		count[r]--
	}
	d := 0
	for _, c := range count {
		if c < 0 {
			c = -c
		}
		d += c
	}
	return (len(a) + len(b)) * d
}

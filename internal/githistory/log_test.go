package githistory

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"testing"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
	"github.com/hadi-susanto/mergediff/internal/testrepo"
)

// hashes returns the commits' hashes, sorted (git log orders commits made in
// the same second as it likes).
func hashes(cs []Commit) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Hash
	}
	sort.Strings(out)
	return out
}

func names(h *testrepo.HistoryRepo, ns ...string) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = h.Commit[n]
	}
	sort.Strings(out)
	return out
}

func list(t *testing.T, r *Repo, spec string, specs ...string) []string {
	t.Helper()
	rg, err := r.ParseRange(spec)
	if err != nil {
		t.Fatalf("ParseRange(%q): %v", spec, err)
	}
	cs, err := r.Commits(rg, specs, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.Count(context.Background(), rg, specs)
	if err != nil || n != len(cs) {
		t.Errorf("Count(%q) = %d, %v; listed %d", spec, n, err, len(cs))
	}
	return hashes(cs)
}

func TestParseRangeAndCommits(t *testing.T) {
	r, h := open(t)
	all := names(h, "root", "change", "feat", "main2", "merge", "empty")
	tests := []struct {
		spec  string
		specs []string
		want  []string
	}{
		{"", nil, all},
		{"HEAD", nil, all},
		{"feature", nil, names(h, "root", "change", "feat")},
		{"v1", nil, names(h, "root", "change")},
		{"feature..main", nil, names(h, "main2", "merge", "empty")},
		{"main..feature", nil, []string{}},
		{"feature..", nil, names(h, "main2", "merge", "empty")},
		{"..feature", nil, []string{}},
		{h.Commit["main2"] + "...feature", nil, names(h, "main2", "feat")},
		{"v1...feature", nil, names(h, "feat")},
		{"", []string{"src"}, names(h, "root", "change")},
		{"", []string{"feature.txt"}, names(h, "feat")}, // the merge is simplified away, as in git log
	}
	for _, tt := range tests {
		if got := list(t, r, tt.spec, tt.specs...); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q %v = %v, want %v", tt.spec, tt.specs, got, tt.want)
		}
	}
}

func TestCommitsFields(t *testing.T) {
	r, h := open(t)
	rg, err := r.ParseRange("main")
	if err != nil {
		t.Fatal(err)
	}
	cs, err := r.Commits(rg, nil, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Commit{}
	for _, c := range cs {
		by[c.Hash] = c
	}
	m := by[h.Commit["merge"]]
	if !m.IsMerge() || m.Subject != "Merge branch 'feature'" || m.Short != m.Hash[:7] || m.Author != "t" {
		t.Errorf("merge = %+v", m)
	}
	if c := by[h.Commit["change"]]; !hasRefs(c.Refs, Ref{"v1", RefTag}) {
		t.Errorf("change refs = %v", c.Refs)
	}
	if c := by[h.Commit["empty"]]; !hasRefs(c.Refs, Ref{"main", RefHead}) {
		t.Errorf("empty refs = %v", c.Refs)
	}
	if rg.Spec != "main" || len(rg.Tips) != 1 || rg.Tips[0] != h.Commit["empty"] || rg.Exclude != nil {
		t.Errorf("range = %+v", rg)
	}
}

func TestCommitsPaging(t *testing.T) {
	h := testrepo.Linear(t, 45)
	r, err := Open(h.Dir)
	if err != nil {
		t.Fatal(err)
	}
	rg, err := r.ParseRange("")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for skip := 0; ; skip += 10 {
		page, err := r.Commits(rg, nil, skip, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range page {
			got = append(got, c.Subject)
		}
		if len(page) < 10 {
			break
		}
	}
	if len(got) != 45 || got[0] != "Commit 45" || got[44] != "Commit 1" {
		t.Fatalf("paged %d commits: first %q", len(got), got[0])
	}
	for i, s := range got {
		if want := fmt.Sprintf("Commit %d", 45-i); s != want {
			t.Fatalf("commit %d = %q, want %q (a gap or a duplicate)", i, s, want)
		}
	}
	if n, err := r.Count(context.Background(), rg, []string{"src"}); err != nil || n != 4 {
		t.Errorf("Count(src) = %d, %v; want 4", n, err)
	}
	if cs, err := r.Commits(rg, nil, 0, 0); err != nil || len(cs) != 0 {
		t.Errorf("n = 0: %v, %v", cs, err)
	}
	start, err := r.ParseRange("start..")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := r.Count(context.Background(), start, nil); n != 44 {
		t.Errorf("start.. counts %d, want 44", n)
	}
}

func TestParseRangeErrors(t *testing.T) {
	r, _ := open(t)
	for _, spec := range []string{"nope", "nope..main", "main..nope", "main...nope", "HEAD^{tree}", "-x"} {
		if _, err := r.ParseRange(spec); !errors.Is(err, gitexec.ErrUnknownRevision) {
			t.Errorf("ParseRange(%q) = %v, want ErrUnknownRevision", spec, err)
		}
	}

	er, err := Open(testrepo.Empty(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []string{"", "HEAD", "..HEAD"} {
		if _, err := er.ParseRange(spec); !errors.Is(err, ErrNoCommitsYet) {
			t.Errorf("empty repository, ParseRange(%q) = %v, want ErrNoCommitsYet", spec, err)
		}
	}
	if _, err := er.ParseRange("main"); !errors.Is(err, gitexec.ErrUnknownRevision) {
		t.Errorf("empty repository, ParseRange(main) = %v, want ErrUnknownRevision", err)
	}
}

func TestSplitRange(t *testing.T) {
	tests := []struct {
		in       string
		a, b     string
		three, r bool
	}{
		{"main", "", "", false, false},
		{"", "", "", false, false},
		{"a..b", "a", "b", false, true},
		{"a...b", "a", "b", true, true},
		{"..b", "HEAD", "b", false, true},
		{"a...", "a", "HEAD", true, true},
	}
	for _, tt := range tests {
		a, b, three, r := SplitRange(tt.in)
		if a != tt.a || b != tt.b || three != tt.three || r != tt.r {
			t.Errorf("SplitRange(%q) = %q %q %v %v", tt.in, a, b, three, r)
		}
	}
}

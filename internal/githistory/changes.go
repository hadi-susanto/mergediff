package githistory

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
)

// Change is one file two trees differ in.
type Change struct {
	// Status is "M" (modified, including a mode or type change), "A" (added),
	// "D" (deleted) or "R" (renamed).
	Status  string
	Path    string // the path in the newer tree (the older one for a deleted file)
	OldPath string // renames only: the path in the older tree
	Score   int    // renames only: the similarity, 0-100
	// OldMode and Mode are the file modes ("100644", "100755", "120000" for a
	// symlink, "160000" for a submodule); "000000" where the file is absent.
	OldMode string
	Mode    string
	// Added and Deleted are the lines Git counts; -1 for a binary file.
	Added   int
	Deleted int
}

// IsSymlink reports whether the file is a symlink in either tree.
func (c Change) IsSymlink() bool { return c.OldMode == "120000" || c.Mode == "120000" }

// IsSubmodule reports whether the entry is a submodule in either tree.
func (c Change) IsSubmodule() bool { return c.OldMode == "160000" || c.Mode == "160000" }

// ModeOnly reports whether only the file's mode (or type) changed.
func (c Change) ModeOnly() bool {
	return c.Status == "M" && c.OldMode != c.Mode && c.Added == 0 && c.Deleted == 0
}

// emptyTree returns the id of the empty tree in this repository's hash
// algorithm.
func (r *Repo) emptyTree() (string, error) {
	out, err := r.GitIn(strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", err
	}
	return gitexec.FirstLine(out), nil
}

// RootChanges returns the files of the commit hash as added: the
// differences between the empty tree and the commit, as for a root commit.
func (r *Repo) RootChanges(hash string, specs []string) ([]Change, error) {
	empty, err := r.emptyTree()
	if err != nil {
		return nil, err
	}
	return r.Changes(empty, hash, specs)
}

// Changes returns the files that differ between the trees of from and to
// (commits or trees, as full hashes), renames detected, sorted by path. specs
// limit it to paths relative to the top level (Repo.Pathspecs); none means
// the whole tree.
func (r *Repo) Changes(from, to string, specs []string) ([]Change, error) {
	args := func(format string) []string {
		a := []string{"diff-tree", "-r", "-z", "-M", format, "--no-commit-id", from, to, "--"}
		return append(a, specs...)
	}
	rawOut, err := r.Git(args("--raw")...)
	if err != nil {
		return nil, err
	}
	changes, err := parseRaw(gitexec.SplitNUL(rawOut))
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return []Change{}, nil
	}
	statOut, err := r.Git(args("--numstat")...)
	if err != nil {
		return nil, err
	}
	stats, err := parseNumstat(gitexec.SplitNUL(statOut))
	if err != nil {
		return nil, err
	}
	for i := range changes {
		if st, ok := stats[changes[i].Path]; ok {
			changes[i].Added, changes[i].Deleted = st[0], st[1]
		}
	}
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, nil
}

// parseRaw reads "diff-tree --raw -z": ":oldmode newmode oldhash newhash
// status" then the path, or two paths for a rename or copy.
func parseRaw(tokens []string) ([]Change, error) {
	changes := []Change{}
	for i := 0; i < len(tokens); i++ {
		head := tokens[i]
		if !strings.HasPrefix(head, ":") {
			return nil, fmt.Errorf("git diff-tree: unexpected record %q", head)
		}
		f := strings.Fields(head[1:])
		if len(f) != 5 {
			return nil, fmt.Errorf("git diff-tree: unexpected record %q", head)
		}
		c := Change{OldMode: f[0], Mode: f[1], Status: string(f[4][0])}
		paths := 1
		if c.Status == "R" || c.Status == "C" {
			paths = 2
			c.Score, _ = strconv.Atoi(f[4][1:])
		}
		if i+paths > len(tokens)-1 {
			return nil, fmt.Errorf("git diff-tree: record %q has no path", head)
		}
		if paths == 2 {
			c.OldPath, c.Path = tokens[i+1], tokens[i+2]
		} else {
			c.Path = tokens[i+1]
		}
		i += paths
		switch c.Status {
		case "T":
			c.Status = "M" // a type change is a modification
		case "C":
			c.Status = "A" // a copy is a new file (copies are not detected: -M only)
			c.OldPath, c.Score = "", 0
		}
		changes = append(changes, c)
	}
	return changes, nil
}

// parseNumstat reads "diff-tree --numstat -z": "added\tdeleted\tpath", or
// "added\tdeleted\t" followed by the old and the new path for a rename. It
// returns [added, deleted] by the new path, -1 for a binary file.
func parseNumstat(tokens []string) (map[string][2]int, error) {
	stats := make(map[string][2]int, len(tokens))
	for i := 0; i < len(tokens); i++ {
		f := strings.SplitN(tokens[i], "\t", 3)
		if len(f) != 3 {
			return nil, fmt.Errorf("git diff-tree: unexpected numstat record %q", tokens[i])
		}
		path := f[2]
		if path == "" { // a rename: the paths follow
			if i+2 >= len(tokens) {
				return nil, fmt.Errorf("git diff-tree: numstat record %q has no paths", tokens[i])
			}
			path = tokens[i+2]
			i += 2
		}
		st := [2]int{-1, -1}
		if f[0] != "-" || f[1] != "-" {
			a, errA := strconv.Atoi(f[0])
			d, errD := strconv.Atoi(f[1])
			if errA != nil || errD != nil {
				return nil, fmt.Errorf("git diff-tree: unexpected numstat record %q", tokens[i])
			}
			st = [2]int{a, d}
		}
		stats[path] = st
	}
	return stats, nil
}

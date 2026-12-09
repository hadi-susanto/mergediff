package gitconflict

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
)

// OpKind is the operation that stopped with conflicts.
type OpKind string

const (
	// OpNone: conflicts without an operation in progress, e.g. after
	// "git stash pop".
	OpNone       OpKind = "none"
	OpMerge      OpKind = "merge"
	OpRebase     OpKind = "rebase"
	OpCherryPick OpKind = "cherry-pick"
	OpRevert     OpKind = "revert"
)

// Phrase is part of the operation sentence; Strong parts are names
// (branches, commits) the UI shows in bold.
type Phrase struct {
	Text   string `json:"text"`
	Strong bool   `json:"strong"`
}

// Operation describes what is in progress, for the Conflicts window.
type Operation struct {
	Kind OpKind `json:"kind"`
	// Sentence is e.g. "Merging origin/main into feature/checkout".
	Sentence []Phrase `json:"sentence"`
	// YoursLabel and TheirsLabel name the two sides (branch names where
	// possible, else short hashes); TheirsLabel is "" when unknown.
	YoursLabel  string `json:"yoursLabel"`
	TheirsLabel string `json:"theirsLabel"`
	// Next is the command that finishes the operation once every conflict
	// is resolved. mergediff only shows it.
	Next string `json:"next"`
}

// Text returns the sentence as plain text.
func (o Operation) Text() string {
	var b strings.Builder
	for _, p := range o.Sentence {
		b.WriteString(p.Text)
	}
	return b.String()
}

// Sides returns the Yours / Theirs mapping for the operation.
func (o Operation) Sides() Sides { return SidesFor(o.Kind) }

// stateFiles are the Git state files Operation reads ("HEAD" for the
// current branch).
var stateFiles = []string{"HEAD", "rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "REBASE_HEAD"}

// rebaseFiles are the files of a rebase directory Operation reads.
var rebaseFiles = []string{"applying", "head-name", "orig-head", "onto"}

// opCache is the last Operation and the state files' contents it was
// detected from. The Conflicts window asks on every call (each row
// selection), and naming the sides takes several git processes (name-rev
// is slow in a large repository); reading the small state files is enough
// to tell whether anything changed.
type opCache struct {
	mu    sync.Mutex
	paths map[string]string // stateFiles' file names, from rev-parse --git-path
	key   string            // the state files' contents op was detected from
	op    Operation
	valid bool
}

// Operation detects the operation in progress from Git's state files and
// names its sides. It is best effort: a label that cannot be determined
// falls back to a short hash or "HEAD", and it never fails. The result is
// kept until a state file changes.
func (r *Repo) Operation() Operation {
	c := &r.op
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.paths == nil {
		paths, err := r.gitPaths(stateFiles...)
		if err != nil {
			return r.detectOperation(map[string]string{}) // not cached: try again next time
		}
		c.paths = paths
	}
	key := stateKey(c.paths)
	if c.valid && key == c.key {
		return c.op
	}
	c.op, c.key, c.valid = r.detectOperation(c.paths), key, true
	return c.op
}

// stateKey is the contents of the state files (and of a rebase
// directory's files) at paths, one after another; a missing file counts
// as empty.
func stateKey(paths map[string]string) string {
	var b strings.Builder
	add := func(name string) {
		data, _ := os.ReadFile(name)
		b.Write(data)
		b.WriteByte(0)
	}
	for _, n := range stateFiles {
		if n == "rebase-merge" || n == "rebase-apply" {
			for _, f := range rebaseFiles {
				add(filepath.Join(paths[n], f))
			}
			continue
		}
		add(paths[n])
	}
	return b.String()
}

// detectOperation is Operation without the cache.
func (r *Repo) detectOperation(paths map[string]string) Operation {
	current := r.currentBranch()
	mergeHead := readLine(paths["MERGE_HEAD"])
	pickHead := readLine(paths["CHERRY_PICK_HEAD"])
	revertHead := readLine(paths["REVERT_HEAD"])

	if op, ok := r.rebase(paths); ok {
		// A merge, cherry-pick or revert inside the rebase (a merge step of
		// --rebase-merges, or one run at an "edit" stop) is what stopped:
		// its sides are not swapped. A rebase's own picks never write
		// MERGE_HEAD, and CHERRY_PICK_HEAD (older Git) only for the commit
		// being rebased; without REBASE_HEAD (Git < 2.17) it stays a rebase.
		then := ", then " + op.Next
		switch rebaseHead := readLine(paths["REBASE_HEAD"]); {
		case mergeHead != "":
			inner := r.mergeOp(mergeHead, current)
			inner.Next += then
			return inner
		case pickHead != "" && rebaseHead != "" && pickHead != rebaseHead:
			inner := r.pickOp(OpCherryPick, pickHead, current)
			inner.Next += then
			return inner
		case revertHead != "":
			inner := r.pickOp(OpRevert, revertHead, current)
			inner.Next += then
			return inner
		}
		return op
	}
	switch {
	case mergeHead != "":
		return r.mergeOp(mergeHead, current)
	case pickHead != "":
		return r.pickOp(OpCherryPick, pickHead, current)
	case revertHead != "":
		return r.pickOp(OpRevert, revertHead, current)
	}
	return Operation{
		Kind:       OpNone,
		Sentence:   []Phrase{{"Resolving conflicts", false}},
		YoursLabel: current,
		Next:       "git commit",
	}
}

// rebase is the rebase in progress, if any ("git am" does not count).
func (r *Repo) rebase(paths map[string]string) (Operation, bool) {
	for _, dir := range []string{paths["rebase-merge"], paths["rebase-apply"]} {
		if dir == "" || !isDir(dir) {
			continue
		}
		// rebase-apply is also used by "git am"; "applying" marks that.
		if exists(filepath.Join(dir, "applying")) {
			break
		}
		branch := strings.TrimPrefix(readLine(filepath.Join(dir, "head-name")), "refs/heads/")
		if branch == "" || branch == "detached HEAD" {
			branch = r.label(readLine(filepath.Join(dir, "orig-head")))
		}
		upstream := r.label(readLine(filepath.Join(dir, "onto")))
		return Operation{
			Kind:        OpRebase,
			Sentence:    []Phrase{{"Rebasing ", false}, {branch, true}, {" onto ", false}, {upstream, true}},
			YoursLabel:  branch,
			TheirsLabel: upstream,
			Next:        "git rebase --continue",
		}, true
	}
	return Operation{}, false
}

// mergeOp is a merge of head into current.
func (r *Repo) mergeOp(head, current string) Operation {
	theirs := r.label(head)
	return Operation{
		Kind:        OpMerge,
		Sentence:    []Phrase{{"Merging ", false}, {theirs, true}, {" into ", false}, {current, true}},
		YoursLabel:  current,
		TheirsLabel: theirs,
		Next:        "git merge --continue",
	}
}

// pickOp is a cherry-pick or revert of commit head onto current.
func (r *Repo) pickOp(kind OpKind, head, current string) Operation {
	short, subject := r.commitSummary(head)
	verb, next := "Cherry-picking ", "git cherry-pick --continue"
	if kind == OpRevert {
		verb, next = "Reverting ", "git revert --continue"
	}
	return Operation{
		Kind:        kind,
		Sentence:    []Phrase{{verb, false}, {short, true}, {" " + subject, false}},
		YoursLabel:  current,
		TheirsLabel: short,
		Next:        next,
	}
}

// currentBranch is HEAD's branch name, else its short hash, else "HEAD".
func (r *Repo) currentBranch() string {
	if out, err := r.Git("symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		if b := gitexec.FirstLine(out); b != "" {
			return b
		}
	}
	if s := r.short("HEAD"); s != "" {
		return s
	}
	return "HEAD"
}

// label names a commit by a branch (or tag) pointing at or near it, else
// by its short hash.
func (r *Repo) label(rev string) string {
	if rev == "" {
		return "HEAD"
	}
	out, err := r.Git("name-rev", "--name-only", "--no-undefined", rev)
	if err == nil {
		name := gitexec.FirstLine(out)
		name = strings.TrimSuffix(name, "^0")
		name = strings.TrimPrefix(name, "remotes/")
		name = strings.TrimPrefix(name, "tags/")
		if name != "" {
			return name
		}
	}
	if s := r.short(rev); s != "" {
		return s
	}
	return rev
}

// short returns rev's abbreviated hash, or "".
func (r *Repo) short(rev string) string {
	out, err := r.Git("rev-parse", "--short", "--verify", "-q", rev+"^{commit}")
	if err != nil {
		return ""
	}
	return gitexec.FirstLine(out)
}

// commitSummary returns a commit's short hash and subject.
func (r *Repo) commitSummary(rev string) (short, subject string) {
	out, err := r.Git("log", "-1", "--format=%h%x00%s", rev, "--")
	if err == nil {
		if h, s, ok := strings.Cut(gitexec.FirstLine(out), "\x00"); ok && h != "" {
			return h, s
		}
	}
	if h := r.short(rev); h != "" {
		return h, ""
	}
	return rev, ""
}

// readLine returns the first line of a file, trimmed, or "" if it cannot
// be read.
func readLine(name string) string {
	if name == "" {
		return ""
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(gitexec.FirstLine(data))
}

func isDir(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

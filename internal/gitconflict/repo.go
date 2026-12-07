package gitconflict

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"

	"github.com/hadi-susanto/mergediff/internal/gitexec"
)

// Repo is a Git working tree: the shared gitexec.Repo (Top, Prefix, Version,
// Name, Abs, Pathspecs) plus what only the conflict code needs.
type Repo struct {
	*gitexec.Repo

	// writes serialises the commands that change the index (Accept,
	// SaveMerged): the Conflicts window and its merge windows call them
	// concurrently, and two at once fail on Git's index.lock.
	writes sync.Mutex

	// The merge style Edited merges with (conflictStyle).
	styleOnce sync.Once
	style     string

	// op caches Operation while Git's state files stay the same.
	op opCache
}

// Open finds the Git working tree that contains dir. It fails with
// ErrNoGit, ErrGitTooOld or ErrNotWorkTree (all checked with errors.Is).
func Open(dir string) (*Repo, error) {
	r, err := gitexec.Open(dir)
	if err != nil {
		return nil, err
	}
	return &Repo{Repo: r}, nil
}

// git runs git in the top-level directory and returns its output.
func (r *Repo) git(args ...string) ([]byte, error) { return r.Git(args...) }

// gitIn is git with standard input.
func (r *Repo) gitIn(stdin io.Reader, args ...string) ([]byte, error) { return r.GitIn(stdin, args...) }

// gitPaths returns the file names of Git state files (e.g. "MERGE_HEAD",
// "rebase-merge"), with "rev-parse --git-path" so linked worktrees work.
func (r *Repo) gitPaths(names ...string) (map[string]string, error) {
	args := []string{"rev-parse"}
	for _, n := range names {
		args = append(args, "--git-path", n)
	}
	out, err := r.git(args...)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if len(lines) != len(names) {
		return nil, fmt.Errorf("git rev-parse --git-path: expected %d lines, got %d", len(names), len(lines))
	}
	paths := make(map[string]string, len(names))
	for i, n := range names {
		p := filepath.FromSlash(strings.TrimSuffix(lines[i], "\r"))
		if !filepath.IsAbs(p) {
			p = filepath.Join(filepath.FromSlash(r.Top), p)
		}
		paths[n] = p
	}
	return paths, nil
}

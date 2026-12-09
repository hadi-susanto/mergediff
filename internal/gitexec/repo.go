package gitexec

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Repo is a Git working tree.
type Repo struct {
	// Top is the working tree's top-level directory, as Git reports it.
	Top string
	// Prefix is the directory Open was called in, relative to Top, with "/"
	// separators and a trailing "/"; "" at the top level.
	Prefix string
	// Version is the version of the git executable.
	Version Version

	exe string
}

// Open finds the Git working tree that contains dir. It fails with
// ErrNoGit, ErrGitTooOld or ErrNotWorkTree (all checked with errors.Is).
func Open(dir string) (*Repo, error) {
	exe, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoGit, err)
	}
	out, err := Run(context.Background(), exe, "", nil, "version")
	if err != nil {
		return nil, err
	}
	v, err := ParseVersion(FirstLine(out))
	if err != nil {
		return nil, err
	}
	if v.Less(MinVersion) {
		return nil, fmt.Errorf("%w: found %s, need %s or later", ErrGitTooOld, v, MinVersion)
	}
	// --show-toplevel fails inside .git and prints nothing useful in a
	// bare repository, so ask first whether dir is in a working tree.
	out, err = Run(context.Background(), exe, dir, nil, "rev-parse", "--is-inside-work-tree")
	if err != nil || FirstLine(out) != "true" {
		return nil, fmt.Errorf("%s: %w", dir, ErrNotWorkTree)
	}
	out, err = Run(context.Background(), exe, dir, nil, "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if len(lines) < 1 || lines[0] == "" {
		return nil, fmt.Errorf("%s: %w", dir, ErrNotWorkTree)
	}
	r := &Repo{Top: strings.TrimSuffix(lines[0], "\r"), Version: v, exe: exe}
	if len(lines) > 1 {
		r.Prefix = strings.TrimSuffix(lines[1], "\r")
	}
	return r, nil
}

// Git runs git in the top-level directory and returns its output.
func (r *Repo) Git(args ...string) ([]byte, error) {
	return Run(context.Background(), r.exe, r.Top, nil, args...)
}

// GitContext is Git that ctx can stop (see Run).
func (r *Repo) GitContext(ctx context.Context, args ...string) ([]byte, error) {
	return Run(ctx, r.exe, r.Top, nil, args...)
}

// GitIn is Git with standard input.
func (r *Repo) GitIn(stdin io.Reader, args ...string) ([]byte, error) {
	return Run(context.Background(), r.exe, r.Top, stdin, args...)
}

// Name is the name of the top-level directory, e.g. for a window title.
func (r *Repo) Name() string {
	return filepath.Base(filepath.FromSlash(r.Top))
}

// Abs returns the absolute file name of path (relative to Top, "/"
// separators).
func (r *Repo) Abs(p string) string {
	return filepath.Join(filepath.FromSlash(r.Top), filepath.FromSlash(p))
}

// Pathspecs turns PATH arguments, relative to the directory Open was called
// in (or absolute), into paths relative to Top. A path naming the whole
// working tree yields nil, which means "no limit". Paths outside the
// working tree fail with ErrOutsideRepo.
func (r *Repo) Pathspecs(args []string) ([]string, error) {
	var specs []string
	for _, a := range args {
		var p string
		if filepath.IsAbs(a) {
			rel, err := r.relFromAbs(a)
			if err != nil {
				return nil, err
			}
			p = rel
		} else {
			p = path.Clean(r.Prefix + filepath.ToSlash(a))
		}
		if p == ".." || strings.HasPrefix(p, "../") {
			return nil, fmt.Errorf("%s: %w", a, ErrOutsideRepo)
		}
		if p == "." {
			return nil, nil // the whole working tree
		}
		specs = append(specs, p)
	}
	return specs, nil
}

// relFromAbs returns abs relative to Top, comparing real paths so a
// symlinked top level or temporary directory still matches. Only abs's
// directory is resolved first: a symlink in the working tree is a file Git
// tracks, so naming it limits to the link, wherever it points (the path
// may also not exist: a deleted file). Only a path that is outside the
// working tree that way is resolved whole (a symlink to the checkout).
func (r *Repo) relFromAbs(abs string) (string, error) {
	top := filepath.FromSlash(r.Top)
	if t, err := filepath.EvalSymlinks(top); err == nil {
		top = t
	}
	target := filepath.Clean(abs)
	if d, err := filepath.EvalSymlinks(filepath.Dir(target)); err == nil {
		target = filepath.Join(d, filepath.Base(target))
	}
	rel, err := filepath.Rel(top, target)
	if err == nil && !outside(rel) {
		return path.Clean(filepath.ToSlash(rel)), nil
	}
	if t, terr := filepath.EvalSymlinks(abs); terr == nil {
		if rel, err := filepath.Rel(top, t); err == nil && !outside(rel) {
			return path.Clean(filepath.ToSlash(rel)), nil
		}
	}
	return "", fmt.Errorf("%s: %w", abs, ErrOutsideRepo)
}

// outside reports whether rel, from filepath.Rel, leaves its base.
func outside(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Batch returns the raw content of objects (names Git understands, one
// per line), read with one "git cat-file --batch". A missing object is
// left out of the map.
func (r *Repo) Batch(objects []string) (map[string][]byte, error) {
	blobs := make(map[string][]byte, len(objects))
	if len(objects) == 0 {
		return blobs, nil
	}
	var in strings.Builder
	for _, o := range objects {
		in.WriteString(o)
		in.WriteByte('\n')
	}
	out, err := r.GitIn(strings.NewReader(in.String()), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	br := bufio.NewReader(bytes.NewReader(out))
	for range objects {
		header, err := br.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git cat-file --batch: short output: %w", err)
		}
		f := strings.Fields(header)
		if len(f) == 2 && f[1] == "missing" {
			continue // e.g. a partial clone; the content read will report it
		}
		if len(f) != 3 {
			return nil, fmt.Errorf("git cat-file --batch: unexpected header %q", header)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, fmt.Errorf("git cat-file --batch: unexpected header %q", header)
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(br, data); err != nil {
			return nil, fmt.Errorf("git cat-file --batch: short output: %w", err)
		}
		if _, err := br.Discard(1); err != nil { // the "\n" after the content
			return nil, fmt.Errorf("git cat-file --batch: short output: %w", err)
		}
		blobs[f[0]] = data
	}
	return blobs, nil
}

// BatchCheck returns the size in bytes of each object (a name Git
// understands, such as "<rev>:<path>"), -1 for one that does not exist or
// whose name cannot be passed on a line, with one "cat-file --batch-check".
func (r *Repo) BatchCheck(objs []string) ([]int64, error) {
	sizes := make([]int64, len(objs))
	if len(objs) == 0 {
		return sizes, nil
	}
	var in strings.Builder
	for _, o := range objs {
		if strings.ContainsAny(o, "\n\r") {
			o = "" // keeps the line count: an empty name is "missing"
		}
		in.WriteString(o)
		in.WriteByte('\n')
	}
	out, err := r.GitIn(strings.NewReader(in.String()), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
	if len(lines) != len(objs) {
		return nil, fmt.Errorf("git cat-file --batch-check: %d answers for %d objects", len(lines), len(objs))
	}
	for i, l := range lines {
		n, err := strconv.ParseInt(strings.TrimSpace(l), 10, 64)
		if err != nil {
			n = -1 // "<name> missing"
		}
		sizes[i] = n
	}
	return sizes, nil
}

// Filtered returns the content of obj (e.g. "<rev>:<path>" or
// ":<stage>:<path>") as a checkout would write it: "cat-file --filters"
// applies the same smudge and line-ending conversion, without touching the
// working tree.
func (r *Repo) Filtered(obj string) ([]byte, error) {
	return r.Git("cat-file", "--filters", obj)
}

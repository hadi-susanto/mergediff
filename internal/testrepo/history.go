package testrepo

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// HistoryRepo is a repository built by History.
type HistoryRepo struct {
	// Dir is the working tree.
	Dir string
	// Commit maps the names below to full hashes.
	Commit map[string]string

	t testing.TB
}

// Git runs git in the repository and returns its trimmed output.
func (h *HistoryRepo) Git(args ...string) string {
	h.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", h.Dir, "-c", "user.name=t",
		"-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).Output()
	if err != nil {
		h.t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

// History creates a repository with commits for reading history, on branch
// main, and returns it. Commit names:
//
//	root    README.md, src/Cart.java, legacy/Old.java, run.sh (644), crlf.txt (CRLF), eol.txt
//	        (.gitattributes: text eol=crlf)
//	change  modifies README.md; adds docs/new.txt, data.bin (binary), link (symlink),
//	        vendor/lib (a submodule entry); deletes legacy/Old.java; renames src/Cart.java
//	        to src/Checkout.java with edits; makes run.sh executable (mode only)
//	feat    on branch feature, from change: adds feature.txt
//	main2   on main, from change: adds main.txt
//	merge   merges feature into main (two parents: main2, feat)
//	empty   an empty commit
//
// "change" carries the annotated tag v1. Git's global and system config are
// ignored. The symlink is skipped (a regular file stands in) on Windows. It
// skips the test when git is not installed.
func History(t testing.TB) *HistoryRepo {
	t.Helper()
	dir, git := setup(t)
	h := &HistoryRepo{Dir: dir, Commit: map[string]string{}, t: t}
	write := func(name, text string, mode os.FileMode) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(name, msg string) {
		t.Helper()
		git(false, "add", "-A")
		git(false, "commit", "-q", "--allow-empty", "-m", msg)
		h.Commit[name] = h.Git("rev-parse", "HEAD")
	}

	cart := make([]string, 20)
	for i := range cart {
		cart[i] = "line " + string(rune('a'+i)) + " of the cart\n"
	}
	write("README.md", "# shop\n", 0o644)
	write("src/Cart.java", strings.Join(cart, ""), 0o644)
	write("legacy/Old.java", "old\n", 0o644)
	write("run.sh", "#!/bin/sh\necho hi\n", 0o644)
	write("crlf.txt", "one\r\ntwo\r\n", 0o644)
	write(".gitattributes", "eol.txt text eol=crlf\n", 0o644)
	write("eol.txt", "alpha\nbeta\n", 0o644)
	commit("root", "Start the shop")

	write("README.md", "# shop\n\nA small shop.\n", 0o644)
	write("docs/new.txt", "new\n", 0o644)
	write("data.bin", "\x00\x01\x02\x03binary", 0o644)
	if runtime.GOOS == "windows" {
		write("link", "README.md", 0o644)
	} else if err := os.Symlink("README.md", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "legacy", "Old.java")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "src", "Cart.java"), filepath.Join(dir, "src", "Checkout.java")); err != nil {
		t.Fatal(err)
	}
	cart[3], cart[7] = "line d changed\n", "line h changed\n"
	write("src/Checkout.java", strings.Join(cart, ""), 0o644)
	if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(false, "add", "-A")
	git(false, "update-index", "--add", "--cacheinfo", "160000,"+h.Commit["root"]+",vendor/lib")
	git(false, "update-index", "--chmod=+x", "run.sh")
	// An uninitialised submodule: an empty directory, which "add -A" leaves alone.
	if err := os.MkdirAll(filepath.Join(dir, "vendor", "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(false, "commit", "-q", "-m", "Rework the cart")
	h.Commit["change"] = h.Git("rev-parse", "HEAD")
	git(false, "tag", "-a", "v1", "-m", "version 1")

	git(false, "checkout", "-q", "-b", "feature")
	write("feature.txt", "feature\n", 0o644)
	commit("feat", "Add the feature")
	git(false, "checkout", "-q", "main")
	write("main.txt", "main\n", 0o644)
	commit("main2", "Work on main")
	git(false, "merge", "-q", "--no-ff", "-m", "Merge branch 'feature'", "feature")
	h.Commit["merge"] = h.Git("rev-parse", "HEAD")
	git(false, "commit", "-q", "--allow-empty", "-m", "Nothing changed")
	h.Commit["empty"] = h.Git("rev-parse", "HEAD")
	return h
}

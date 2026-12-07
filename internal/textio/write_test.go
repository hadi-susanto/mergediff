package textio

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeRaw(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil { // not narrowed by the umask
		t.Fatal(err)
	}
}

func readRaw(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// leftovers lists the temporary files WriteFileAtomic may have left in dir.
func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var tmp []string
	for _, e := range entries {
		if strings.Contains(e.Name(), ".mergediff-") {
			tmp = append(tmp, e.Name())
		}
	}
	return tmp
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	writeRaw(t, path, "old\r\n", 0o640)

	st, err := WriteFileAtomic(path, "new\nline", CRLF)
	if err != nil {
		t.Fatal(err)
	}
	if got := readRaw(t, path); got != "new\r\nline" {
		t.Errorf("content %q", got)
	}
	info, _ := os.Stat(path)
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, want 0640", info.Mode().Perm())
	}
	if tmp := leftovers(t, dir); len(tmp) != 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
	if same, err := st.Unchanged(path); err != nil || !same {
		t.Errorf("returned stamp does not match the file: %v %v", same, err)
	}
	// Taken from the temporary file before the rename, which keeps it.
	if info, _ := os.Stat(path); !st.ModTime.Equal(info.ModTime()) || st.Size != info.Size() {
		t.Errorf("stamp %v/%d, file %v/%d", st.ModTime, st.Size, info.ModTime(), info.Size())
	}
}

func TestReadFileStamp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	writeRaw(t, path, "one\r\ntwo", 0o644)
	f, st, err := ReadFileStamp(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Text != "one\ntwo" || f.EOL != CRLF {
		t.Errorf("file %+v", f)
	}
	want, err := StampOf(path)
	if err != nil {
		t.Fatal(err)
	}
	if st != want {
		t.Errorf("stamp %+v, want %+v", st, want)
	}
	writeRaw(t, path, "\x00", 0o644)
	if _, _, err := ReadFileStamp(path); !errors.Is(err, ErrBinary) {
		t.Errorf("binary: %v", err)
	}
}

func TestWriteFileAtomicFollowsSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "work", "main.go")
	os.MkdirAll(filepath.Dir(target), 0o755)
	writeRaw(t, target, "package old\n", 0o644)
	link := filepath.Join(dir, "link.go")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	if _, err := WriteFileAtomic(link, "package new\n", LF); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a regular file")
	}
	if got := readRaw(t, target); got != "package new\n" {
		t.Errorf("target content %q", got)
	}
	if tmp := leftovers(t, filepath.Dir(target)); len(tmp) != 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestWriteFileAtomicReadOnlyDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop writes here")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	writeRaw(t, path, "old\n", 0o644)
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)

	if _, err := WriteFileAtomic(path, "new\n", LF); err == nil {
		t.Fatal("writing into a read-only directory succeeded")
	} else if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q does not name the file", err)
	}
	if got := readRaw(t, path); got != "old\n" {
		t.Errorf("file changed to %q", got)
	}
	if tmp := leftovers(t, dir); len(tmp) != 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestWriteFileAtomicMissingFile(t *testing.T) {
	if _, err := WriteFileAtomic(filepath.Join(t.TempDir(), "none.txt"), "x", LF); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want not-exist", err)
	}
}

func TestStampUnchanged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	writeRaw(t, path, "one\n", 0o644)
	st, err := StampOf(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool, what string) {
		t.Helper()
		got, err := st.Unchanged(path)
		if err != nil || got != want {
			t.Errorf("%s: Unchanged = %v, %v; want %v", what, got, err, want)
		}
	}
	check(true, "untouched")

	later := st.ModTime.Add(2 * time.Second)
	os.Chtimes(path, later, later)
	check(true, "touched, same content")

	writeRaw(t, path, "two\n", 0o644) // same size
	os.Chtimes(path, later.Add(time.Second), later.Add(time.Second))
	check(false, "same size, new content")

	writeRaw(t, path, "six\n", 0o644) // same size, and the time set back
	os.Chtimes(path, st.ModTime, st.ModTime)
	check(false, "same size and time, new content (coarse timestamps)")

	writeRaw(t, path, "longer\n", 0o644)
	check(false, "new size")

	os.Remove(path)
	check(false, "deleted")
}

func TestReplaceFileCreatesMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.toml")
	if err := ReplaceFile(path, []byte("a = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readRaw(t, path); got != "a = 1\n" {
		t.Errorf("content %q", got)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", fi.Mode().Perm())
	}
	if tmp := leftovers(t, dir); len(tmp) != 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestReplaceFileNewFileFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.txt")
	failed := errors.New("disk full")
	old := writeNew
	writeNew = func(f *os.File, data []byte) error {
		f.Write(data[:1]) // half written
		return failed
	}
	t.Cleanup(func() { writeNew = old })
	if err := ReplaceFile(path, []byte("abc\n"), 0o644); !errors.Is(err, failed) {
		t.Fatalf("ReplaceFile = %v, want %v", err, failed)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a half-written new file is left: %v", err)
	}
}

func TestReplaceFileKeepsModeAndLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.txt")
	writeRaw(t, target, "old\n", 0o640)
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	if err := ReplaceFile(link, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a regular file")
	}
	if got := readRaw(t, target); got != "new\n" {
		t.Errorf("target content %q", got)
	}
	if fi, _ := os.Stat(target); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, want 0640 kept", fi.Mode().Perm())
	}
}

func TestReplaceFileDanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(filepath.Join(dir, "gone", "x.txt"), link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	if err := ReplaceFile(link, []byte("x"), 0o644); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("err = %v, want not-exist", err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the dangling symlink was replaced")
	}
}

// MERGED and a resolved working-tree file are written with WriteFile: an
// existing file is replaced atomically, keeping its mode and symlink.
func TestWriteFileReplacesAtomically(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "merged.txt")
	writeRaw(t, target, "<<<<<<< ours\n", 0o755)
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	before, _ := os.Stat(target)
	if err := WriteFile(link, "a\nb\n", CRLF); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(target); os.SameFile(before, after) {
		t.Error("written in place: a crash could leave it half written")
	}
	if got := readRaw(t, target); got != "a\r\nb\r\n" {
		t.Errorf("content %q", got)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a regular file")
	}
	if fi, _ := os.Stat(target); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o755 {
		t.Errorf("mode %v, want 0755 kept", fi.Mode().Perm())
	}
	if tmp := leftovers(t, dir); len(tmp) != 0 {
		t.Errorf("temporary files left: %v", tmp)
	}
}

func TestWriteFileCreatesMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.txt")
	if err := WriteFile(path, "x\n", LF); err != nil {
		t.Fatal(err)
	}
	if got := readRaw(t, path); got != "x\n" {
		t.Errorf("content %q", got)
	}
	if err := WriteFile(filepath.Join(t.TempDir(), "no-dir", "out.txt"), "x\n", LF); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing directory: err = %v, want not-exist", err)
	}
}

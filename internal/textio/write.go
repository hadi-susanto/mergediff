package textio

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// MaxOpenSize is the largest file mergediff opens as text in a window (and
// the directory diff counts lines for). Larger files are refused: the
// editor would be slow, and such files are rarely edited by hand.
const MaxOpenSize = 5 * 1024 * 1024

// Stamp identifies a file's content when it was read or written, to tell
// whether it changed on disk since.
type Stamp struct {
	Size    int64
	ModTime time.Time
	Sum     [sha256.Size]byte
}

// StampOf reads path (following symlinks) and returns its stamp.
func StampOf(path string) (Stamp, error) {
	f, err := os.Open(path)
	if err != nil {
		return Stamp{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Stamp{}, err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return Stamp{}, fmt.Errorf("read %s: %w", path, err)
	}
	s := Stamp{Size: info.Size(), ModTime: info.ModTime()}
	copy(s.Sum[:], h.Sum(nil))
	return s, nil
}

// StampBytes is the stamp of data as written to path: size and checksum
// from data, modification time from the file.
func StampBytes(path string, data []byte) (Stamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Stamp{}, err
	}
	return Stamp{Size: int64(len(data)), ModTime: info.ModTime(), Sum: sha256.Sum256(data)}, nil
}

// ReadFileStamp is ReadFile that also returns the stamp of the bytes read,
// taken from the same read so a change in between cannot be missed.
func ReadFileStamp(path string) (File, Stamp, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, Stamp{}, err
	}
	f, err := Decode(data)
	if err != nil {
		return File{}, Stamp{}, fmt.Errorf("%s: %w", path, err)
	}
	st, err := StampBytes(path, data)
	if err != nil {
		return File{}, Stamp{}, err
	}
	return f, st, nil
}

// Unchanged reports whether path still has the content s was taken from.
// An equal size and modification time count as unchanged without reading
// the file; otherwise the checksum decides, so touching a file does not
// count as a change. A missing file has changed.
func (s Stamp) Unchanged(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Size() != s.Size {
		return false, nil
	}
	if info.ModTime().Equal(s.ModTime) {
		return true, nil
	}
	now, err := StampOf(path)
	if err != nil {
		return false, err
	}
	return bytes.Equal(now.Sum[:], s.Sum[:]), nil
}

// WriteFileAtomic writes LF text to the existing file path in the given
// line-ending style through ReplaceFile: readers see either the old file
// or the new one, a symlink's target is written and the file keeps its
// permission bits. A missing file is an error. It returns the stamp of
// what was written.
func WriteFileAtomic(path, text string, eol EOL) (Stamp, error) {
	if _, err := os.Stat(path); err != nil {
		return Stamp{}, err
	}
	data := Encode(text, eol)
	if err := ReplaceFile(path, data, 0o644); err != nil {
		return Stamp{}, err
	}
	return StampBytes(path, data)
}

// ReplaceFile writes data to path so that readers see either the old file
// or the new one, never half of it: the bytes go to a temporary file in
// the same directory, which is synced and renamed over the target. A
// symlink is followed and its target written (the link stays a link); a
// symlink to nothing is an error. An existing file keeps its permission
// bits; as a new file it gets a new inode and the current user as owner,
// so other hard links keep the old content. A missing file is created
// directly with perm less the umask (its directory must exist). On
// failure an existing file is left as it was and no temporary file
// remains.
func ReplaceFile(path string, data []byte, perm fs.FileMode) error {
	target, err := filepath.EvalSymlinks(path)
	switch {
	case err == nil:
		info, err := os.Stat(target)
		if err != nil {
			return err
		}
		perm = info.Mode().Perm()
	case errors.Is(err, fs.ErrNotExist):
		if _, lerr := os.Lstat(path); lerr == nil {
			return err // a symlink to nothing: there is no file to replace
		}
		return createFile(path, data, perm)
	default:
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".mergediff-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	done := false
	defer func() {
		if !done {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	done = true
	if err := os.Rename(tmp.Name(), target); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

// createFile writes data to the new file path (an error if it exists by
// now), with perm less the umask, and syncs it.
func createFile(path string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

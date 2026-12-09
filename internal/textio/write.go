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

// ErrTooLarge is returned for a file over MaxOpenSize.
var ErrTooLarge = fmt.Errorf("larger than %d MB", MaxOpenSize>>20)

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

// stampFrom is the stamp of data, which is what the file info was taken
// from: size and checksum from data, modification time from info.
func stampFrom(info fs.FileInfo, data []byte) Stamp {
	return Stamp{Size: int64(len(data)), ModTime: info.ModTime(), Sum: sha256.Sum256(data)}
}

// ReadFileStamp is ReadFile that also returns the stamp of the bytes read.
func ReadFileStamp(path string) (File, Stamp, error) {
	fh, err := os.Open(path)
	if err != nil {
		return File{}, Stamp{}, err
	}
	defer fh.Close()
	info, err := fh.Stat()
	if err != nil {
		return File{}, Stamp{}, err
	}
	data, err := io.ReadAll(fh)
	if err != nil {
		return File{}, Stamp{}, fmt.Errorf("read %s: %w", path, err)
	}
	f, err := Decode(data)
	if err != nil {
		return File{}, Stamp{}, fmt.Errorf("%s: %w", path, err)
	}
	return f, stampFrom(info, data), nil
}

// Unchanged reports whether path still has the content s was taken from.
// A different size has changed; otherwise the checksum decides, always:
// an equal modification time proves nothing on filesystems with coarse
// timestamps (FAT 2 s, HFS+ 1 s, some network mounts), and touching a
// file does not count as a change. A missing file has changed.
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
	info, err := replaceFile(path, data, 0o644)
	if err != nil {
		return Stamp{}, err
	}
	return stampFrom(info, data), nil
}

// ReplaceFile writes data to path so that readers see either the old file
// or the new one, never half of it: the bytes go to a temporary file in
// the same directory, which is synced and renamed over the target. A
// symlink is followed and its target written (the link stays a link); a
// symlink to nothing is an error. An existing file keeps its permission
// bits; as a new file it gets a new inode and the current user as owner,
// so other hard links keep the old content. A missing file is created
// directly with perm less the umask (its directory must exist). On
// failure an existing file is left as it was, a missing one stays
// missing, and no temporary file remains.
func ReplaceFile(path string, data []byte, perm fs.FileMode) error {
	_, err := replaceFile(path, data, perm)
	return err
}

// replaceFile is ReplaceFile, returning the written file's info as taken
// from the file before it was renamed into place (a rename keeps the
// modification time), so a write by someone else just after it cannot
// lend the stamp its time.
func replaceFile(path string, data []byte, perm fs.FileMode) (fs.FileInfo, error) {
	target, err := filepath.EvalSymlinks(path)
	switch {
	case err == nil:
		info, err := os.Stat(target)
		if err != nil {
			return nil, err
		}
		perm = info.Mode().Perm()
	case errors.Is(err, fs.ErrNotExist):
		if _, lerr := os.Lstat(path); lerr == nil {
			return nil, err // a symlink to nothing: there is no file to replace
		}
		return createFile(path, data, perm)
	default:
		return nil, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".mergediff-*")
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	done := false
	defer func() {
		if !done {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Chmod(perm); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	// After Close (Windows may set the time when the handle closes), by
	// the temporary name: nobody else writes that file.
	info, err := os.Stat(tmp.Name())
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	done = true
	if err := os.Rename(tmp.Name(), target); err != nil {
		os.Remove(tmp.Name())
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	return info, nil
}

// createFile writes data to the new file path (an error if it exists by
// now), with perm less the umask, and syncs it. It returns the file's
// info as written. On failure the file is removed again.
func createFile(path string, data []byte, perm fs.FileMode) (fs.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return nil, err
	}
	err = writeNew(f, data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path) // ours: O_EXCL created it
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	return os.Stat(path)
}

// writeNew writes data to the new file f and syncs it (a variable so tests
// can make it fail).
var writeNew = func(f *os.File, data []byte) error {
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}

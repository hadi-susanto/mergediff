package dirdiff

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"
	"sync"

	"github.com/hadi-susanto/mergediff/internal/crash"
)

// chunkSize is how much of each file sameFiles reads at a time.
const chunkSize = 64 * 1024

// workers is how many files are read in parallel. Reading is mostly I/O,
// so it uses more goroutines than CPUs.
func workers() int {
	return min(16, max(4, 2*runtime.NumCPU()))
}

// compareContents checks the files of every entry that needs it, in
// parallel. Modified entries with equal sizes become Unchanged when their
// bytes are equal. Every other file is opened once, so an unreadable file
// shows as Error now rather than failing later.
func compareContents(entries []Entry, p *Progress) {
	jobs := make(chan *Entry)
	var wg sync.WaitGroup
	for range workers() {
		wg.Go(func() {
			defer crash.Guard()
			bufs := &buffers{a: make([]byte, chunkSize), b: make([]byte, chunkSize)}
			for e := range jobs {
				check(e, bufs)
				p.addCompared(1)
			}
		})
	}
	var settled int64 // entries that need no check
	for i := range entries {
		if entries[i].Note == "" && entries[i].Status != Error && entries[i].Status != Unchanged {
			jobs <- &entries[i]
		} else {
			settled++
		}
	}
	p.addCompared(settled)
	close(jobs)
	wg.Wait()
}

// buffers are one worker's read buffers, reused for every file pair so
// tens of thousands of comparisons do not churn the garbage collector.
type buffers struct{ a, b []byte }

// check settles one entry (see compareContents).
func check(e *Entry, bufs *buffers) {
	var err error
	switch {
	case e.Status == Modified && e.LeftSize == e.RightSize:
		var same bool
		if same, err = sameFiles(e.Left, e.Right, bufs); err == nil && same {
			e.Status = Unchanged
		}
	default:
		for _, p := range []string{e.Left, e.Right} {
			if p != "" && err == nil {
				err = readable(p)
			}
		}
	}
	if err != nil {
		e.Status, e.Note = Error, message(err)
	}
}

// readable reports an error if path cannot be opened for reading.
func readable(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

// sameFiles reports whether two files have the same bytes, reading both
// a chunk at a time so large files are never loaded whole.
func sameFiles(a, b string, bufs *buffers) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	if bufs == nil {
		bufs = &buffers{a: make([]byte, chunkSize), b: make([]byte, chunkSize)}
	}
	bufA, bufB := bufs.a, bufs.b
	for {
		na, errA := io.ReadFull(fa, bufA)
		nb, errB := io.ReadFull(fb, bufB)
		if err := readErr(errA); err != nil {
			return false, err
		}
		if err := readErr(errB); err != nil {
			return false, err
		}
		if !bytes.Equal(bufA[:na], bufB[:nb]) {
			return false, nil
		}
		if errA != nil || errB != nil { // at least one reached its end
			return errA != nil && errB != nil, nil
		}
	}
}

// readErr returns err unless it only marks the end of the file. Read
// errors from os already name the file.
func readErr(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return nil
	}
	return err
}

// Recheck compares one entry again from the files on disk, e.g. after a
// file was saved from its diff window: fresh sizes and status, then the
// same content check as Compare. A side that no longer exists becomes
// missing (Added / Deleted). Symlinks to directories are not rechecked.
func Recheck(e Entry) Entry {
	if e.Note == NoteSymlinkDir {
		return e
	}
	side := func(path string) *node {
		if path == "" {
			return nil
		}
		info, err := os.Stat(path) // follows symlinks, as walk does
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return &node{path: path, err: err}
		}
		return &node{path: path, size: info.Size()}
	}
	next := pair(e.Path, side(e.Left), side(e.Right))
	if next.Status != Error && next.Status != Unchanged && next.Note == "" {
		check(&next, &buffers{a: make([]byte, chunkSize), b: make([]byte, chunkSize)})
	}
	return next
}

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hadi-susanto/mergediff/internal/command"
)

// crashDir returns the directory crash logs are written to. It is a variable
// so tests can redirect it.
var crashDir = func() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mergediff"), nil
}

// reportCrash writes a panic or fatal error with its stack trace to stderr
// and to a crash log, because a GUI app may have no visible stderr. The
// caller exits afterwards.
func reportCrash(stderr io.Writer, what string, value any, stack []byte) {
	report := fmt.Sprintf("mergediff %s: %s: %v\n\n%s\n", Version(), what, value, stack)
	fmt.Fprint(stderr, report)
	path, err := writeCrashLog(report, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "mergediff: write crash log: %v\n", err)
		return
	}
	fmt.Fprintf(stderr, "mergediff: crash log written to %s\n", path)
}

// writeCrashLog writes report to a new file named by now and the process
// id; it never writes over an existing log.
func writeCrashLog(report string, now time.Time) (string, error) {
	dir, err := crashDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// No ':' in the name: it is not allowed in Windows file names.
	name := fmt.Sprintf("crash-%s-%d.log", now.UTC().Format("20060102-150405.000000000"), os.Getpid())
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(report)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// crasher reports the first crash and exits; a crash in another goroutine
// meanwhile (several workers hitting one bug) waits for that exit instead
// of interleaving its report with the first.
type crasher struct {
	once   sync.Once
	stderr io.Writer
	exit   func(code int)
	wait   func() // blocks until the process exits
}

// crashes is the process's crasher: every panic and fatal error goes
// through it.
var crashes = &crasher{
	stderr: os.Stderr,
	exit:   os.Exit,
	wait:   func() { select {} },
}

// crash reports value and stack (what says where it happened) and exits
// with command.ExitError; only the first call reports.
func (c *crasher) crash(what string, value any, stack []byte) {
	first := false
	c.once.Do(func() {
		first = true
		reportCrash(c.stderr, what, value, stack)
		c.exit(command.ExitError)
	})
	if !first {
		c.wait()
	}
}

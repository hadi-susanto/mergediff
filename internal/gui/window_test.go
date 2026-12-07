package gui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hadi-susanto/mergediff/internal/command"
	"github.com/hadi-susanto/mergediff/internal/config"
	"github.com/hadi-susanto/mergediff/internal/session"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestWindowExitCodes: the window passes what Quit set to the session,
// which decides (session.Session.ExitCode).
func TestWindowExitCodes(t *testing.T) {
	f := diffSession()
	if c := newWindowState(f).code(); c != command.ExitOK || f.gotCode != 0 || f.gotQuit {
		t.Errorf("closed without Quit: code %d, session asked with (%d, %v); want 0, (0, false)", c, f.gotCode, f.gotQuit)
	}
	for in, want := range map[int]int{0: 0, 1: 1, 2: 2, 5: 2, -1: 2} {
		f := diffSession()
		win := newWindowState(f)
		quits := 0
		win.quit = func() { quits++ }
		win.Quit(in)
		if win.code() != want || quits != 1 || !f.gotQuit {
			t.Errorf("Quit(%d): code %d quits %d quit seen %v, want code %d, one quit, seen", in, win.code(), quits, f.gotQuit, want)
		}
	}
}

// TestQuitKeepsFirstCode: a second Quit (Cancel pressed after a Save that
// is closing the window) does not change the exit code Git sees.
func TestQuitKeepsFirstCode(t *testing.T) {
	win := newWindowState(diffSession())
	quits := 0
	win.quit = func() { quits++ }
	win.Quit(command.ExitOK)
	win.Quit(command.ExitCancel)
	if win.code() != command.ExitOK || quits != 2 {
		t.Errorf("Quit(0), Quit(1): code %d, quits %d; want 0, 2", win.code(), quits)
	}
}

func TestCharDiffs(t *testing.T) {
	w := newWindows()
	got := w.CharDiffs([]TextPair{{Left: "same", Right: "same"}, {Left: "a", Right: "b"}})
	if len(got) != 2 {
		t.Fatalf("CharDiffs = %v, want one result per pair", got)
	}
	if got[0] == nil || len(got[0]) != 0 {
		t.Errorf("equal texts = %#v, want empty non-nil (JSON [], not null)", got[0])
	}
	if len(got[1]) != 2 {
		t.Errorf("a → b = %v, want a deletion and an insertion", got[1])
	}
	if got := w.CharDiffs(nil); got == nil || len(got) != 0 {
		t.Errorf("no pairs = %#v, want empty non-nil", got)
	}
}

func TestCloseGuard(t *testing.T) {
	win := newWindowState(diffSession())
	t0 := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)

	if win.interceptClose(t0) {
		t.Fatal("without the guard the window must close")
	}

	win.GuardClose(true)
	if !win.interceptClose(t0) {
		t.Fatal("guarded: the first close must be intercepted")
	}
	// The frontend has not acknowledged yet: a quick second click is still
	// intercepted (the confirmation may be on its way)...
	if !win.interceptClose(t0.Add(closeAckTimeout - time.Millisecond)) {
		t.Fatal("unacknowledged, within the timeout: still intercepted")
	}
	// ...but after the timeout the window closes, so it can never get stuck.
	if win.interceptClose(t0.Add(closeAckTimeout)) {
		t.Fatal("unacknowledged after the timeout: must close")
	}

	// Acknowledged requests keep the guard working indefinitely.
	win.GuardClose(true)
	for i := 0; i < 3; i++ {
		now := t0.Add(time.Duration(i) * time.Minute)
		if !win.interceptClose(now) {
			t.Fatalf("request %d: acknowledged guard must intercept", i)
		}
		win.CloseRequestSeen()
	}

	// Quit turns the guard off.
	win.quit = func() {}
	win.Quit(command.ExitCancel)
	if win.interceptClose(t0) {
		t.Fatal("after Quit the window must close")
	}
}

func TestWindowSettings(t *testing.T) {
	win := newWindowState(diffSession())
	if got := win.settingValues(); got[config.KeyTheme] != config.ThemeSystem || got[config.KeyWindowState] != config.WindowNormal {
		t.Errorf("defaults: %v", got)
	}
	win.settings = map[string]string{config.KeyTheme: config.ThemeDark}
	if got := win.settingValues(); got[config.KeyTheme] != config.ThemeDark {
		t.Errorf("set: %v", got)
	}
}

func TestCompare(t *testing.T) {
	win := newWindowState(session.NewScratch())
	chunks, err := newWindows().Compare("a\n", "b\n")
	if err != nil || len(chunks) != 1 || chunks[0].Kind != "remote" {
		t.Fatalf("Compare = %+v, %v", chunks, err)
	}
	if c := win.code(); c != command.ExitOK {
		t.Errorf("scratch default exit code %d, want 0", c)
	}
}

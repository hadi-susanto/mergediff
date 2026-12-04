#!/usr/bin/env bash
# Directory diff: the list window, opening files in their own windows by
# double-click and Enter, refusing files that cannot be opened, and closing
# the list (which asks first while files it opened are open, then closes
# them) with exit 0.
set -u
source "$(dirname "$0")/lib.sh"
SAMPLES=$ROOT/testdata/dev/dirdiff
LIST="mergediff — Compare directories"

# window_appears TITLE: true once a window titled TITLE exists (5 s at most).
window_appears() {
  for _ in $(seq 1 25); do
    wmctrl -l | grep -qF "$1" && return 0
    sleep 0.2
  done
  return 1
}

# eventually_gone TITLE: true once no window is titled TITLE (5 s at most).
eventually_gone() {
  for _ in $(seq 1 25); do
    wmctrl -l 2>/dev/null | grep -qF "$1" || return 0
    sleep 0.2
  done
  return 1
}

# app_processes: number of processes under the app (mergediff and the
# WebKit processes it starts, sandbox included).
app_processes() {
  ps -eo pid=,ppid= | awk -v root="$APP_PID" '
    { parent[$1] = $2 }
    END {
      for (p in parent) {
        for (q = p; q in parent && q != root; q = parent[q]) {}
        if (q == root) n++
      }
      print n + 0
    }'
}

# settles_at N / settles_above N: within 5 s, app_processes is N / more than N.
settles_at() {
  for _ in $(seq 1 25); do
    [ "$(app_processes)" -eq "$1" ] && return 0
    sleep 0.2
  done
  echo "    processes: $(app_processes), expected $1" >&2
  return 1
}
settles_above() {
  for _ in $(seq 1 25); do
    [ "$(app_processes)" -gt "$1" ] && return 0
    sleep 0.2
  done
  echo "    processes: $(app_processes), expected more than $1" >&2
  return 1
}

# Row i of the list (0-based) is at y = 108 + 32 i + 16 in the window:
# path bar, filter bar and column header above it.
row_y() { echo $((108 + 32 * $1 + 16)); }

section "directory window"
start_app "$SAMPLES/left" "$SAMPLES/right"
ui wait find "All changes 12"
check "list loaded (12 changes)" true
focus "$LIST"

# Rows, sorted by path: 0 docs/latin1.txt (not UTF-8), 1 docs/notes.txt, ...
# The first click right after raising the window is sometimes not
# delivered to the page yet; give it a moment.
BEFORE=$(app_processes)
ui sleep 0.5 dblclickin "$LIST" 300 "$(row_y 1)"
check "double-click opens the file in its own window" window_appears "mergediff — docs/notes.txt"
check "its web view runs in processes of its own" settles_above "$BEFORE"

# Closing a file's window ends its WebKit processes (Wails keeps a closed
# window alive: see internal/gui/release_linux.go). Opened and closed twice:
# the count is back where it started each time.
wmctrl -c "mergediff — docs/notes.txt"
check "closing the file's window closes it" eventually_gone "mergediff — docs/notes.txt"
check "and ends its processes" settles_at "$BEFORE"
focus "$LIST"
ui sleep 0.5 dblclickin "$LIST" 300 "$(row_y 1)"
window_appears "mergediff — docs/notes.txt"
check "opening it again starts processes for it" settles_above "$BEFORE"
wmctrl -c "mergediff — docs/notes.txt"
eventually_gone "mergediff — docs/notes.txt"
check "closing it again ends them again" settles_at "$BEFORE"

focus "$LIST"
ui dblclickin "$LIST" 300 "$(row_y 0)"
check "a file that cannot be opened says why" ui find "docs/latin1.txt cannot be opened: not valid UTF-8"
check "and opens no window" test "$(wmctrl -l | grep -cF 'mergediff — docs/latin1.txt')" -eq 0

focus "$LIST"
ui key End key Return
check "End + Enter opens the last file" window_appears "mergediff — src/test/java/com/example/shop/checkout/legacy/LegacyCartCalculatorTest.java"

focus "$LIST"
ui key Escape
check "closing the list with a file's window open asks first" ui find "LegacyCartCalculatorTest.java is still open in another window"
ui click "Keep open"
check "Keep open keeps both windows" test "$(app_windows)" -eq 2
focus "$LIST"
ui key Escape
check "Esc asks again" eventually has "Keep open"
# The dialog focuses Keep open; Tab moves to Close (the file's own window
# has a "Close" button too, so ui click "Close" would be ambiguous).
ui key Tab key Return
finish_app
check "Close closes the list: exit 0" test $RC -eq 0
check "the files' windows closed with it" test "$(app_windows)" -eq 0

section "git difftool -d"
# A repository with one modified, one added (staged) and one deleted file.
# Git copies the changed files of both sides into two temporary
# directories (the working-tree side as symlinks) and runs the difftool
# once with them as $LOCAL and $REMOTE.
REPO=$WORK/repo
GIT="git -C $REPO -c user.name=e2e -c user.email=e2e@example.invalid -c commit.gpgsign=false"
git init -q "$REPO"
printf 'one\ntwo\nthree\n' >"$REPO/a.txt"
printf 'keep\n' >"$REPO/c.txt"
printf 'same\n' >"$REPO/same.txt"
$GIT add . && $GIT commit -q -m base
printf 'one\n2\nthree\nfour\n' >"$REPO/a.txt"
printf 'new\n' >"$REPO/b.txt"
$GIT add b.txt
rm "$REPO/c.txt"
timeout "$APP_TIMEOUT" $GIT -c difftool.mergediff.cmd="\"$BIN\" \"\$LOCAL\" \"\$REMOTE\"" \
  difftool -d --tool=mergediff HEAD >"$WORK/difftool.log" 2>&1 &
APP_PID=$!
ui wait find "All changes 3"
check "git difftool -d opens the list (3 changes)" ui find "Modified 1" find "Added 1" find "Deleted 1"
focus "$LIST"
ui key End key Return
check "opening a file from it works" window_appears "mergediff — c.txt"
focus "$LIST"
ui key Escape
check "closing the list asks about the open window" eventually has "Keep open"
# The dialog focuses Keep open; Tab moves to Close (the file's own window
# has a "Close" button too, so ui click "Close" would be ambiguous).
ui key Tab key Return
finish_app
check "closing the list: git difftool exits 0" test $RC -eq 0
check "no window left" test "$(app_windows)" -eq 0
summary

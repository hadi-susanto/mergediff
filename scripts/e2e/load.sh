#!/usr/bin/env bash
# Load per pane: the GTK file dialog (driven by typing the path and Enter)
# switches a file pane to another file, which Save then writes in its own
# line endings; a refused file shows an error and leaves the pane; unsaved
# edits are asked about first; scratch takes the file's text as one undo
# step and the language follows the file.
set -u
source "$(dirname "$0")/lib.sh"

# nth_state NAME N: "enabled" / "disabled" of the N-th (0-based) button NAME.
nth_state() { ui dump | grep -F "'$1'" | sed -n "$(($2 + 1))p" | sed 's/.*(\(.*\))/\1/'; }
bytes() { python3 -c 'import sys; print(repr(open(sys.argv[1], "rb").read())[2:-1])' "$1"; }
window_appears() {
  for _ in $(seq 1 25); do
    wmctrl -l | grep -qF "$1" && return 0
    sleep 0.2
  done
  return 1
}
window_gone() {
  for _ in $(seq 1 25); do
    wmctrl -l | grep -qF "$1" || return 0
    sleep 0.2
  done
  return 1
}
# modal: a dialog is open (it hides the panes' buttons from AT-SPI).
modal() { ! has Load; }
# choose SIDE PATH: in the open "Open SIDE file" dialog, type PATH and Enter.
choose() {
  window_appears "Open $1 file" || return 1
  focus "Open $1 file"
  ui type "$2" key Return
  window_gone "Open $1 file"
}

mkdir -p "$WORK/other"
printf 'one\ntwo\n' >"$WORK/a.txt"
printf 'one\n2\n' >"$WORK/b.txt"
printf 'one\r\nthree\r\n' >"$WORK/other/c.txt" # CRLF
printf 'bin\0ary' >"$WORK/other/bin.dat"
printf 'package main\n' >"$WORK/other/x.go"
TITLE="a.txt ↔ b.txt · Diff — mergediff"

section "file diff: load another file into a pane"
start_app "$WORK/a.txt" "$WORK/b.txt"
ui wait sleep 1
focus "$TITLE"
read -r X Y W H <<<"$(geometry "$TITLE")"
check "a Load per pane" test "$(ui dump | grep -cF "'Load'")" -eq 2
ui click "Load#1"
check "the right pane's dialog opens and takes the path" choose right "$WORK/other/c.txt"
check "the window title follows" window_appears "a.txt ↔ c.txt · Diff — mergediff"
focus "a.txt ↔ c.txt · Diff — mergediff"
check "the status bar says so" ui find "Loaded c.txt"
check "the texts are compared again" ui find "1 change · 1 modified"
check "the pane is not modified" eventually test "$(nth_state Save 1)" = disabled
ui key ctrl+z
check "undo cannot bring the old file back" eventually test "$(nth_state Save 1)" = disabled
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) key ctrl+a type "one" key Return type "loaded" key ctrl+s
check "Save writes the loaded file" ui find "Saved c.txt"
check "in its own line endings" test "$(bytes "$WORK/other/c.txt")" = 'one\r\nloaded'
check "the old file is untouched" test "$(bytes "$WORK/b.txt")" = 'one\n2\n'

section "a refused file"
ui click "Load#0"
check "a binary file is refused" choose left "$WORK/other/bin.dat"
check "in a dialog" eventually modal
check "saying why" ui find "file looks binary"
ui key Escape
check "the pane keeps its file" ui find "a.txt ↔ c.txt"

section "unsaved edits are asked about first"
ui clickat $((X + W / 4)) $((Y + H / 2)) type "x"
ui click "Load#0"
check "Load asks" eventually has Discard
ui click Cancel
check "Cancel opens no dialog" window_gone "Open left file"
check "and keeps the edit" eventually test "$(nth_state Save 0)" = enabled
ui click "Load#0"
ui click Discard
check "Discard opens the dialog" window_appears "Open left file"
focus "Open left file"
ui key Escape
check "cancelling the dialog" window_gone "Open left file"
focus "a.txt ↔ c.txt · Diff — mergediff"
check "loads nothing" test "$(bytes "$WORK/a.txt")" = 'one\ntwo\n'
ui click Close
ui click Discard
finish_app
check "closed (exit 0)" test $RC -eq 0

section "scratch: load text"
start_app
ui wait sleep 1
focus "Scratch — mergediff"
ui click "Load#0"
check "the dialog opens" choose left "$WORK/other/x.go"
focus "Scratch — mergediff"
check "the text is compared" ui find "1 change"
check "the language follows the file" eventually has Go
read -r SX SY SW SH <<<"$(geometry "Scratch — mergediff")"
ui clickat $((SX + SW / 4)) $((SY + SH / 2)) key ctrl+z
check "one undo step brings the empty pane back" ui find "No differences"
ui click Close
finish_app
check "Close exits 0" test $RC -eq 0
summary

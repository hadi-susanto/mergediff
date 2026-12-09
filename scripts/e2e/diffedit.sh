#!/usr/bin/env bash
# Editing and saving in a diff of files: panes are editable, each pane has
# its own Save (Ctrl+S saves the focused one) writing that file's own line
# endings; undoing back to the saved text needs no Save; closing with
# unsaved edits asks Save / Discard / Cancel; a file changed on disk asks
# to overwrite; and a file opened from git difftool -d saves into the
# working tree and refreshes its row; closing the list asks first while
# such a window has unsaved edits.
set -u
source "$(dirname "$0")/lib.sh"

# nth_state NAME N: "enabled" / "disabled" of the N-th (0-based) button NAME.
nth_state() { ui dump | grep -F "'$1'" | sed -n "$(($2 + 1))p" | sed 's/.*(\(.*\))/\1/'; }
# bytes FILE: the file's bytes, with CR shown as \r.
bytes() { python3 -c 'import sys; print(repr(open(sys.argv[1], "rb").read())[2:-1])' "$1"; }
window_appears() {
  for _ in $(seq 1 25); do
    wmctrl -l | grep -qF "$1" && return 0
    sleep 0.2
  done
  return 1
}

printf 'one\ntwo\n' >"$WORK/a.txt"
printf 'one\r\ntwo' >"$WORK/b.txt" # CRLF, no trailing newline
TITLE="a.txt ↔ b.txt · Diff — mergediff"

section "diff of files: edit and save"
start_app "$WORK/a.txt" "$WORK/b.txt"
ui wait sleep 1
focus "$TITLE"
read -r X Y W H <<<"$(geometry "$TITLE")"
check "a Save per pane" test "$(ui dump | grep -cF "'Save'")" -eq 2
check "Save disabled before editing" test "$(nth_state Save 1)" = disabled
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) key ctrl+a type "one" key Return type "TWO"
check "editing enables the pane's Save" eventually test "$(nth_state Save 1)" = enabled
check "not the other pane's" test "$(nth_state Save 0)" = disabled
check "typing compares again" ui find "1 change · 1 modified"
ui key ctrl+s
check "Ctrl+S saves the focused pane" ui find "Saved b.txt"
check "in its own line endings, no trailing newline added" test "$(bytes "$WORK/b.txt")" = 'one\r\nTWO'
check "the other file is untouched" test "$(bytes "$WORK/a.txt")" = 'one\ntwo\n'
check "Save disabled again" eventually test "$(nth_state Save 1)" = disabled

ui type "!"
check "an edit enables Save" eventually test "$(nth_state Save 1)" = enabled
ui key ctrl+z
check "undoing back to the saved text disables it" eventually test "$(nth_state Save 1)" = disabled
ui key Escape
finish_app
check "closing with nothing unsaved asks nothing (exit 0)" test $RC -eq 0

section "closing with unsaved edits"
start_app "$WORK/a.txt" "$WORK/b.txt"
ui wait sleep 1
focus "$TITLE"
ui clickat $((X + W / 4)) $((Y + H / 2)) key ctrl+a type "left edit" key Return
ui key Escape
check "Esc asks" has "Discard"
ui click Cancel
check "Cancel keeps the window" kill -0 "$APP_PID"
ui key Escape
ui click Discard
finish_app
check "Discard closes (exit 0)" test $RC -eq 0
check "and writes nothing" test "$(bytes "$WORK/a.txt")" = 'one\ntwo\n'

start_app "$WORK/a.txt" "$WORK/b.txt"
ui wait sleep 1
focus "$TITLE"
ui clickat $((X + W / 4)) $((Y + H / 2)) key ctrl+a type "saved on close" key Return
ui click Close
check "the Close button asks too" has "Discard"
ui click Save # the dialog is modal: the panes' buttons are not exposed
finish_app
check "Save closes after saving (exit 0)" test $RC -eq 0
check "the file has the edit" test "$(bytes "$WORK/a.txt")" = 'saved on close\n'

section "file changed on disk"
start_app "$WORK/a.txt" "$WORK/b.txt"
ui wait sleep 1
focus "$TITLE"
ui clickat $((X + W / 4)) $((Y + H / 2)) key ctrl+a type "mine" key Return
printf 'theirs\n' >"$WORK/a.txt"
ui key ctrl+s
check "Save asks before overwriting" has "Overwrite"
ui click Cancel
check "Cancel leaves the file" test "$(bytes "$WORK/a.txt")" = 'theirs\n'
ui key ctrl+s
ui click Overwrite
check "Overwrite writes it" test "$(bytes "$WORK/a.txt")" = 'mine\n'
ui key Escape
finish_app
check "closed (exit 0)" test $RC -eq 0

section "git difftool -d: save into the working tree"
REPO=$WORK/repo
GIT="git -C $REPO -c user.name=e2e -c user.email=e2e@example.invalid -c commit.gpgsign=false"
git init -q "$REPO"
printf 'one\ntwo\nthree\n' >"$REPO/a.txt"
printf 'keep\n' >"$REPO/c.txt"
$GIT add . && $GIT commit -q -m base
printf 'one\n2\nthree\n' >"$REPO/a.txt"
rm "$REPO/c.txt"
timeout "$APP_TIMEOUT" $GIT -c difftool.mergediff.cmd="\"$BIN\" \"\$LOCAL\" \"\$REMOTE\"" \
  difftool -d --tool=mergediff HEAD >"$WORK/difftool.log" 2>&1 &
APP_PID=$!
LIST="left ↔ right · Folders — mergediff"
ui wait find "All changes 2"
focus "$LIST"
ui key Home key Return
check "a.txt opens" window_appears "a.txt · Diff — mergediff"
focus "a.txt · Diff — mergediff"
read -r CX CY CW CH <<<"$(geometry "a.txt · Diff — mergediff")"
ui clickat $((CX + CW * 3 / 4)) $((CY + CH / 2)) key ctrl+a type "only" key Return
focus "$LIST"
ui key Escape
check "closing the list asks about the unsaved file" eventually has "Keep open"
ui click "Keep open"
check "Keep open keeps the file's window" kill -0 "$APP_PID"
focus "a.txt · Diff — mergediff"
ui clickat $((CX + CW * 3 / 4)) $((CY + CH / 2)) key ctrl+s
check "saved" ui find "Saved a.txt"
check "into the working tree" test "$(bytes "$REPO/a.txt")" = 'only\n'
check "the list's row follows (+1 −3)" ui find "−3"
ui key Escape
focus "$LIST"
ui key Escape
finish_app
check "git difftool exits 0" test $RC -eq 0
check "the working tree keeps the saved file" test "$(bytes "$REPO/a.txt")" = 'only\n'
summary

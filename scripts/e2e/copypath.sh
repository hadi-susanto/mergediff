#!/usr/bin/env bash
# Copy path: the control after a pane's title (⧉ copies the file name, ▾
# opens the menu of every form), its shortcuts (Ctrl+Shift+C, the menu with
# Ctrl+Alt+Shift+C), the menu's keys, Load switching the file, a merge's
# result-only control and git difftool -d's entry paths. The clipboard is
# checked by pasting into an editable pane and saving it.
set -u
source "$(dirname "$0")/lib.sh"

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
# copied TEXT: the "Copied" notice shows TEXT.
copied() { ui find "Copied: $1"; }
# controls: number of copy controls (⧉ buttons) in the window.
controls() { ui dump | grep -cF "'Copy file name'"; }

WORK=$(realpath "$WORK") # paths are copied with symlinks resolved
REPO=$WORK/repo
GIT="git -C $REPO -c user.name=e2e -c user.email=e2e@example.invalid -c commit.gpgsign=false"
git init -q "$REPO"
mkdir -p "$REPO/src/path-a" "$REPO/src/path-b"
A=$REPO/src/path-a/file-a.txt
B=$REPO/src/path-b/other-file.txt
printf 'a\n' >"$A"
printf 'b\n' >"$B"
printf 'outside\n' >"$WORK/outside.txt"
TITLE="file-a.txt ↔ other-file.txt · Diff — mergediff"

section "diff: the control, the menu and the clipboard"
start_app "$A" "$B"
ui wait sleep 1
focus "$TITLE"
read -r X Y W H <<<"$(geometry "$TITLE")"
check "a copy control per pane" test "$(controls)" -eq 2
ui click "Copy file name#0"
check "⧉ copies the file name" copied "file-a.txt"
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) key ctrl+a key ctrl+v key ctrl+s
check "the clipboard has it (pasted and saved)" eventually test "$(bytes "$B")" = 'file-a.txt'

ui click "Copy path#0"
check "the menu shows the common-folder path" ui find "path-a/file-a.txt"
check "and the repository path, without the repository's folder" ui find "src/path-a/file-a.txt"
check "and the full path's row" ui find "Full path"
ui key Escape
check "Esc closes the menu, not the window" kill -0 "$APP_PID"
ui click "Copy path#0" key 4
check "a digit copies that row (the full path)" copied "$A"
ui click "Copy path#0" key Down key Return
check "↓ Enter copies the next row (common folder)" copied "path-a/file-a.txt"

ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) key ctrl+shift+c
check "Ctrl+Shift+C copies the focused pane's file name" copied "other-file.txt"
ui key ctrl+alt+shift+c key Down key Down key Return
check "Ctrl+Alt+Shift+C opens its menu (↓↓ Enter: the repository path)" copied "src/path-b/other-file.txt"

section "diff: Load switches the copied file"
ui click "Load#0"
window_appears "Open left file" && focus "Open left file" && ui type "$WORK/outside.txt" key Return
window_gone "Open left file"
focus "outside.txt ↔ other-file.txt · Diff — mergediff"
ui click "Copy file name#0"
check "the name follows the loaded file" copied "outside.txt"
ui click "Copy path#0"
check "outside the repository the repository row says why" ui find "not in a Git repository"
ui key Escape
check "Esc closed only the menu" kill -0 "$APP_PID"
ui click "Copy path#1" key 2
check "the other pane's common folder is computed from the new pair" copied "repo/src/path-b/other-file.txt"
ui key Escape
finish_app
check "closes with exit 0" test $RC -eq 0

section "merge: the result only"
printf 'x\n' >"$WORK/base.txt"
printf 'y\n' >"$WORK/local.txt"
printf 'z\n' >"$WORK/remote.txt"
start_app "$WORK/base.txt" "$WORK/local.txt" "$WORK/remote.txt" -o "$REPO/src/merged.txt"
ui wait sleep 1
focus "merged.txt · Merge — mergediff"
check "one copy control" test "$(controls)" -eq 1
ui key ctrl+alt+shift+c key 2
check "its menu has no common-folder row (2nd row: the repository path)" copied "src/merged.txt"
ui key ctrl+shift+c
check "Ctrl+Shift+C copies the result's name" copied "merged.txt"
ui click Cancel
finish_app
check "cancel exits 1" test $RC -eq 1

section "git difftool -d: entry paths and the working tree"
$GIT add . && $GIT commit -q -m base
printf 'a changed\n' >"$A"
timeout "$APP_TIMEOUT" $GIT -c difftool.mergediff.cmd="\"$BIN\" \"\$LOCAL\" \"\$REMOTE\"" \
  difftool -d --tool=mergediff HEAD >"$WORK/difftool.log" 2>&1 &
APP_PID=$!
ui wait find "All changes 1"
LIST="left ↔ right · Folders — mergediff"
focus "$LIST"
ui key Home key Return
CHILD="src/path-a/file-a.txt · Diff — mergediff"
window_appears "$CHILD"
focus "$CHILD"
# The list's selected row has a copy control too (same process, listed
# first): the child's left pane is #1, its right pane #2.
ui click "Copy path#2" key 2
check "common folder is the entry path (not left/… or right/…)" copied "src/path-a/file-a.txt"
ui click "Copy path#2" key 4
check "the working-tree side's full path is the real file" copied "$A"
ui click "Copy path#1" key 4
check "the left side is Git's temporary copy" ui find "Copied: /"
ui click "Copy path#1"
check "which is not in a repository" ui find "not in a Git repository"
# Esc closes the menu, then the file's window (else closing the list asks).
ui key Escape sleep 0.3 key Escape
eventually bash -c "! wmctrl -l | grep -qF '$CHILD'"
focus "$LIST"
ui key Escape
finish_app
check "closing the list: git difftool exits 0" test $RC -eq 0

summary

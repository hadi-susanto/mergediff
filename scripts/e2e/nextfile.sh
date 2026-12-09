#!/usr/bin/env bash
# Next / previous file: in a file window opened from a list (directory
# diff, Conflicts window), F7 at the last change shows a notice naming the
# list's next file and a second F7 while it is shown loads that file into
# the same window (Shift+F7 backwards, landing on the last change). The
# order is the list's as shown (filter, folded groups); files open in
# other windows are skipped; unsaved edits are asked about first.
set -u
# The directory section drives one app run through many steps (notices
# wait 3 s each): more than lib.sh's default minute.
APP_TIMEOUT=${APP_TIMEOUT:-240}
source "$(dirname "$0")/lib.sh"

bytes() { python3 -c 'import sys; print(repr(open(sys.argv[1], "rb").read())[2:-1])' "$1"; }
window_appears() {
  for _ in $(seq 1 25); do
    wmctrl -l | grep -qF "$1" && return 0
    sleep 0.2
  done
  return 1
}
# titles: every window's title, one per line.
titles() { wmctrl -l | awk '{ t = $0; for (i = 0; i < 3; i++) sub(/^[^ ]+ +/, "", t); print t }'; }
# titled TITLE: a window titled exactly TITLE exists (within 5 s).
titled() {
  for _ in $(seq 1 25); do
    titles | grep -qxF "$1" && return 0
    sleep 0.2
  done
  return 1
}
# no_notice: no "again to go to" notice appears.
no_notice() { sleep 1; ! ui texts | grep -qF "again to go"; }
notice() { ui find "$1"; }

LIST="left ↔ right · Folders — mergediff"
L=$WORK/left
R=$WORK/right
mkdir -p "$L/z" "$R/z"
for f in a b c z/d; do
  printf 'one\ntwo %s\nthree\nfour\nfive\n' "$f" >"$L/$f.txt"
  printf 'one\nTWO %s\nthree\nfour\nfive\n' "$f" >"$R/$f.txt"
done
A=$R/a.txt

section "directory diff: F7 twice moves to the next file"
start_app "$L" "$R"
ui wait find "All changes 4"
focus "$LIST"
ui key Home key Return
window_appears "a.txt · Diff — mergediff"
focus "a.txt · Diff — mergediff"
ui sleep 1 key F7
check "F7 at the last change names the next file" notice "Press F7 again to go to the next file: b.txt"
ui key F7
check "a second F7 loads it into the same window" titled "b.txt · Diff — mergediff"
check "no new window: still one file window" test "$(app_windows)" -eq 2
focus "b.txt · Diff — mergediff"
ui sleep 1 key shift+F7
check "Shift+F7 at the first change names the previous file" notice "Press Shift+F7 again to go to the previous file: a.txt"
ui key shift+F7
check "and goes back" titled "a.txt · Diff — mergediff"
focus "a.txt · Diff — mergediff"
ui sleep 1 type "X" key ctrl+s
check "landing on the last change (typed there, saved)" eventually test "$(bytes "$A")" = 'one\nXTWO a\nthree\nfour\nfive\n'
printf 'one\nTWO a\nthree\nfour\nfive\n' >"$A"

ui key F7 sleep 4 key F7
check "after the notice closed, F7 shows it again instead of switching" bash -c "sleep 1; wmctrl -l | grep -qF 'a.txt · Diff — mergediff'"
ui sleep 3.5 key F7 key Down key F7
check "a key in between cancels the switch" bash -c "sleep 1; wmctrl -l | grep -qF 'a.txt · Diff — mergediff'"

section "directory diff: unsaved edits, files open elsewhere"
focus "a.txt · Diff — mergediff"
ui sleep 3.5 type "Y" key F7 sleep 0.3 key F7
check "unsaved edits ask first" ui find "Save changes to a.txt?"
ui click "Cancel"
check "Cancel stays" titled "a.txt · Diff — mergediff"
ui key F7 sleep 0.3 key F7 sleep 0.5 click "Discard"
check "Discard switches" titled "b.txt · Diff — mergediff"
check "and leaves the file as it was" test "$(bytes "$A")" = 'one\nTWO a\nthree\nfour\nfive\n'
focus "$LIST"
ui key Home key Return
window_appears "a.txt · Diff — mergediff"
focus "b.txt · Diff — mergediff"
ui sleep 1 key shift+F7
check "a file open in another window is skipped (none before b)" notice "No previous file in the list"
ui sleep 3.5 key F7
check "the next one is named as usual" notice "next file: c.txt"
ui sleep 3.5

section "directory diff: the list's order"
focus "$LIST"
ui key ctrl+f type "b.txt" key Escape
ui key ctrl+f type "c.txt"
sleep 0.5
focus "b.txt · Diff — mergediff"
ui sleep 0.5 key F7
check "a filtered-out list: no next file" notice "No next file in the list"
focus "$LIST"
ui key Escape
focus "b.txt · Diff — mergediff"
ui sleep 3.5 key F7
check "filter cleared: the next file again" notice "next file: c.txt"
ui sleep 3.5
focus "$LIST"
# Grouped: (root) a b c, then z/ d. End selects d, ← its header, ← folds
# it. The checkbox keeps the focus: back to the list through the filter (↓).
ui click "Group by directory" key ctrl+f key Down key End key Left key Left
sleep 0.5
focus "b.txt · Diff — mergediff"
ui sleep 1 key F7 sleep 0.5 key F7
check "c (root) is next" titled "c.txt · Diff — mergediff"
focus "c.txt · Diff — mergediff"
ui sleep 1 key F7
check "a folded group's file is skipped: none after c" notice "No next file in the list"
focus "$LIST"
ui key Escape
check "closing the list asks about the open windows (a.txt, c.txt)" ui find "2 files are still open in other windows"
# The list's buttons come first, so this is the dialog's Close, not the
# file window's.
ui click "Close"
finish_app
check "closing the list: exit 0" test $RC -eq 0

section "Conflicts window: merge windows move between conflicts"
REPO=$WORK/repo
GIT="git -C $REPO -c user.name=e2e -c user.email=e2e@example.invalid -c commit.gpgsign=false"
git init -q -b main "$REPO"
for f in x y z; do printf 'base %s\n' "$f" >"$REPO/$f.txt"; done
$GIT add . && $GIT commit -q -m base
$GIT checkout -q -b other
for f in x y z; do printf 'theirs %s\n' "$f" >"$REPO/$f.txt"; done
$GIT commit -q -am theirs
$GIT checkout -q main
for f in x y z; do printf 'ours %s\n' "$f" >"$REPO/$f.txt"; done
$GIT commit -q -am ours
$GIT merge -q other >/dev/null 2>&1
RLIST="· Conflicts — mergediff"
(cd "$REPO" && exec timeout "$APP_TIMEOUT" "$BIN" resolve) >"$WORK/app.log" 2>&1 &
APP_PID=$!
ui wait find "3 of 3 files unresolved"
focus "$RLIST"
ui key Home key Return
window_appears "x.txt · Merge — mergediff"
focus "x.txt · Merge — mergediff"
ui sleep 1 key F7
check "F7 past the conflict names the next one" notice "next file: y.txt"
ui key F7
check "the merge window moves to it" titled "y.txt · Merge — mergediff"
focus "y.txt · Merge — mergediff"
ui sleep 1 key F7 sleep 0.3 key F7
check "and on to the last one" titled "z.txt · Merge — mergediff"
focus "z.txt · Merge — mergediff"
ui sleep 1 key F7
check "none after the last" notice "No next file in the list"
ui sleep 3.5 click Cancel
focus "$RLIST"
ui key Escape
finish_app
check "closing with conflicts left exits 1" test $RC -eq 1

section "no list: no notice"
start_app "$L/a.txt" "$R/a.txt"
focus "a.txt · Diff — mergediff"
ui sleep 1 key F7
check "a plain diff shows no notice at the last change" no_notice
ui key Escape
finish_app

summary

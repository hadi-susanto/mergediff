#!/usr/bin/env bash
# Show window (mergediff show): exit codes, the commit's header and file
# list, a file opening in a read-only window, F7 twice moving to the next
# file (a blocked file is skipped), the parent picker of a merge, a path
# limit, an empty commit, and closing the list (which asks first while a
# file window is open).
set -u
# One app run drives many steps; notices wait 3 s each.
APP_TIMEOUT=${APP_TIMEOUT:-180}
source "$(dirname "$0")/lib.sh"

window_appears() {
  for _ in $(seq 1 25); do
    wmctrl -l | grep -qF "$1" && return 0
    sleep 0.2
  done
  return 1
}
# titles: every window's title, one per line.
titles() { wmctrl -l | awk '{ t = $0; for (i = 0; i < 3; i++) sub(/^[^ ]+ +/, "", t); print t }'; }
titled() {
  for _ in $(seq 1 25); do
    titles | grep -qxF "$1" && return 0
    sleep 0.2
  done
  return 1
}
lacks() { ! has "$1"; }

# cli ARGS...: run mergediff without waiting for a window; sets RC and
# writes $WORK/out and $WORK/err.
cli() {
  timeout 20 "$BIN" "$@" >"$WORK/out" 2>"$WORK/err"
  RC=$?
}
err_has() { grep -qF -- "$1" "$WORK/err"; }

REPO=$WORK/shop
"$ROOT/scripts/dev/history-repo.sh" "$REPO" >/dev/null 2>&1
git -C "$REPO" log -1 >/dev/null || exit 2
short() { git -C "$REPO" rev-parse "$1^{commit}" | cut -c1-7; }
V1=$(short v1)
BASE=$(short v1~1)
MERGE=$(short HEAD~1)
FEAT=$(short feature)
HEAD_C=$(short HEAD)
mkdir "$WORK/plain"

section "exit codes"
cd "$WORK/plain" || exit 1
cli show
check "outside a Git working tree: exit 2" test $RC -eq 2
check "outside a Git working tree: says so" err_has "not inside a Git working tree"
cd "$REPO" || exit 1
cli show no-such-revision
check "unknown revision: exit 2" test $RC -eq 2
check "unknown revision: names it" err_has "no-such-revision: unknown revision"
cli show -- ../elsewhere
check "a path outside the repository: exit 2" test $RC -eq 2
check "a path outside the repository: says so" err_has "outside the repository"
cli show "HEAD^{tree}"
check "a tree is not a commit: exit 2" test $RC -eq 2

section "a commit: header, files, chips"
LIST="$V1 · shop · Commit — mergediff"
start_app show v1
ui wait find "All changes 8"
check "the window is titled with the short hash and the repository" titled "$LIST"
check "chips count the statuses" ui find "Modified 2" find "Added 4" find "Deleted 1" find "Renamed 1"
check "the subject, the tag and the author" ui find "Rework the cart" find "v1" find "Rina Setiawan"
check "the message body" ui find "Renames Cart to Checkout"
check "a rename shows its old path" ui find "← src/Cart.java"
check "files without lines are described" ui find "binary" find "symlink" find "submodule" find "mode 100644 → 100755"
check "the status bar totals the lines" ui find "8 files · +7 −3"

section "opening a file"
focus "$LIST"
ui key Home key Return
FILE="README.md @ $V1 · Diff — mergediff"
check "Enter opens the file in its own window" window_appears "$FILE"
focus "$FILE"
check "the panes are the file before and after the commit" ui find "README.md · $BASE" find "README.md · $V1"
check "it is read-only: no Save button" lacks "Save"
check "one window for the list and one for the file" test "$(app_windows)" -eq 2

section "F7 twice moves to the next file"
ui sleep 1 key F7
check "F7 at the last change names the next file (the binary one is skipped)" ui find "again to go to the next file" find "new.txt"
ui key F7
check "a second F7 loads it into the same window" titled "docs/new.txt @ $V1 · Diff — mergediff"
check "no new window" test "$(app_windows)" -eq 2

section "a file that cannot be opened"
focus "$LIST"
ui key Home key Down key Return
check "the status bar says why" ui find "cannot be opened: binary"
check "no window opened for it" test "$(app_windows)" -eq 2

section "closing asks while a file is open"
focus "$LIST"
ui key Escape
check "closing the list asks first" ui find "is still open in another window"
ui click "Close"
finish_app
check "closing the list: exit 0" test $RC -eq 0

section "a merge: the parent picker"
MLIST="$MERGE · shop · Commit — mergediff"
start_app show HEAD~1
ui wait find "Changes against"
check "the merge is marked and both parents are offered" ui find "Merge" find "Parent 1 · " find "Parent 2 · $FEAT feature"
check "the first parent: the file the other side added" ui find "All changes 1" find "feature.txt"
focus "$MLIST"
ui click "Parent 2 · $FEAT feature"
check "the second parent: the file main added" ui wait find "main.txt"
focus "$MLIST"
# Ctrl+F then ↓ moves from the picker to the list.
ui key ctrl+f key Down key Home key Return
check "opening it compares with that parent" window_appears "main.txt @ $MERGE · Diff — mergediff"
focus "$MLIST"
ui key Escape
ui click "Close"
finish_app
check "closing: exit 0" test $RC -eq 0

section "a path limit and an empty commit"
start_app show v1 -- src
ui wait find "All changes 1"
check "limited to src: only the rename" ui find "Renamed 1" find "Checkout.java"
focus "$LIST"
ui key Escape
finish_app
check "closing with no file open: exit 0 without asking" test $RC -eq 0

start_app show
ui wait find "No file changed"
check "an empty commit: the list says so" titled "$HEAD_C · shop · Commit — mergediff"
focus "$HEAD_C · shop · Commit — mergediff"
ui key Escape
finish_app
check "closing: exit 0" test $RC -eq 0

summary

#!/usr/bin/env bash
# Compare window (mergediff compare): exit codes and usage errors (no merge
# base, an unborn HEAD), identical revisions, A against HEAD, the A...B
# window with its names and counts, a file window and next file, a count's
# log window with a Show window of its own (all closed with compare), F5
# after a branch moved, closing.
set -u
APP_TIMEOUT=${APP_TIMEOUT:-180}
source "$(dirname "$0")/lib.sh"

window_appears() {
  for _ in $(seq 1 25); do
    wmctrl -l | grep -qF "$1" && return 0
    sleep 0.2
  done
  return 1
}
titles() { wmctrl -l | awk '{ t = $0; for (i = 0; i < 3; i++) sub(/^[^ ]+ +/, "", t); print t }'; }
titled() {
  for _ in $(seq 1 25); do
    titles | grep -qxF "$1" && return 0
    sleep 0.2
  done
  return 1
}
no_windows() {
  for _ in $(seq 1 25); do
    [ "$(app_windows)" -eq 0 ] && return 0
    sleep 0.2
  done
  return 1
}
cli() {
  timeout 20 "$BIN" "$@" >"$WORK/out" 2>"$WORK/err"
  RC=$?
}
err_has() { grep -qF -- "$1" "$WORK/err"; }

REPO=$WORK/shop
"$ROOT/scripts/dev/log-repo.sh" "$REPO" >/dev/null 2>&1
git -C "$REPO" log -1 >/dev/null || exit 2
short() { git -C "$REPO" rev-parse "$1^{commit}" | cut -c1-7; }
B=feature/checkout-session
TIP=$(short $B)
BASE=$(git -C "$REPO" merge-base main $B | cut -c1-7)
mkdir "$WORK/plain" "$WORK/empty" "$WORK/unrelated"
git -C "$WORK/empty" init -q
(
  cd "$WORK/unrelated" || exit 1
  export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
  g() { git -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false "$@"; }
  g init -q && g symbolic-ref HEAD refs/heads/main
  echo a >a.txt && g add a.txt && g commit -qm a
  g checkout -q --orphan other && echo b >b.txt && g add b.txt && g commit -qm b
  g checkout -q main
)

section "exit codes and usage errors"
cd "$WORK/plain" || exit 1
cli compare main
check "outside a Git working tree: exit 2" test $RC -eq 2
cd "$WORK/empty" || exit 1
cli compare HEAD
check "an unborn HEAD: exit 2, says so" bash -c "test $RC -eq 2 && grep -qF 'the repository has no commits yet' '$WORK/err'"
cd "$WORK/unrelated" || exit 1
cli compare main...other
check "no merge base: exit 2, says so" bash -c "test $RC -eq 2 && grep -qF 'main and other have no common ancestor' '$WORK/err'"
cd "$REPO" || exit 1
cli compare nope main
check "an unknown revision: exit 2, named" bash -c "test $RC -eq 2 && grep -qF 'nope: unknown revision' '$WORK/err'"
cli compare
check "no revision: usage error with compare's usage" bash -c "test $RC -eq 2 && grep -qF 'compare needs a revision' '$WORK/err' && grep -qF 'mergediff compare A [B]' '$WORK/err'"
cli compare a b c
check "three revisions: usage error" bash -c "test $RC -eq 2 && grep -qF 'two revisions at most, got 3' '$WORK/err'"
cli compare main -n 3
check "-n: usage error" bash -c "test $RC -eq 2 && grep -qF -- '-n is only valid with log' '$WORK/err'"

section "identical revisions"
start_app compare main main
SAME="main ↔ main · shop · Compare — mergediff"
check "the window opens" window_appears "$SAME"
# The list's "No differences" is not exposed to AT-SPI: check the counts.
check "nothing listed, no commits either way" ui find "All changes 0" find "0 commits in main not in main"
focus "$SAME"
ui key Escape
finish_app
check "closing: exit 0" test $RC -eq 0

section "A against HEAD"
start_app compare main~3
HEADW="main~3 ↔ HEAD · shop · Compare — mergediff"
check "one revision compares with HEAD" titled "$HEADW"
check "the right side is HEAD" ui find "RIGHT · B" find "HEAD"
focus "$HEADW"
ui key Escape
finish_app

section "the A...B window"
LIST="main ↔ $B · shop · Compare — mergediff"
start_app compare "main...$B"
ui wait find "commits in $B not in main"
check "titled with the names" titled "$LIST"
check "both sides and the merge base" ui find "LEFT · A" find "RIGHT · B" find "merge-base" find "$BASE" find "$TIP"
check "the counts" ui find "3 commits in $B not in main" find "5 commits in main not in $B"
check "the note on the left side" ui find "left side is the merge-base"
check "every status is listed" ui find "All changes 9" find "StripeGateway.java" find "symlink" find "binary" find "mode 100644 → 100755"

section "a file window and next file"
focus "$LIST"
ui key Home key Return
FILE="README.md @ main ↔ $B · Diff — mergediff"
check "Enter opens the file" window_appears "$FILE"
check "its panes name the merge base and B" ui find "README.md · merge-base ($BASE)" find "README.md · $B ($TIP)"
focus "$FILE"
ui sleep 1 key F7
check "F7 at the last change names the next file it can open" ui find "again to go to the next file" find "CheckoutService.java"
ui key F7
check "a second F7 switches to it (skipping the symlink and binary)" titled "src/main/java/shop/checkout/CheckoutService.java @ main ↔ $B · Diff — mergediff"

section "a count opens the log"
focus "$LIST"
ui click "3 commits in $B not in main ▸"
LOG="main..$B · shop · History — mergediff"
check "the log window opens" window_appears "$LOG"
check "with the range and the count" ui find "main..$B" find "3 commits"
focus "$LOG"
ui key ctrl+Return
SHOW="$TIP · shop · Commit — mergediff"
check "the log opens a commit in a Show window" window_appears "$SHOW"
check "four windows" test "$(app_windows)" -eq 4

section "F5 picks up a moved branch"
git -C "$REPO" branch -f "$B" "$B~1"
focus "$LIST"
ui key F5
check "the count follows" ui find "2 commits in $B not in main"
check "and the list (the tip's four files are gone)" ui find "All changes 5"

section "closing"
focus "$LIST"
ui key Escape
check "closing asks, naming the file and the log" ui find "still open in other windows" find "log main..$B"
ui click "Close"
finish_app
check "exit 0" test $RC -eq 0
check "every window it opened closed with it" no_windows

summary

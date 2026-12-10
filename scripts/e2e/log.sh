#!/usr/bin/env bash
# Log window (mergediff log): exit codes and usage errors, the commit list
# and the selected commit's panel, a file window, a commit's Show window
# (next file works there), closing the log (which closes both), -n, a range,
# a path limit, paging to the end, and a generated 5,000-commit history.
set -u
# One app run drives many steps.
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
no_windows() {
  for _ in $(seq 1 25); do
    [ "$(app_windows)" -eq 0 ] && return 0
    sleep 0.2
  done
  return 1
}

# cli ARGS...: run mergediff without waiting for a window; sets RC and
# writes $WORK/out and $WORK/err.
cli() {
  timeout 20 "$BIN" "$@" >"$WORK/out" 2>"$WORK/err"
  RC=$?
}
err_has() { grep -qF -- "$1" "$WORK/err"; }
out_is() { [ "$(cat "$WORK/out")" = "$1" ]; }

REPO=$WORK/shop
"$ROOT/scripts/dev/log-repo.sh" "$REPO" >/dev/null 2>&1
git -C "$REPO" log -1 >/dev/null || exit 2
short() { git -C "$REPO" rev-parse "$1^{commit}" | cut -c1-7; }
TOTAL=$(git -C "$REPO" rev-list --count HEAD)
UNDER_SRC=$(git -C "$REPO" rev-list --count HEAD -- src)
STEP2=$(short HEAD^2)
C298=$(short HEAD~2)
mkdir "$WORK/plain" "$WORK/empty"
git -C "$WORK/empty" init -q

section "exit codes and usage errors"
cd "$WORK/plain" || exit 1
cli log
check "outside a Git working tree: exit 2" test $RC -eq 2
cd "$WORK/empty" || exit 1
cli log
check "a repository with no commits: exit 2" test $RC -eq 2
check "a repository with no commits: says so" err_has "the repository has no commits yet"
cd "$REPO" || exit 1
cli log nope..main
check "an unknown name in the range: exit 2, named" bash -c "test $RC -eq 2 && grep -qF 'nope: unknown revision' '$WORK/err'"
cli log main..main
check "an empty range: exit 0, no window" test $RC -eq 0
check "an empty range: says so on stdout" out_is "mergediff: no commits to show"
cli log -n 0
check "-n 0: usage error" bash -c "test $RC -eq 2 && grep -qF 'needs a number of commits' '$WORK/err'"
cli log --graph
check "a git log option: usage error naming the filter" bash -c "test $RC -eq 2 && grep -qF 'its window filters the commits' '$WORK/err'"
cli log main feature/checkout
check "two ranges: usage error" bash -c "test $RC -eq 2 && grep -qF 'log takes one range, got 2' '$WORK/err'"
cli resolve -n 3
check "-n with another command: usage error" bash -c "test $RC -eq 2 && grep -qF -- '-n is only valid with log' '$WORK/err'"

section "the window: commits and the selected commit"
LIST="shop · History — mergediff"
start_app log
ui wait find "Merge branch 'topic-300'"
check "the window is titled History and the repository" titled "$LIST"
check "the pill counts the commits" ui find "$TOTAL commits"
check "the top bar names the range" ui find "History of" find "HEAD"
check "the first commit is the merge, with its refs" ui find "HEAD → main" find "2 parents"
check "its panel: the parent picker and its file" ui find "Changes against" find "All changes 1" find "Topic300.java"
focus "$LIST"
ui key Down sleep 0.5
check "↓ selects the next commit and shows it" ui find "Topic 300: step 2" find "Added 0"

section "a file window"
focus "$LIST"
ui key Right key Home key Return
FILE="src/main/java/shop/topic/Topic300.java @ $STEP2 · Diff — mergediff"
check "→ then Enter opens the file in its own window" window_appears "$FILE"
check "two windows" test "$(app_windows)" -eq 2

section "a commit in its own Show window"
focus "$LIST"
ui key Left key Down key Down key Down sleep 0.5
check "the commit with two files" ui find "Log the gateway's request id (#298)" find "All changes 2"
ui key ctrl+Return
SHOW="$C298 · shop · Commit — mergediff"
check "Ctrl+Enter opens the commit in a Show window" window_appears "$SHOW"
focus "$SHOW"
ui wait find "All changes 2"
ui key Home key Return
check "the Show window opens its file" window_appears "README.md @ $C298 · Diff — mergediff"
focus "README.md @ $C298 · Diff — mergediff"
ui sleep 1 key F7
check "F7 at the last change names the Show window's next file" ui find "again to go to the next file" find "RequestId.java"
ui key F7
check "a second F7 switches to it" titled "src/main/java/shop/payment/RequestId.java @ $C298 · Diff — mergediff"
check "four windows" test "$(app_windows)" -eq 4

section "closing the log closes its windows"
focus "$LIST"
ui key Escape
check "closing asks first, naming the file and the commit" ui find "still open in other windows" find "commit $C298" find "$STEP2:src/main/java/shop/topic/Topic300.java"
ui click "Close"
finish_app
check "exit 0" test $RC -eq 0
check "the file, Show and Show's file windows closed with it" no_windows

section "-n, a range and a path limit"
start_app log -n 5
ui wait find "5 commits"
check "-n 5: five commits, nothing more to load" bash -c "! timeout 30 python3 '$E2E_DIR/ui.py' find 'Loading more' 2>/dev/null"
focus "$LIST"
ui key Escape
finish_app
start_app log main..feature/checkout
ui wait find "4 commits"
check "a range: its commits" ui find "History of" find "main..feature/checkout" find "Checkout step 4"
focus "$LIST"
ui key Escape
finish_app
start_app log -- src
ui wait find "$UNDER_SRC commits"
check "a path limit: the commits that touch it" ui find "under" find "src/"
focus "$LIST"
ui key Escape
finish_app
check "closing with nothing open: exit 0" test $RC -eq 0

section "paging"
start_app log
ui wait find "$TOTAL commits"
focus "$LIST"
ui key Page_Down sleep 0.3
check "Page Down moves a screen of commits" bash -c "! timeout 5 python3 '$E2E_DIR/ui.py' find 'Changes against' 2>/dev/null"
ui key End sleep 2
check "End loads every page and selects the first commit" ui find "(#1)" find "Change 1 of the sample history"
focus "$LIST"
ui key Escape
finish_app

section "5,000 commits"
BIG=$WORK/big
mkdir "$BIG"
git -C "$BIG" init -q
python3 - "$BIG" <<'EOF'
import subprocess, sys
out = []
for i in range(1, 5001):
    out.append(f"commit refs/heads/main\nmark :{i}\nauthor t <t@example.invalid> {1700000000 + 60 * i} +0000\n"
               f"committer t <t@example.invalid> {1700000000 + 60 * i} +0000\n")
    msg = f"Commit {i}"
    out.append(f"data {len(msg)}\n{msg}\n")
    if i > 1:
        out.append(f"from :{i - 1}\n")
    body = str(i)
    out.append(f"M 644 inline n.txt\ndata {len(body)}\n{body}\n")
subprocess.run(["git", "-C", sys.argv[1], "fast-import", "--quiet"], input="".join(out).encode(), check=True)
EOF
git -C "$BIG" symbolic-ref HEAD refs/heads/main
cd "$BIG" || exit 1
T0=$(date +%s.%N)
start_app log
ui wait find "Commit 5000"
T1=$(date +%s.%N)
check "opens within 10 s" awk "BEGIN { exit !($T1 - $T0 < 10) }"
check "the pill counts 5000" ui find "5000 commits"
focus "big · History — mergediff"
T0=$(date +%s.%N)
ui key End sleep 0.5 find "Commit 1"
T1=$(date +%s.%N)
check "End reaches the first commit within 10 s" awk "BEGIN { exit !($T1 - $T0 < 10) }"
check "and the panel shows it" ui find "n.txt"
# Enter in the filter moves to the commits (the shared filterToList, which
# also leaves an IME's Enter in the filter): typed text then no longer
# reaches the filter. The footer proves first that it would show.
focus "big · History — mergediff"
ui key Home sleep 0.3 key ctrl+f type "Commit 4900zz" sleep 0.5
check "a filter matching nothing says so" ui find "No commit matches the filter"
ui key BackSpace key BackSpace sleep 0.3 key Return type "zz" sleep 0.5
check "Enter in the filter moves to the commits (typing no longer filters)" \
  bash -c "! python3 '$E2E_DIR/ui.py' texts 2>/dev/null | grep -qF 'No commit matches the filter'"
ui key Escape sleep 0.5
# Spec 12 B26: clearing the filter brings the kept selection into view.
# "Commit 4900" is loaded but far down; once selected, its subject shows in
# the header and, only when its row is in view, in the list too.
focus "big · History — mergediff"
ui key Home sleep 0.3 key ctrl+f type "Commit 4900" sleep 0.3 key Down sleep 0.5 key Escape sleep 0.5
check "the selection stays in view after clearing the filter" \
  bash -c "[ \$(python3 '$E2E_DIR/ui.py' texts 2>/dev/null | grep -cxF 'Commit 4900') -ge 2 ]"
focus "big · History — mergediff"
ui key Escape
finish_app
check "closing: exit 0" test $RC -eq 0

summary

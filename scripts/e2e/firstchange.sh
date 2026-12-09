#!/usr/bin/env bash
# A window opens on its first change: a merge on its first unresolved
# conflict (else its first change), a diff on its first change with the
# caret and focus in the right pane. The caret proves where the window
# landed: typing right after it opens edits that line, and saving shows it
# in the file. Files are 400 lines, so line 1 and the first change are
# never on screen together.
set -u
source "$(dirname "$0")/lib.sh"

# lines FILE [N:TEXT]...: writes "line 1".."line 400", replacing line N
# with TEXT for each argument.
lines() {
  local file=$1
  shift
  python3 - "$file" "$@" <<'EOF'
import sys
out = [f"line {i}" for i in range(1, 401)]
for arg in sys.argv[2:]:
    n, text = arg.split(":", 1)
    out[int(n) - 1] = text
open(sys.argv[1], "w").write("\n".join(out) + "\n")
EOF
}
# line FILE N: line N of FILE.
line() { sed -n "${2}p" "$1"; }

# Local changes line 100 (non-conflicting), both change line 200
# (conflict), remote changes line 300.
lines "$WORK/base.txt"
lines "$WORK/local.txt" "100:local 100" "200:local 200"
lines "$WORK/remote.txt" "200:remote 200" "300:remote 300"
TITLE="out.txt · Merge — mergediff"

section "merge: opens on the first unresolved conflict"
start_app "$WORK/base.txt" "$WORK/local.txt" "$WORK/remote.txt" -o "$WORK/out.txt"
ui wait sleep 1
focus "$TITLE"
ui type "X" key ctrl+s click "Save anyway"
finish_app
check "saved with the conflict left (exit 1)" test $RC -eq 1
check "the caret was at the conflict's start (line 200)" test "$(line "$WORK/out.txt" 200)" = "Xline 200"
check "nothing typed at line 1" test "$(line "$WORK/out.txt" 1)" = "line 1"

section "merge with --auto-apply and no conflict: opens on the first change"
lines "$WORK/local.txt" "100:local 100"
start_app "$WORK/base.txt" "$WORK/local.txt" "$WORK/remote.txt" -o "$WORK/out.txt" --auto-apply
ui wait sleep 1
focus "$TITLE"
ui type "X" key ctrl+s
finish_app
check "saved without conflicts (exit 0)" test $RC -eq 0
check "the caret was at the first change (line 100)" test "$(line "$WORK/out.txt" 100)" = "Xlocal 100"
check "the other change is applied" test "$(line "$WORK/out.txt" 300)" = "remote 300"

section "diff: opens on the first change, right pane focused"
lines "$WORK/left.txt"
lines "$WORK/right.txt" "200:changed 200" "300:changed 300"
TITLE="left.txt ↔ right.txt · Diff — mergediff"
start_app "$WORK/left.txt" "$WORK/right.txt"
ui wait sleep 1
focus "$TITLE"
check "the first change is on screen" ui find "changed 200"
ui key F7
check "F7 goes on to the second change" ui find "changed 300"
ui type "X" key ctrl+s
check "the caret was in the right pane at the first change" eventually test "$(line "$WORK/right.txt" 200)" = "Xchanged 200"
check "the left file is untouched" test "$(line "$WORK/left.txt" 200)" = "line 200"
ui key Escape
finish_app
check "closes with exit 0" test $RC -eq 0

section "diff of identical files: opens at line 1"
cp "$WORK/left.txt" "$WORK/right.txt"
start_app "$WORK/left.txt" "$WORK/right.txt"
ui wait sleep 1
focus "$TITLE"
ui type "X" key ctrl+s
check "the caret was at line 1 of the right pane" eventually test "$(line "$WORK/right.txt" 1)" = "Xline 1"
ui key Escape
finish_app
check "closes with exit 0" test $RC -eq 0

summary

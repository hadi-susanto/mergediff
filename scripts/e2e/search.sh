#!/usr/bin/env bash
# Find / replace and go to line (Linux keys): the search panel in a
# read-only pane has no replace field, replace all in the Result reaches the
# saved file, F3 moves between matches, Ctrl+G scrolls, and Esc closes a
# panel or dialog before it would cancel the merge.
set -u
source "$(dirname "$0")/lib.sh"

python3 - "$WORK" <<'EOF'
import sys
d = sys.argv[1]
base = [f"u{i:03d} unchanged line\n" for i in range(300)]
local = base[:10] + ["LOCAL edit\n"] + base[11:290] + ["CONFLICT local\n"] + base[291:]
remote = base[:290] + ["CONFLICT remote\n"] + base[291:]
for name, lines in (("base", base), ("local", local), ("remote", remote)):
    open(f"{d}/{name}.txt", "w").write("".join(lines))
EOF
TITLE="out.txt · Merge — mergediff"

section "merge window: search"
start_app "$WORK/base.txt" "$WORK/local.txt" "$WORK/remote.txt" -o "$WORK/out.txt"
ui wait sleep 1
focus "$TITLE"
read -r X Y W H <<<"$(geometry "$TITLE")"

# Local (read-only): find, no replace.
ui clickat $((X + W / 6)) $((Y + H / 2)) key ctrl+f
check "Ctrl+F opens the search panel" has "next"
check "read-only pane: no replace field" bash -c "! $UI dump 2>/dev/null | grep -qF \"'replace all'\""
ui key Escape
check "Esc closes the search panel" bash -c "! $UI dump 2>/dev/null | grep -qF \"'next'\""
check "Esc with a panel open keeps the merge open" kill -0 "$APP_PID"
check "and asks nothing" bash -c "! $UI dump 2>/dev/null | grep -qF \"'Discard'\""

# Result (editable): replace all, then save.
ui clickat $((X + W / 2)) $((Y + H / 2)) key ctrl+h
check "Ctrl+H opens the panel with replace" has "replace all"
ui key Escape key ctrl+r
check "Ctrl+R opens it too" has "replace all"
ui key Escape key ctrl+f type "u150 unchanged" key Return key ctrl+h type "u150 REPLACED"
ui click "replace all"
ui key F3 key shift+F3
check "F3 / Shift+F3 keep the window open" kill -0 "$APP_PID"
ui key Escape

# Go to line: line 250 is far outside the first screen, so its text only
# exists in the accessibility tree once the pane has scrolled there.
ui key ctrl+g
check "Ctrl+G opens the go-to-line dialog" ui find "Go to line"
ui key ctrl+a type "250" key Return
check "Ctrl+G 250 scrolls to line 250" ui find "u249 unchanged line"
check "the side panes follow" ui find "u260 unchanged line"

ui key ctrl+s
ui click "Save anyway"
finish_app
check "saved with conflicts left → exit 1" test $RC -eq 1
check "replace all reached the file" grep -qx "u150 REPLACED line" "$WORK/out.txt"
check "only that line changed" test "$(grep -c REPLACED "$WORK/out.txt")" -eq 1

section "diff window: search"
start_app "$WORK/base.txt" "$WORK/remote.txt"
ui wait sleep 1
focus "base.txt ↔ remote.txt · Diff — mergediff"
ui key ctrl+f
check "Ctrl+F works in a diff window" has "next"
ui key Escape
check "Esc closes the panel" bash -c "! $UI dump 2>/dev/null | grep -qF \"'next'\""
check "and not the diff" kill -0 "$APP_PID"
ui key Escape
finish_app
check "a second Esc closes the diff (exit 0)" test $RC -eq 0
summary

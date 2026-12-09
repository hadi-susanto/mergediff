#!/usr/bin/env bash
# Scratch mode: mergediff without arguments, text typed into both panes and
# compared as it is typed, Refresh (button, F5, Ctrl+Enter), and Save
# refused (a dialog on a click, the status bar only for Ctrl+S).
set -u
source "$(dirname "$0")/lib.sh"
TITLE="Scratch — mergediff"

section "scratch diff"
start_app
ui wait sleep 1
focus "$TITLE"
read -r X Y W H <<<"$(geometry "$TITLE")"
check "Refresh button" has "⟳ Refresh"
check "next change disabled before comparing" test "$(state 'Next change (F7)')" = disabled
check "hint in the status bar" ui find "compared as you type"

ui clickat $((X + W / 4)) $((Y + H / 2)) type "alpha" key Return type "beta" key Return
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) type "alpha" key Return type "BETA" key Return
check "typing compares (no Refresh needed)" ui find "1 change · 1 modified"
check "next change enabled" test "$(state 'Next change (F7)')" = enabled

ui key F5
check "F5 still compares" ui find "1 change · 1 modified"
ui key ctrl+Return
check "Ctrl+Enter still compares" ui find "1 change · 1 modified"

ui clickat $((X + W / 4)) $((Y + H / 2)) key ctrl+a type "alpha" key Return type "BETA" key Return
check "typing the same text: no differences" ui find "No differences"
ui click "⟳ Refresh"
check "Refresh button: identical texts" ui find "No differences"

# The dialog is modal: while it is open, AT-SPI exposes only its own
# buttons, so the panes' Save buttons disappear.
no_save() { ! has Save; }
ui click "Save#0"
check "scratch Save is refused, in a dialog" eventually no_save
check "saying why" ui find "saving scratch text is not supported yet"
# The click went through AT-SPI, which does not raise the window: raise it
# so Esc reaches the dialog.
focus "$TITLE"
ui key Escape
check "Esc closes the dialog" eventually has Save
check "and the status bar keeps the reason" ui find "Left pane: saving scratch text is not supported yet"
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) key ctrl+s
check "Ctrl+S: status bar, naming the pane" ui find "Right pane: saving scratch text is not supported yet"
check "and no dialog" has Save

ui key Escape
check "Esc does not close the scratch window" kill -0 "$APP_PID"
ui click Close
finish_app
check "Close exits 0" test $RC -eq 0
summary

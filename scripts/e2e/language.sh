#!/usr/bin/env bash
# Language detection and the language picker: an extension-less script is
# highlighted from its shebang, and the status bar's language (a button
# opening a menu) changes the highlighting in diff, scratch and merge
# windows.
set -u
source "$(dirname "$0")/lib.sh"

printf '#!/usr/bin/env bash\necho old\n' >"$WORK/deploy-old"
printf '#!/usr/bin/env bash\necho new\n' >"$WORK/deploy-new"
# pick FROM TO: open the status bar's language menu (the button named after
# the current language) and choose TO.
pick() { ui click "$1" click "$2"; }

section "diff window: detection and picker"
start_app "$WORK/deploy-old" "$WORK/deploy-new"
ui wait sleep 1
focus "deploy-old ↔ deploy-new · Diff — mergediff"
check "a shebang makes it Shell" has "Shell"
pick Shell Go
check "picking Go updates the status bar" has "Go"
check "and closes the menu" bash -c "! $UI dump 2>/dev/null | grep -qF \"'Python'\""
pick Go "Plain text"
check "and back to plain text" has "Plain text"
ui click "Plain text"
check "the menu opens" has "Rust"
ui key Escape
check "Esc closes the menu" bash -c "! $UI dump 2>/dev/null | grep -qF \"'Rust'\""
check "and not the window" kill -0 "$APP_PID"
ui key Escape
finish_app
check "Esc closes the diff (exit 0)" test $RC -eq 0

section "scratch window: picker"
start_app
ui wait sleep 1
focus "Scratch — mergediff"
check "scratch starts as plain text" has "Plain text"
pick "Plain text" Python
check "picking Python" has "Python"
ui click Close
finish_app
check "Close exits 0" test $RC -eq 0

section "merge window: picker"
printf 'a\nb\n' >"$WORK/base.txt"
printf 'a\nlocal\n' >"$WORK/local.txt"
printf 'a\nremote\n' >"$WORK/remote.txt"
start_app "$WORK/base.txt" "$WORK/local.txt" "$WORK/remote.txt" -o "$WORK/out.txt"
ui wait sleep 1
focus "out.txt · Merge — mergediff"
check ".txt is plain text" has "Plain text"
pick "Plain text" YAML
check "the merge window has the picker" has "YAML"
check "the line endings stay in the status bar" ui find "LF · UTF-8"
ui key Escape
finish_app
check "Esc without edits cancels (exit 1)" test $RC -eq 1
summary

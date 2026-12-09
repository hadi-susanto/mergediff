#!/usr/bin/env bash
# Connectors in 2-way diffs: the right pane's gutter draws a band for each
# changed chunk, in a diff of files and in scratch mode, and follows the
# comparison shown. The bands are SVG, which AT-SPI does not expose, so the
# layer has a visually hidden status ("3 connectors") that is read here
# (diffconnectors.ts).
set -u
source "$(dirname "$0")/lib.sh"

printf 'one\ntwo\nthree\nfour\nfive\nsix\nseven\n' >"$WORK/a.txt"
printf 'one\nTWO\nthree\nfive\nsix\nnew\nseven\n' >"$WORK/b.txt" # modified, deleted, added
TITLE="a.txt ↔ b.txt · Diff — mergediff"

section "diff of files: one band per change"
start_app "$WORK/a.txt" "$WORK/b.txt"
ui wait sleep 1
focus "$TITLE"
read -r X Y W H <<<"$(geometry "$TITLE")"
check "three changes" ui find "3 changes · 1 modified · 1 added · 1 deleted"
check "three connectors" ui find "3 connectors"

# A new first line on the right is a fourth change; the bands follow the
# comparison that typing starts (after 300 ms), never the old one.
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) key ctrl+Home type "zzz" key Return
check "typing compares again: four changes" ui find "4 changes"
check "and four connectors" ui find "4 connectors"
ui key ctrl+z key ctrl+z # the new line may take two undo steps
check "undo: three connectors again" ui find "3 connectors"
ui key F5
check "F5 keeps them" ui find "3 connectors"
ui key Escape
finish_app
check "closing with nothing unsaved exits 0" test $RC -eq 0

section "scratch: bands appear with the first comparison"
start_app
ui wait sleep 1
focus "Scratch — mergediff"
read -r X Y W H <<<"$(geometry "Scratch — mergediff")"
check "no connectors before there is a comparison" ui find "0 connectors"
ui clickat $((X + W / 4)) $((Y + H / 2)) type "alpha" key Return type "beta" key Return
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) type "alpha" key Return type "BETA" key Return
check "typing compares: one change" ui find "1 change · 1 modified"
check "one connector" ui find "1 connector"
ui key ctrl+Return
check "Ctrl+Enter keeps it" ui find "1 connector"

# The same text on both sides: no differences, no band.
ui clickat $((X + W * 3 / 4)) $((Y + H / 2)) key ctrl+a type "alpha" key Return type "beta" key Return
check "identical texts: no differences" ui find "No differences"
check "and no connector" ui find "0 connectors"
ui click Close
finish_app
check "Close exits 0" test $RC -eq 0
summary

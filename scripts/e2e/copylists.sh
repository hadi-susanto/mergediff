#!/usr/bin/env bash
# Copy path in the list windows: the control after the selected file's name
# in the directory diff and the Conflicts window (⧉ copies the file name, ▾
# opens the menu), the copy shortcuts from the list and the filter box, and
# Esc closing the menu before it clears the filter or closes the window.
# The clipboard is checked by pasting into the filter box.
set -u
source "$(dirname "$0")/lib.sh"

# copied TEXT: the "Copied" notice shows TEXT.
copied() { ui find "Copied: $1"; }
# controls: number of copy controls (⧉ buttons) in the window.
controls() { ui dump | grep -cF "'Copy file name'"; }
# all_changes N: the "All changes" chip counts N (exactly: 1 is not 12).
all_changes() { ui dump | grep -qF "'All changes $1'"; }

WORK=$(realpath "$WORK") # paths are copied with symlinks resolved
SAMPLES=$(realpath "$ROOT/testdata/dev/dirdiff")
LIST="mergediff — Compare directories"
# Row i of the directory list (0-based) is at y = 108 + 32 i + 16 in the window.
row_y() { echo $((108 + 32 * $1 + 16)); }
# Rows, sorted by path: 0 docs/latin1.txt, 1 docs/notes.txt,
# 2 frontend/public/images/checkout-banner@2x.png,
# 3 frontend/…/__tests__/CheckoutSummaryPanel.test.tsx (added), …, 5 pom.xml
ADDED=frontend/src/features/checkout/components/__tests__/CheckoutSummaryPanel.test.tsx

section "directory diff: the control in the selected row"
start_app "$SAMPLES/left" "$SAMPLES/right"
ui wait find "All changes 12"
focus "$LIST"
check "one control: in the selected row only" test "$(controls)" -eq 1
ui sleep 0.5 clickin "$LIST" 300 "$(row_y 1)"
ui click "Copy file name"
check "⧉ copies the selected file's name" copied "notes.txt"
ui key ctrl+f key ctrl+v
check "the clipboard has it (pasted into the filter: one file left)" eventually all_changes 1
ui key Escape
check "Esc clears the filter" eventually all_changes 12
check "still one control" test "$(controls)" -eq 1

ui click "Copy path"
check "the menu shows the path in the comparison" ui find "Path in the comparison" find "docs/notes.txt"
check "and both full paths" ui find "Full path (left)" find "Full path (right)"
ui key Escape
check "Esc closes the menu, not the window" kill -0 "$APP_PID"
ui click "Copy path" key 3
check "the repository path comes from the right side" copied "testdata/dev/dirdiff/right/docs/notes.txt"
ui click "Copy path" key 4
check "a digit copies that row (the left full path)" copied "$SAMPLES/left/docs/notes.txt"

focus "$LIST"
ui clickin "$LIST" 300 "$(row_y 3)" sleep 0.3
ui click "Copy path"
check "an added file's left full path says why it is disabled" ui find "the file does not exist on this side"
ui key 5
check "its right full path is there" copied "$SAMPLES/right/$ADDED"

focus "$LIST"
ui clickin "$LIST" 300 "$(row_y 1)" key Down key ctrl+shift+c
check "↓ moves the control: Ctrl+Shift+C copies the next file's name" copied "checkout-banner@2x.png"
check "one control after moving" test "$(controls)" -eq 1

ui key ctrl+f type "pom" sleep 0.3 key ctrl+shift+c
check "Ctrl+Shift+C from the filter box" copied "pom.xml"
ui key ctrl+alt+shift+c sleep 0.3 key Escape
check "Esc closes the menu first: the filter stays" all_changes 1
ui key Escape
check "then clears the filter" eventually all_changes 12
ui key Escape
finish_app
check "then closes the window: exit 0" test $RC -eq 0

section "git difftool -d: the working tree's repository path"
REPO=$WORK/repo
GIT="git -C $REPO -c user.name=e2e -c user.email=e2e@example.invalid -c commit.gpgsign=false"
git init -q "$REPO"
mkdir -p "$REPO/sub"
printf 'one\n' >"$REPO/sub/a.txt"
$GIT add . && $GIT commit -q -m base
printf 'two\n' >"$REPO/sub/a.txt"
timeout "$APP_TIMEOUT" $GIT -c difftool.mergediff.cmd="\"$BIN\" \"\$LOCAL\" \"\$REMOTE\"" \
  difftool -d --tool=mergediff HEAD >"$WORK/difftool.log" 2>&1 &
APP_PID=$!
ui wait find "All changes 1"
focus "$LIST"
ui key ctrl+alt+shift+c key 3
check "repository path from the right side (a symlink into the working tree)" copied "sub/a.txt"
ui key ctrl+alt+shift+c key 5
check "its full path is the real file" copied "$REPO/sub/a.txt"
focus "$LIST"
ui key Escape
finish_app
check "closing the list: git difftool exits 0" test $RC -eq 0

section "Conflicts window"
RLIST="mergediff — Resolve conflicts"
# Row i of the Conflicts list is at y = 125 + 32 i + 16 (resolve.sh's rows).
rrow_y() { echo $((125 + 32 * $1 + 16)); }
STRIPE=src/main/java/com/example/shop/payment/gateway/internal/StripePaymentGatewayAdapter.java
CALC_TEST=src/test/java/com/example/shop/checkout/legacy/LegacyCartCalculatorTest.java
SHOP=$WORK/shop-api
"$ROOT/scripts/dev/conflict-repo.sh" "$SHOP" >/dev/null
(cd "$SHOP" && exec timeout "$APP_TIMEOUT" "$BIN" resolve) >"$WORK/app.log" 2>&1 &
APP_PID=$!
ui wait find "9 of 9 files unresolved"
focus "$RLIST"
ui sleep 0.5 clickin "$RLIST" 300 "$(rrow_y 6)"
check "one row selected: one control" test "$(controls)" -eq 1
ui click "Copy file name"
check "⧉ copies its name" copied "StripePaymentGatewayAdapter.java"
ui key ctrl+alt+shift+c key 2
check "the repository path" copied "$STRIPE"
ui key ctrl+alt+shift+c key 3
check "the full path" copied "$SHOP/$STRIPE"

ui sleep 2 modclickin ctrl "$RLIST" 300 "$(rrow_y 3)"
check "two rows selected: no control" eventually test "$(controls)" -eq 0
ui key ctrl+shift+c
check "and Ctrl+Shift+C copies nothing" bash -c "! $UI find 'Copied:' 2>/dev/null"

rm "$SHOP/$CALC_TEST"
ui clickin "$RLIST" 300 "$(rrow_y 8)" key ctrl+alt+shift+c key 3
check "a file deleted on disk still copies its full path" copied "$SHOP/$CALC_TEST"
focus "$RLIST"
ui key Escape
finish_app
check "closing with conflicts left exits 1" test $RC -eq 1

summary

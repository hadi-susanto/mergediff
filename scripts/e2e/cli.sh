#!/usr/bin/env bash
# Command line through the real binary: the version its build embeds, how
# the process reports a usage error (exit 2, stderr only), the real config
# path, and reserved words as file names and options before "--" opening
# real windows. Every help text and usage error is checked in Go
# (TestCommandLine, cli_test.go), which make check and CI run.
set -u
source "$(dirname "$0")/lib.sh"

# cli ARGS...: run mergediff without waiting for a window; sets RC and
# writes $WORK/out and $WORK/err. The timeout catches a window that opens
# by mistake.
cli() {
  timeout 20 "$BIN" "$@" >"$WORK/out" 2>"$WORK/err"
  RC=$?
}
err_has() { grep -qF -- "$1" "$WORK/err"; }
out_empty() { test ! -s "$WORK/out"; }

# wait_window TITLE: wait up to 10 s for a window with TITLE.
wait_window() {
  local i
  for i in $(seq 50); do
    [ -n "$(window_id "$1" 2>/dev/null)" ] && return 0
    sleep 0.2
  done
  return 1
}

# open_and_close TITLE ARGS...: start mergediff with ARGS, check a window
# called "TITLE — mergediff" opens, close it with its close button; sets RC.
open_and_close() {
  local title="$1 — mergediff"
  shift
  start_app "$@"
  check "window \"$title\" opens" wait_window "$title"
  ui wait sleep 0.5
  wmctrl -c "$title"
  finish_app
}

cd "$WORK" || exit 1
printf 'one\ntwo\n' >a.txt
printf 'one\nTWO\n' >b.txt
for name in help version settings resolve; do printf '%s\n' "$name" >"$name"; done
mkdir dir

section "help and version"
cli --help
check "--help: usage on stdout, exit 0" bash -c "test $RC -eq 0 && grep -qF Usage: '$WORK/out'"
cli --version
check "--version: exit 0" test $RC -eq 0
check "--version: 'mergediff DATE (COMMIT)' (the build's ldflags)" grep -qE '^mergediff [^ ]+ \([^)]+\)$' "$WORK/out"
cli version
check "version: the same" bash -c "test $RC -eq 0 && grep -qE '^mergediff [^ ]+ \([^)]+\)$' '$WORK/out'"

section "a usage error (exit 2, message and usage on stderr)"
cli a.txt
check "exit 2" test $RC -eq 2
check "the message" err_has "mergediff: expected 2 files or directories"
check "the usage" err_has "Usage:"
check "nothing on stdout" out_empty
cli settings list --theme dark
check "settings rejects a window flag: exit 2" test $RC -eq 2
check "config file untouched" test ! -e "$XDG_CONFIG_HOME/mergediff/config.toml"

section "settings subcommand"
cli settings path
check "settings path: the real config path" bash -c "test $RC -eq 0 && test \"\$(cat '$WORK/out')\" = '$XDG_CONFIG_HOME/mergediff/config.toml'"

section "reserved words as file names"
open_and_close "settings ↔ b.txt · Diff" -- settings b.txt
check "-- settings b.txt: diff closes with exit 0" test $RC -eq 0
open_and_close "resolve ↔ b.txt · Diff" ./resolve b.txt
check "./resolve b.txt: diff closes with exit 0" test $RC -eq 0
open_and_close "help ↔ version · Diff" -- help version
check "-- help version: diff closes with exit 0" test $RC -eq 0
open_and_close "b.txt ↔ settings · Diff" b.txt settings
check "settings not first: diff closes with exit 0" test $RC -eq 0

section "options before --"
open_and_close "m.txt · Merge" -o m.txt -- help a.txt b.txt
check "-o M -- B L R: merge closed unsaved exits 1" test $RC -eq 1
check "-o M -- B L R: nothing written" test ! -e m.txt
summary

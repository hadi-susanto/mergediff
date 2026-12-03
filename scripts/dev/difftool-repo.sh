#!/usr/bin/env bash
# Creates a Git repository whose working tree has uncommitted changes, for
# trying `git difftool -d` (or: make dev-difftool): HEAD holds
# testdata/dev/dirdiff/left and the working tree testdata/dev/dirdiff/right
# (modified, added and deleted files, unchanged ones).
# Usage: difftool-repo.sh DIR   (DIR must not exist or be empty)
# Then:  git -C DIR difftool -d --tool=mergediff HEAD
set -eu

dir=${1:?usage: difftool-repo.sh DIR}
if [ -e "$dir" ] && [ -n "$(ls -A "$dir" 2>/dev/null)" ]; then
  echo "difftool-repo.sh: $dir is not empty" >&2
  exit 2
fi
src=$(cd "$(dirname "$0")/../../testdata/dev/dirdiff" && pwd)
mkdir -p "$dir"
cd "$dir"

# Ignore the user's Git configuration (signing, hooks, autocrlf).
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=mergediff GIT_AUTHOR_EMAIL=dev@example.invalid
export GIT_COMMITTER_NAME=mergediff GIT_COMMITTER_EMAIL=dev@example.invalid
git init -q
git symbolic-ref HEAD refs/heads/main

cp -R "$src/left/." .
git add -A
git commit -q -m "Checkout before the session rework"

# The working tree becomes the right side, uncommitted.
git ls-files -z | xargs -0 rm -f
find . -path ./.git -prune -o -type d -empty -print | xargs -r rmdir -p 2>/dev/null || true
cp -R "$src/right/." .
# Added files take part in `git difftool -d HEAD` only when Git knows them.
git add -N .

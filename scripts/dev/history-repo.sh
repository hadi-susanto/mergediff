#!/usr/bin/env bash
# Creates a Git repository with history for trying `mergediff show` (or:
# make dev-show). The same commits as internal/testrepo.History:
#   root    the first files (a script, a CRLF file, a file with eol=crlf, ...)
#   change  (tag v1) modifies, adds, deletes and renames files; adds a binary
#           file, a symlink and a submodule entry; makes a script executable
#   feat    on branch feature: adds feature.txt
#   main2   on main: adds main.txt
#   merge   merges feature into main (two parents)
#   empty   an empty commit
# Usage: history-repo.sh DIR   (DIR must not exist or be empty)
# Then:  cd DIR && mergediff show v1     (or: show HEAD~1 for the merge)
set -eu

dir=${1:?usage: history-repo.sh DIR}
if [ -e "$dir" ] && [ -n "$(ls -A "$dir" 2>/dev/null)" ]; then
  echo "history-repo.sh: $dir is not empty" >&2
  exit 2
fi
mkdir -p "$dir"
cd "$dir"

# Ignore the user's Git configuration (signing, hooks, autocrlf).
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME="Rina Setiawan" GIT_AUTHOR_EMAIL=rina@example.invalid
export GIT_COMMITTER_NAME="Rina Setiawan" GIT_COMMITTER_EMAIL=rina@example.invalid
git init -q
git symbolic-ref HEAD refs/heads/main

cart() { # the cart source, with lines 4 and 8 changed when $1 is "changed"
  for i in $(seq 1 20); do
    if [ "${1:-}" = changed ] && { [ "$i" = 4 ] || [ "$i" = 8 ]; }; then
      echo "line $i changed"
    else
      echo "line $i of the cart"
    fi
  done
}

mkdir -p src legacy
printf '# shop\n' >README.md
cart >src/Cart.java
printf 'old\n' >legacy/Old.java
printf '#!/bin/sh\necho hi\n' >run.sh
printf 'one\r\ntwo\r\n' >crlf.txt
printf 'eol.txt text eol=crlf\n' >.gitattributes
printf 'alpha\nbeta\n' >eol.txt
git add -A
git commit -q -m "Start the shop" -m "The first files: a cart, a legacy calculator, a script and two text files."
root=$(git rev-parse HEAD)

printf '# shop\n\nA small shop.\n' >README.md
mkdir -p docs
printf 'new\n' >docs/new.txt
printf '\000\001\002\003binary' >data.bin
ln -s README.md link
git rm -q -f legacy/Old.java
git mv src/Cart.java src/Checkout.java
cart changed >src/Checkout.java
chmod +x run.sh
git add -A
git update-index --add --cacheinfo "160000,$root,vendor/lib"
mkdir -p vendor/lib # an uninitialised submodule: an empty directory
git commit -q -m "Rework the cart" -m "Renames Cart to Checkout, drops the legacy calculator and adds the docs, a binary file and a link."
git tag -a v1 -m "version 1"

git checkout -q -b feature
printf 'feature\n' >feature.txt
git add -A
git commit -q -m "Add the feature"
git checkout -q main
printf 'main\n' >main.txt
git add -A
git commit -q -m "Work on main"
git merge -q --no-ff -m "Merge branch 'feature'" -m "Brings the feature into main." feature
git commit -q --allow-empty -m "Nothing changed"

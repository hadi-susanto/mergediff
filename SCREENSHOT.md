# Screenshots

Back to the [README](README.md).

## 3-way merge

A merge with one conflict (`testdata/dev`), in the light and dark themes. The
Result pane's header has the copy-path control (`⧉ ▾`):

![mergediff, light theme](docs/screenshots/mergediff-light.png)
![mergediff, dark theme](docs/screenshots/mergediff-dark.png)

## Copy path

A file opened from the directory diff (`testdata/dev/dirdiff`), with the right
pane's copy menu open: the file name, its path in the comparison, from the
repository root and in full. The window opened on the first change.

![Copy path menu, light theme](docs/screenshots/mergediff-copy-path-light.png)
![Copy path menu, dark theme](docs/screenshots/mergediff-copy-path-dark.png)

## Conflicts window (`mergediff resolve`)

A merge of `origin/main` into `feature/checkout` stopped with nine
conflicts (the sample repository from `scripts/dev/conflict-repo.sh`), two of
them already resolved in the window. The selected file's row has the
copy-path control (`⧉ ▾`). The list in the light theme:

![Conflicts window, light theme](docs/screenshots/mergediff-resolve-light.png)

Grouped by directory, in the dark theme:

![Conflicts window grouped by directory, dark theme](docs/screenshots/mergediff-resolve-grouped-dark.png)

The same two views in the other theme:

![Conflicts window, dark theme](docs/screenshots/mergediff-resolve-dark.png)
![Conflicts window grouped by directory, light theme](docs/screenshots/mergediff-resolve-grouped-light.png)

## Directory diff

`git difftool -d` on the sample repository from `scripts/dev/difftool-repo.sh`
(`make dev-difftool`), with the selected file's copy menu open: its name, its
path in the comparison, from the repository root (the right side, the working
tree) and each side's full path (the left one is Git's temporary copy):

![Directory diff with the copy menu, light theme](docs/screenshots/mergediff-dirdiff-light.png)
![Directory diff with the copy menu, dark theme](docs/screenshots/mergediff-dirdiff-dark.png)

Grouped by directory (design mockup):

![Directory diff grouped by directory, dark theme](docs/mockups/mergediff-dir-diff-grouped-dark.png)

## Show a commit (`mergediff show`)

`mergediff show v1` on the sample repository from `scripts/dev/history-repo.sh`
(`make dev-show`): the commit's header (subject, tag, short hash with its copy
control, author, date and message), the filter bar and the eight files it
changed, with the rename (`new ← old`), the mode-only change, the binary file,
the symlink and the submodule. The selected file's row has the copy-path
control (`⧉ ▾`); a double-click opens the file's read-only diff.

![Show window, light theme](docs/screenshots/mergediff-show-light.png)
![Show window, dark theme](docs/screenshots/mergediff-show-dark.png)

## Browse history (`mergediff log`)

`mergediff log` on the sample repository from `scripts/dev/log-repo.sh`
(`make dev-log`): the commit list on the left (a merge with its `Merge` tag
and `HEAD → main`, a remote-tracking ref), the selected commit with its copy
control, and on the right its header and files, as in the Show window:

![Log window, light theme](docs/screenshots/mergediff-log-light.png)
![Log window, dark theme](docs/screenshots/mergediff-log-dark.png)

## Compare two revisions (`mergediff compare`)

`mergediff compare main...feature/checkout-session` on the sample repository
from `scripts/dev/log-repo.sh` (`make dev-compare`): both commits with the
merge base between them, the commit counts each way (each opens a log
window), and the nine files the branch changed since it left `main`, one of
each kind: modified, added, deleted, renamed, mode only, binary and symlink.

![Compare window, light theme](docs/screenshots/mergediff-compare-light.png)
![Compare window, dark theme](docs/screenshots/mergediff-compare-dark.png)

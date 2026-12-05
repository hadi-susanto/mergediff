// Package gitconflict reads and resolves the merge conflicts of a Git
// working tree, the way the JetBrains IDEs' Conflicts dialog does: it lists
// the unmerged paths from the index, reads each side's content from the
// index stages and marks files resolved with checkout / add / rm.
//
// Git always runs through exec (never a shell) as
//
//	git -C <toplevel> -c core.quotepath=off --literal-pathspecs ...
//
// with LC_ALL=C, paths after "--" and -z output where Git offers it. The
// only commands that change anything are "checkout --ours|--theirs",
// "add" and "rm", plus writing a merged file; nothing here changes history.
package gitconflict

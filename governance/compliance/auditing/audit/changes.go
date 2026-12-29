package audit

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Diff narrows an Audit to what changed since a commit: the changed files alone, or everything
// with only the Violations the change brought.
type Diff struct {
	ChangedOnly bool   // Judge only the files that changed
	NewOnly     bool   // Judge everything and report only the Violations the change brought
	Since       string // The commit to compare with; empty for the last commit
}

// files lists the files to judge under the target, among the files the audit covers: the ones
// that changed, or all of them.
func (d Diff) files(covered coverage, target string) ([]string, error) {
	if d.ChangedOnly {
		return covered.changed(target, d.Since)
	}
	return covered.discover(target)
}

// whole is the Diff that judges every file, still counting the changes from the same commit.
func (d Diff) whole() Diff {
	d.ChangedOnly = false
	return d
}

// under looks at the changes in the directory of the target.
func (d Diff) under(target string) changes {
	return changesUnder(target, d.Since)
}

// changes lists the files of a directory that differ from the last commit, as Git tells them.
type changes struct {
	tree  worktree
	since string // The commit to compare with; empty for the last commit
}

// lastCommit is what the working tree is compared with when no other commit is named.
const lastCommit = "HEAD"

// base names the commit the changes are counted from: the point where the current branch left
// the commit asked for, so that what the other branch did since is not counted as a change.
func (c changes) base() (string, error) {
	if c.since == "" || c.since == lastCommit {
		return lastCommit, nil
	}
	printed, err := c.tree.run("merge-base", c.since, lastCommit)
	return strings.TrimSpace(printed), err
}

// changesUnder looks at the directory of the target: the target itself, or the one that holds it.
func changesUnder(target, since string) changes {
	info, err := os.Stat(target)
	if err == nil && !info.IsDir() {
		return changes{tree: worktree{dir: filepath.Dir(target)}, since: since}
	}
	return changes{tree: worktree{dir: target}, since: since}
}

// files returns the files modified, staged or not yet tracked, by their path under the directory.
func (c changes) files() ([]string, error) {
	base, err := c.base()
	if err != nil {
		return nil, err
	}
	tracked, err := c.tree.names("diff", "--name-only", "-z", "--relative", "--diff-filter=ACMR", base)
	if err != nil {
		return nil, err
	}
	untracked, err := c.tree.names("ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	names := slices.Concat(tracked, untracked)
	slices.Sort(names)
	return slices.Compact(names), nil
}

// worktree is a directory inside a Git working tree, where Git is run.
type worktree struct {
	dir string
}

// run runs one Git command in the directory and returns what it prints.
func (w worktree) run(arguments ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	command := exec.Command("git", append([]string{"-C", w.dir}, arguments...)...)
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("--diff needs a Git repository and a commit to compare with: %w", errors.Join(err, errors.New(strings.TrimSpace(stderr.String()))))
	}
	return stdout.String(), nil
}

// names runs one Git command that prints names, which it separates with a NUL byte.
func (w worktree) names(arguments ...string) ([]string, error) {
	printed, err := w.run(arguments...)
	if err != nil {
		return nil, err
	}
	names := strings.Split(strings.TrimRight(printed, "\x00"), "\x00")
	return slices.DeleteFunc(names, func(name string) bool { return name == "" }), nil
}

// under gives the path of a changed file as the audit reports it.
func (w worktree) under(name string) string {
	return filepath.Join(w.dir, filepath.FromSlash(name))
}

// crossesOutOfScope reports whether a changed file lies in a directory the audit never walks.
func crossesOutOfScope(name string) bool {
	directories := strings.Split(filepath.ToSlash(filepath.Dir(name)), "/")
	return slices.ContainsFunc(directories, func(directory string) bool {
		return directory != "." && isOutOfScope(directory)
	})
}

// changed lists the files to judge among the ones that changed since the last commit. Nothing
// changed is not an error: there is nothing new to judge.
func (c coverage) changed(target, since string) ([]string, error) {
	differing := changesUnder(target, since)
	names, err := differing.files()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, name := range names {
		files = append(files, c.changedFile(differing.tree, target, name)...)
	}
	return files, nil
}

// changedFile keeps a changed file the audit reads: an admitted file, inside the walked
// directories, and the target itself when the target is one file.
func (c coverage) changedFile(tree worktree, target, name string) []string {
	path := tree.under(name)
	if !c.admits(filepath.Base(name)) || crossesOutOfScope(name) || !tree.holds(target, path) {
		return nil
	}
	return []string{path}
}

// holds reports whether a changed file belongs to the target: any file under a directory, or
// the one file the target names.
func (w worktree) holds(target, path string) bool {
	return target == w.dir || filepath.Clean(target) == path
}

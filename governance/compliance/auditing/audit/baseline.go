package audit

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/compliance/auditing/charter"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

// judgeChange audits the whole target as it is now and as it was at the commit the change is
// counted from, under the same Charter, and reports only the Violations that were not there
// before. Judging everything on both sides is what lets a Violation be found wherever its cause
// is: a method added in one file can break a limit reported in another.
func (s Scope) judgeChange(terms *charter.Charter) (verdict.Verdict, error) {
	whole := s
	whole.Diff = s.Diff.whole()
	now, err := whole.judge(terms)
	if err != nil {
		return verdict.Verdict{}, err
	}
	differing := s.Diff.under(s.TargetPath)
	before, err := differing.violationsBefore(whole, terms)
	if err != nil {
		return verdict.Verdict{}, err
	}
	brought := before.missingFrom(differing.tree, now.Violations())
	return now.Retaining(brought), nil
}

// known counts the Violations of the audit of an earlier commit, each by the file it is in
// (under the audited directory), its axiom and its guidance. Lines are left out: they move when
// code is added above them.
type known map[string]int

func knownKey(root string, found verdict.Violation) string {
	path, err := filepath.Rel(root, found.At.Path)
	if err != nil {
		path = found.At.Path
	}
	return filepath.ToSlash(path) + "\x00" + found.Axiom + "\x00" + found.Guidance
}

// count records one Violation found under a root directory.
func (k known) count(root string, found verdict.Violation) {
	k[knownKey(root, found)]++
}

// outnumbers reports whether this count holds more Violations under a key than an earlier one.
func (k known) outnumbers(earlier known, key string) bool {
	return k[key] > earlier[key]
}

// missingFrom returns the Violations of today that the earlier audit did not have. When a file
// has more Violations under the same key than before, nothing tells the new ones from the old
// ones, so every Violation under that key is returned.
func (k known) missingFrom(tree worktree, today []verdict.Violation) []verdict.Violation {
	root := tree.dir
	now := known{}
	for _, found := range today {
		now.count(root, found)
	}
	return slices.DeleteFunc(slices.Clone(today), func(found verdict.Violation) bool {
		return !now.outnumbers(k, knownKey(root, found))
	})
}

// violationsBefore audits the target as it was at the commit the changes are counted from.
// A target that did not exist then, or could not be audited, had no Violation: all of today's
// are new.
func (c changes) violationsBefore(scope Scope, terms *charter.Charter) (known, error) {
	base, err := c.base()
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "strictly-base-")
	if err != nil {
		return nil, err
	}
	before, err := c.auditedAt(base, root, scope, terms)
	return before, errors.Join(err, os.RemoveAll(root))
}

// auditedAt writes the Go files of a commit under root, audits the target there and counts
// what it finds.
func (c changes) auditedAt(base, root string, scope Scope, terms *charter.Charter) (known, error) {
	before := known{}
	audited, err := c.restore(base, root, scope.TargetPath)
	if err != nil {
		return nil, err
	}
	scope.TargetPath = audited.target
	// A target that could not be audited then yields the empty Verdict: nothing was known before.
	was, _ := scope.judge(terms)
	for found := range was.AllViolations() {
		before.count(audited.dir, found)
	}
	return before, nil
}

// restored is where the target lies in the copy of an earlier commit.
type restored struct {
	dir    string // The directory that stands for the directory of the changes
	target string // The target itself: that directory, or one file in it
}

// restore writes the Go files of a commit under root and says where the target lies there.
func (c changes) restore(base, root, target string) (restored, error) {
	up, err := c.tree.run("rev-parse", "--show-cdup")
	if err != nil {
		return restored{}, err
	}
	prefix, err := c.tree.run("rev-parse", "--show-prefix")
	if err != nil {
		return restored{}, err
	}
	top := worktree{dir: filepath.Join(c.tree.dir, strings.TrimSpace(up))}
	if err := top.archive(base, root); err != nil {
		return restored{}, err
	}
	dir := filepath.Join(root, filepath.FromSlash(strings.TrimSpace(prefix)))
	if c.tree.holds(target, target) {
		return restored{dir: dir, target: dir}, nil
	}
	return restored{dir: dir, target: filepath.Join(dir, filepath.Base(target))}, nil
}

// archive streams the tree of a commit out of Git and writes what an audit reads under root.
func (w worktree) archive(base, root string) error {
	var stderr bytes.Buffer
	command := exec.Command("git", "-C", w.dir, "archive", "--format=tar", base)
	command.Stderr = &stderr
	stream, err := command.StdoutPipe()
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return err
	}
	unpacked := unpack(tar.NewReader(stream), root)
	if err := command.Wait(); err != nil {
		return errors.Join(err, errors.New(strings.TrimSpace(stderr.String())))
	}
	return unpacked
}

// unpack writes the entries of an archive that an audit reads: Go source and the module file.
func unpack(archive *tar.Reader, root string) error {
	more, err := unpackNext(archive, root)
	for more && err == nil {
		more, err = unpackNext(archive, root)
	}
	return err
}

// unpackNext writes the next entry of the archive and reports whether there may be another.
func unpackNext(archive *tar.Reader, root string) (bool, error) {
	entry, err := archive.Next()
	if errors.Is(err, io.EOF) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, write(archive, root, entry)
}

// write stores one entry under root, when it is a file an audit reads and its name stays inside root.
func write(content io.Reader, root string, entry *tar.Header) error {
	name := filepath.FromSlash(entry.Name)
	if entry.Typeflag != tar.TypeReg || !isRead(filepath.Base(name)) || !filepath.IsLocal(name) {
		return nil
	}
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	return errors.Join(err, file.Close())
}

// isRead reports whether an audit reads a file of this name: Go source, tests included, and the
// file that names the module.
func isRead(name string) bool {
	return golang.IsSource(name) || golang.IsTest(name) || name == "go.mod"
}

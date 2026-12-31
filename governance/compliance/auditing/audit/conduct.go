// Package audit conducts an Audit: it inspects a target, judges it against the enabled
// axioms and issues the Verdict.
package audit

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
	"github.com/diurnel/strictly/governance/compliance/auditing/charter"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

// Scope is what an Audit is asked to judge: a path, optionally an explicit choice of axioms,
// optionally only what changed since a commit, and the severity from which a Violation rejects.
type Scope struct {
	TargetPath string
	Axioms     Axioms
	Diff       Diff
	FailOn     verdict.Severity // The mildest severity that rejects; the zero value fails on errors only
}

// ErrNothingEnforced is the error of an audit under which no axiom is enforced: it reads no file,
// as there is nothing to judge it with, and issues no Verdict.
var ErrNothingEnforced = errors.New("no axiom is enabled: nothing can be judged")

// Conduct walks the target scope (file, directory, or repository) and issues a Verdict.
// The Charter found for the target decides which axioms apply and how strictly;
// an explicit axiom selection in the Scope adds to it.
//
// A file that cannot be read or parsed does not stop the audit: it is reported as an Omission,
// and the Verdict is not an approval.
func Conduct(scope Scope) (verdict.Verdict, error) {
	if err := scope.recognize(); err != nil {
		return verdict.Verdict{}, err
	}
	terms, err := charter.Discover(scope.TargetPath)
	if err != nil {
		return verdict.Verdict{}, err
	}
	return scope.judgeUnder(&terms)
}

// recognize rejects a Scope whose explicit choice of axioms names no axiom.
func (s Scope) recognize() error {
	return s.Axioms.recognize()
}

// judgeUnder audits the Scope under the terms of a Charter: what it names, or, when it asks for
// the new Violations only, the whole target before and after the change. When no axiom is
// enforced it reads nothing and compares nothing, whatever the Diff asks.
func (s Scope) judgeUnder(terms *charter.Charter) (verdict.Verdict, error) {
	if !s.Axioms.enforcesAny(terms) {
		return verdict.Verdict{}, ErrNothingEnforced
	}
	if s.Diff.NewOnly {
		return s.judgeChange(terms)
	}
	return s.judge(terms)
}

// judge audits what the Scope names under the terms of a Charter.
func (s Scope) judge(terms *charter.Charter) (verdict.Verdict, error) {
	enforced := s.Axioms.enforcing(terms)
	covered := coverage{admission: terms.Admission(enforced)}
	files, err := s.Diff.files(covered, s.TargetPath)
	if err != nil {
		return verdict.Verdict{}, err
	}
	custody, err := terms.Custody()
	if err != nil {
		return verdict.Verdict{}, err
	}

	axioms := newDocket(jurisdiction{enforced: enforced, terms: terms}, terms, custody)
	heard := axioms.inspect(files)
	if len(files) > 0 && heard.judgedNothing() {
		return verdict.Verdict{}, fmt.Errorf("nothing to inspect in %s: every Go file found is generated", s.TargetPath)
	}
	inspected := heard.sources()

	acrossProject, unread, err := axioms.judgeAcross(inspected, terms.DedicatedTypes(), covered)
	if err != nil {
		return verdict.Verdict{}, err
	}
	violations := graded(append(heard.violations(), acrossProject...), terms)
	omissions := append(heard.omissions(), unread...)

	slices.SortFunc(violations, byLocation)
	return verdict.Issue(len(inspected), violations, distinct(omissions)).FailingAt(s.FailOn), nil
}

// graded gives every Violation the severity its axiom has under the terms of a Charter.
func graded(found []verdict.Violation, terms *charter.Charter) []verdict.Violation {
	for i := range found {
		found[i].Severity = terms.Severity(found[i].Axiom)
	}
	return found
}

// distinct sorts the omissions by path and keeps one per file: a target file that could not be
// inspected is met again when its package is read to assemble the Project.
func distinct(omissions []verdict.Omission) []verdict.Omission {
	slices.SortStableFunc(omissions, func(a, b verdict.Omission) int {
		return cmp.Compare(absolute(a.Path), absolute(b.Path))
	})
	return slices.CompactFunc(omissions, func(a, b verdict.Omission) bool {
		return absolute(a.Path) == absolute(b.Path)
	})
}

// absolute lets a path written relative to the working directory match the same file found
// through its package directory.
func absolute(path string) string {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return resolved
}

// coverageUnder is which files of the project the audit of the Scope reads under the terms of a
// Charter.
func (s Scope) coverageUnder(terms *charter.Charter) coverage {
	return coverage{admission: terms.Admission(s.Axioms.enforcing(terms))}
}

// coverage is which files of the project an audit reads, as the Charter of the audit admits them
// for the axioms it enforces.
type coverage struct {
	admission charter.Admission
}

// admits reports whether a file name is one the audit reads.
func (c coverage) admits(name string) bool {
	return c.admission.Admits(kindOf(name))
}

// kindOf tells what a file is to the audit by its name.
func kindOf(name string) charter.Kind {
	if golang.IsSource(name) {
		return charter.Source
	}
	if golang.IsTest(name) {
		return charter.Test
	}
	return charter.Unread
}

// discover lists the files to judge under root. A target that holds none is an error: an audit
// that judged nothing must not read as an approval of a mistyped path.
func (c coverage) discover(root string) ([]string, error) {
	files, err := c.walk(root)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("nothing to inspect in %s: %s", root, c.admission.Sought())
	}
	return files, nil
}

// walk lists the admitted files under root. Like the Go tool, it leaves out directories that
// hold no code of the project: vendored and generated trees, test fixtures, and any directory
// whose name starts with a dot or an underscore. The root itself is always walked.
func (c coverage) walk(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return enterDirectory(root, path, d.Name())
		}
		if c.admits(d.Name()) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func enterDirectory(root, path, name string) error {
	if path != root && isOutOfScope(name) {
		return filepath.SkipDir
	}
	return nil
}

func isOutOfScope(directory string) bool {
	switch directory {
	case "vendor", "node_modules", "bin", "testdata":
		return true
	}
	return strings.HasPrefix(directory, ".") || strings.HasPrefix(directory, "_")
}

// Selection is an explicit choice of axioms to add to the ones the Charter enables, each named
// by its id, by a whole category (e.g. calisthenics) or all at once (all).
type Selection []string

// everything is the selection that names every axiom, the opt-in ones included.
const everything = "all"

// recognize rejects a selection that names no axiom. A mistyped id would otherwise add nothing,
// and the audit would run without the axiom its reader asked for.
func (s Selection) recognize() error {
	known := catalog.AvailableAxioms()
	unknown := slices.IndexFunc(s, func(selected string) bool {
		return selected != everything && !slices.Contains(known, selected) && !isCategory(selected)
	})
	if unknown < 0 {
		return nil
	}
	return fmt.Errorf("unknown axiom %q (run `strictly axioms` to list them)", s[unknown])
}

// isCategory reports whether a selection names a whole category of axioms (e.g. calisthenics).
func isCategory(selected string) bool {
	return slices.ContainsFunc(catalog.AvailableAxioms(), func(id string) bool {
		return strings.HasPrefix(id, selected+"/")
	})
}

// selects reports whether the Selection names an axiom: by its id, by its category, or by
// naming every axiom.
func (s Selection) selects(axiom string) bool {
	category, _, _ := strings.Cut(axiom, "/")
	return slices.Contains(s, axiom) || slices.Contains(s, category) || slices.Contains(s, everything)
}

// Axioms is the explicit choice of axioms a Scope makes on top of the Charter: some to add to the
// ones it enables, or the only ones to enforce.
type Axioms struct {
	Enabled Selection // Added to the axioms the Charter enables
	Only    Selection // When not empty, the audit enforces these axioms and no other
}

// recognize rejects a choice that names no axiom, or that both adds axioms and replaces them.
func (a Axioms) recognize() error {
	if len(a.Enabled) > 0 && len(a.Only) > 0 {
		return errors.New("--axioms adds to the configured axioms and --only replaces them: use one of them")
	}
	return errors.Join(a.Enabled.recognize(), a.Only.recognize())
}

// enforcing decides which axioms an audit enforces: the ones the Charter enables, plus the ones
// the explicit selection adds. A selection never takes an axiom away. An exclusive selection
// (Only) replaces all of that: the audit enforces what it names and nothing else.
func (a Axioms) enforcing(terms *charter.Charter) func(string) bool {
	if len(a.Only) > 0 {
		return a.Only.selects
	}
	return func(axiom string) bool {
		return a.Enabled.selects(axiom) || terms.Enables(axiom)
	}
}

// enforcesAny reports whether an audit under the terms of a Charter enforces at least one axiom.
func (a Axioms) enforcesAny(terms *charter.Charter) bool {
	return slices.ContainsFunc(catalog.AvailableAxioms(), a.enforcing(terms))
}

func byLocation(first, second verdict.Violation) int {
	return cmp.Or(
		cmp.Compare(first.At.Path, second.At.Path),
		cmp.Compare(first.At.Line, second.At.Line),
		cmp.Compare(first.At.Column, second.At.Column),
		cmp.Compare(first.Axiom, second.Axiom),
	)
}

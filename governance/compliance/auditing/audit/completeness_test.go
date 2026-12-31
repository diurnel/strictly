package audit_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

// judge audits target and fails the test when the audit itself cannot run.
// inspects reports whether a Verdict says it inspected this many files.
func inspects(judgment verdict.Verdict, files int) bool {
	return strings.Contains(judgment.Summary(0), fmt.Sprintf(" %d artifact", files))
}

func judge(t *testing.T, root, target string, axioms ...string) verdict.Verdict {
	t.Helper()
	judgment, err := audit.Conduct(audit.Scope{TargetPath: filepath.Join(root, filepath.FromSlash(target)), Axioms: audit.Axioms{Enabled: axioms}})
	if err != nil {
		t.Fatalf("unexpected audit error: %v", err)
	}
	return judgment
}

// named reports whether a violation belongs to one of the axioms a test asked about, each given
// by id or by category. A test that names none asks about every axiom.
func named(axioms []string, axiom string) bool {
	category, _, _ := strings.Cut(axiom, "/")
	return len(axioms) == 0 || slices.Contains(axioms, axiom) || slices.Contains(axioms, category) || slices.Contains(axioms, "all")
}

// found renders each violation of the named axioms as "file:line axiom". Naming an axiom also
// adds it to the audit, so an opt-in axiom is judged when a test names it.
func found(t *testing.T, root, target string, axioms ...string) []string {
	t.Helper()
	violations := judge(t, root, target, axioms...).Violations()
	rendered := make([]string, 0, len(violations))
	for _, v := range violations {
		rendered = append(rendered, namedLineOf(root, v, axioms)...)
	}
	return rendered
}

// namedLineOf renders a violation of the named axioms as "file:line axiom", and any other
// violation as nothing.
func namedLineOf(root string, violation verdict.Violation, axioms []string) []string {
	if !named(axioms, violation.Axiom) {
		return nil
	}
	rel, _ := filepath.Rel(root, violation.At.Path)
	return []string{fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), violation.At.Line, violation.Axiom)}
}

func TestConduct_ReportsFilesThatCouldNotBeInspected(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod":         goMod,
		"cart/cart.go":   cartSource,
		"cart/broken.go": "package cart\n\nfunc Broken( {\n",
		"clean/clean.go": "package clean\n\nfunc Clean() {}\n",
	})
	omitted := func(judgment verdict.Verdict) []string {
		rendered := make([]string, 0, len(judgment.Omissions()))
		for _, omission := range judgment.Omissions() {
			rel, _ := filepath.Rel(root, omission.Path)
			rendered = append(rendered, filepath.ToSlash(rel))
		}
		return rendered
	}

	t.Run("a file that does not parse is an omission, reported once, and is not counted as inspected", func(t *testing.T) {
		judgment := judge(t, root, ".")
		if got := omitted(judgment); fmt.Sprint(got) != "[cart/broken.go]" {
			t.Fatalf("got omissions %v, want [cart/broken.go]", got)
		}
		if judgment.Omissions()[0].Reason == "" {
			t.Error("an omission must say why the file was not inspected")
		}
		if !inspects(judgment, 2) {
			t.Errorf("got %q, want 2 inspected", judgment.Summary(0))
		}
		if judgment.IsComplete() || judgment.IsApproved() || !judgment.IsRejected() {
			t.Errorf("got complete=%v approved=%v rejected=%v, want an incomplete rejection",
				judgment.IsComplete(), judgment.IsApproved(), judgment.IsRejected())
		}
	})

	t.Run("an audit that found nothing but left a file out is not an approval", func(t *testing.T) {
		judgment := judge(t, root, "cart/broken.go")
		if judgment.IsApproved() || judgment.IsRejected() || !inspects(judgment, 0) {
			t.Errorf("got approved=%v rejected=%v and %q, want neither with nothing inspected",
				judgment.IsApproved(), judgment.IsRejected(), judgment.Summary(0))
		}
	})

	t.Run("a file of the package that is needed to resolve types is an omission too", func(t *testing.T) {
		judgment := judge(t, root, "cart/cart.go")
		if got := omitted(judgment); fmt.Sprint(got) != "[cart/broken.go]" {
			t.Fatalf("got omissions %v, want [cart/broken.go]", got)
		}
	})

	t.Run("a target without the broken file is complete", func(t *testing.T) {
		if judgment := judge(t, root, "clean"); !judgment.IsApproved() {
			t.Errorf("got violations %v and omissions %v, want an approval", judgment.Violations(), judgment.Omissions())
		}
	})
}

func TestConduct_LeavesOutDirectoriesThatHoldNoProjectCode(t *testing.T) {
	broken := "package x\n\nfunc Broken( {\n"
	root := project(t, map[string]string{
		"go.mod":                 goMod,
		"clean/clean.go":         "package clean\n\nfunc Clean() {}\n",
		"clean/testdata/bad.go":  broken,
		"vendor/lib/bad.go":      broken,
		"node_modules/pkg/a.go":  broken,
		".cache/bad.go":          broken,
		"_drafts/bad.go":         broken,
		"clean/fixtures/cart.go": cartSource,
	})

	t.Run("fixtures, vendored trees and hidden directories are not walked", func(t *testing.T) {
		judgment := judge(t, root, ".")
		if !judgment.IsComplete() || !inspects(judgment, 2) {
			t.Errorf("got %q and omissions %v, want 2 inspected and none omitted",
				judgment.Summary(0), judgment.Omissions())
		}
	})

	t.Run("a directory given as the target is always walked", func(t *testing.T) {
		if judgment := judge(t, root, "_drafts"); judgment.IsComplete() {
			t.Error("the explicit target must be inspected, and its broken file reported")
		}
	})
}

// moveSource declares a method of the cart whose two parameters share a primitive: the example
// that calisthenics/wrap-primitives reports once it is switched on.
const moveSource = "package cart\n\nfunc (c *Cart) Move(from, to string) {}\n"

// assertUnknownAxiom checks that the audit of root rejects a selection of collections and selected
// as naming an unknown axiom.
func assertUnknownAxiom(t *testing.T, root, selected string) {
	t.Helper()
	_, err := audit.Conduct(audit.Scope{TargetPath: root, Axioms: audit.Axioms{Enabled: []string{collections.Axiom, selected}}})
	if err == nil || !strings.Contains(err.Error(), "unknown axiom") {
		t.Errorf("selection %q: got error %v, want an unknown axiom error", selected, err)
	}
}

func TestConduct_RejectsASelectionThatNamesNoAxiom(t *testing.T) {
	root := project(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, "cart/move.go": moveSource})

	for _, selected := range []string{"calisthenics/first-class-colections", "demeter/", "nonsense"} {
		assertUnknownAxiom(t, root, selected)
	}

	t.Run("a category names every axiom under it", func(t *testing.T) {
		assertViolations(t, found(t, root, ".", "demeter"))
		assertViolations(t, found(t, root, ".", "calisthenics"),
			"cart/cart.go:11 calisthenics/first-class-collections",
			"cart/move.go:3 calisthenics/wrap-primitives",
			"cart/move.go:3 calisthenics/wrap-primitives",
		)
	})
}

// every renders each violation of an audit of the whole project as "file:line axiom", whatever
// the axiom.
func every(t *testing.T, root string, axioms ...string) []string {
	t.Helper()
	violations := judge(t, root, ".", axioms...).Violations()
	rendered := make([]string, 0, len(violations))
	for _, v := range violations {
		rel, _ := filepath.Rel(root, v.At.Path)
		rendered = append(rendered, fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), v.At.Line, v.Axiom))
	}
	return rendered
}

func TestConduct_ASelectionAddsToTheAxiomsOfTheCharter(t *testing.T) {
	files := map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, "cart/move.go": moveSource}
	collected := "cart/cart.go:11 calisthenics/first-class-collections"

	t.Run("opt-in axioms stay off until something asks for them", func(t *testing.T) {
		assertViolations(t, every(t, project(t, files)), collected)
	})

	t.Run("naming an axiom adds it and takes nothing away", func(t *testing.T) {
		assertViolations(t, every(t, project(t, files), "calisthenics/max-instance-variables"),
			collected,
		)
		assertViolations(t, every(t, project(t, files), "calisthenics/wrap-primitives"),
			collected,
			"cart/move.go:3 calisthenics/wrap-primitives",
			"cart/move.go:3 calisthenics/wrap-primitives",
		)
	})

	t.Run("all adds every opt-in axiom", func(t *testing.T) {
		assertViolations(t, every(t, project(t, files), "all"),
			collected,
			"cart/move.go:3 calisthenics/wrap-primitives",
			"cart/move.go:3 calisthenics/wrap-primitives",
		)
	})

	t.Run("an exclusive selection enforces what it names and nothing else", func(t *testing.T) {
		only := func(axioms ...string) []string {
			judgment, err := audit.Conduct(audit.Scope{TargetPath: project(t, files), Axioms: audit.Axioms{Only: axioms}})
			if err != nil {
				t.Fatalf("unexpected audit error: %v", err)
			}
			rendered := make([]string, 0, judgment.ViolationCount())
			for _, v := range judgment.Violations() {
				rendered = append(rendered, v.Axiom)
			}
			return rendered
		}
		assertViolations(t, only("calisthenics/wrap-primitives"), "calisthenics/wrap-primitives", "calisthenics/wrap-primitives")
		assertViolations(t, only("demeter"))
		_, err := audit.Conduct(audit.Scope{TargetPath: project(t, files), Axioms: audit.Axioms{Only: []string{"demeter"}, Enabled: []string{"all"}}})
		if err == nil || !strings.Contains(err.Error(), "use one of them") {
			t.Errorf("got error %v, want the audit to refuse both selections at once", err)
		}
	})

	t.Run("the charter switches an opt-in axiom on and a default one off; a selection brings it back", func(t *testing.T) {
		files[".strictly.yaml"] = `axioms:
  calisthenics/first-class-collections:
    enabled: false
  calisthenics/wrap-primitives:
    enabled: true
`
		root := project(t, files)
		assertViolations(t, every(t, root),
			"cart/move.go:3 calisthenics/wrap-primitives",
			"cart/move.go:3 calisthenics/wrap-primitives",
		)
		assertViolations(t, every(t, root, "calisthenics/first-class-collections"),
			collected,
			"cart/move.go:3 calisthenics/wrap-primitives",
			"cart/move.go:3 calisthenics/wrap-primitives",
		)
	})
}

func TestConduct_RefusesATargetWithNothingToInspect(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod":              goMod,
		"docs/README.md":      "# nothing here\n",
		"onlytests/a_test.go": "package onlytests\n",
		"vendor/lib/lib.go":   "package lib\n",
	})
	for _, target := range []string{"docs", "docs/README.md", "onlytests", "."} {
		assertNothingToInspect(t, root, target)
	}
}

// assertNothingToInspect checks that the audit refuses target, under root, as holding no Go file.
func assertNothingToInspect(t *testing.T, root, target string) {
	t.Helper()
	_, err := audit.Conduct(audit.Scope{TargetPath: filepath.Join(root, filepath.FromSlash(target))})
	if err == nil || !strings.Contains(err.Error(), "nothing to inspect") {
		t.Errorf("%s: got error %v, want the audit to refuse a target with no Go file", target, err)
	}
}

// A test file that declares, in the external test package, a type named like the one it tests.
const ledgerTestSource = `package ledger_test

type Ledger struct {
	name  string
	lines []string
}

func (l *Ledger) add(line string) { l.lines = append(l.lines, line) }
`

func TestConduct_JudgesTestFilesOnlyWhenTheCharterAsks(t *testing.T) {
	files := map[string]string{
		"go.mod":                goMod,
		"ledger/ledger.go":      ledgerSource,
		"ledger/ledger_test.go": ledgerTestSource,
	}

	t.Run("test files are left out by default", func(t *testing.T) {
		judgment := judge(t, project(t, files), ".")
		if !judgment.IsApproved() || !inspects(judgment, 1) {
			t.Errorf("got %q and %v, want the one source file approved",
				judgment.Summary(0), judgment.Violations())
		}
	})

	t.Run("tests: true judges them, each test package on its own", func(t *testing.T) {
		files[".strictly.yaml"] = "tests: true\n"
		root := project(t, files)
		assertViolations(t, guided(t, root, ".", collections.Axiom),
			"ledger/ledger_test.go:8 collection 'Ledger.lines' is mutated in 'add'",
		)
		if judgment := judge(t, root, "."); !inspects(judgment, 2) {
			t.Errorf("got %q, want the source file and its test inspected", judgment.Summary(0))
		}
	})
}

// A generated file that breaks an axiom and declares a type the hand-written code uses.
const generatedSource = `// Code generated by protoc-gen-go. DO NOT EDIT.

package ledger

type Batch struct {
	name  string
	lines []string
}

func (b *Batch) Add(line string) { b.lines = append(b.lines, line) }
`

func TestConduct_DoesNotJudgeGeneratedFiles(t *testing.T) {
	t.Run("a generated file is not judged, and its types are still known", func(t *testing.T) {
		root := project(t, map[string]string{
			"go.mod":             goMod,
			"ledger/ledger.go":   ledgerSource,
			"ledger/batch.pb.go": generatedSource,
			"ledger/flush.go":    "package ledger\n\nfunc Flush(b *Batch) { b.lines = nil; clear(b.lines) }\n",
			"ledger/mention.go":  "package ledger\n\n// The marker is: Code generated by hand. DO NOT EDIT.\nfunc Mention() {}\n",
			"ledger/late.go":     "package ledger\n\n// Code generated after the clause. DO NOT EDIT.\n",
		})
		judgment := judge(t, root, ".")
		if !inspects(judgment, 4) || !judgment.IsComplete() {
			t.Errorf("got %q, want the four hand-written files inspected", judgment.Summary(0))
		}
		assertViolations(t, guided(t, root, ".", collections.Axiom),
			"ledger/flush.go:3 collection 'Batch.lines' is mutated in 'Flush'",
		)
	})

	t.Run("a target that holds only generated files has nothing to inspect", func(t *testing.T) {
		root := project(t, map[string]string{"go.mod": goMod, "ledger/batch.pb.go": generatedSource})
		_, err := audit.Conduct(audit.Scope{TargetPath: root})
		if err == nil || !strings.Contains(err.Error(), "generated") {
			t.Errorf("got error %v, want the audit to say that every file is generated", err)
		}
	})
}

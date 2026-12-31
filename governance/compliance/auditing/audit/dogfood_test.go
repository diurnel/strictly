package audit_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/indentation"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/naming"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/primitives"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/size"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/state"
	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
	"github.com/diurnel/strictly/governance/compliance/auditing/charter"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

// strictlyRoot is the root of Strictly's repository, where its .strictly.yaml lies.
func strictlyRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// Strictly must pass its own axioms: a guardrail that breaks the rules it enforces has no standing.
func TestConduct_StrictlyApprovesItself(t *testing.T) {
	root := strictlyRoot(t)

	judgment, err := audit.Conduct(audit.Scope{TargetPath: root})
	if err != nil {
		t.Fatalf("auditing Strictly itself: %v", err)
	}
	if inspects(judgment, 0) {
		t.Fatalf("no artifacts inspected under %s", root)
	}
	for _, omission := range judgment.Omissions() {
		t.Errorf("%s was not inspected: %s", omission.Path, omission.Reason)
	}
	for _, violation := range judgment.Violations() {
		t.Errorf("%s:%d %s: %s", violation.At.Path, violation.At.Line, violation.Axiom, violation.Guidance)
	}
}

// Strictly's self-audit reads its own test files: this file is one of them, so it is inspected
// whenever Strictly's charter judges test files, whatever other test files the tree holds.
func TestConduct_StrictlyJudgesItsTests(t *testing.T) {
	t.Run("SELF-07 Strictly approves itself with 0 violations and inspects its own test files", func(t *testing.T) {
		root := strictlyRoot(t)
		judgment, err := audit.Conduct(audit.Scope{TargetPath: root})
		if err != nil {
			t.Fatalf("auditing Strictly itself: %v", err)
		}
		if !judgment.IsApproved() || judgment.ViolationCount() != 0 {
			t.Errorf("got %q, want an approval with 0 violations", judgment.Summary(0))
		}
		self, err := filepath.Abs("dogfood_test.go")
		if err != nil {
			t.Fatal(err)
		}
		alone, err := audit.Conduct(audit.Scope{TargetPath: self})
		if err != nil {
			t.Fatalf("auditing %s under Strictly's charter: %v", self, err)
		}
		if !inspects(alone, 1) || !alone.IsApproved() || alone.ViolationCount() != 0 {
			t.Errorf("%s: got %q, want 1 artifact approved with 0 violations", self, alone.Summary(0))
		}
	})
}

// longType declares a type whose method alone holds 102 lines of code.
func longType() string {
	return "package tally\n\ntype Tally struct {\n\tcount int\n}\n\nfunc (tally *Tally) Grow() {\n" +
		strings.Repeat("\ttally.count++\n", 100) + "}\n"
}

// Strictly holds itself to calisthenics/small-entities with the defaults the axiom ships, as an
// error, through the .strictly.yaml at the root of the repository.
func TestConduct_StrictlyHoldsItselfToSmallEntities(t *testing.T) {
	root := strictlyRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, charter.FileName))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("SELF-01 Strictly's charter rejects a type above 100 lines of code as a small-entities error", func(t *testing.T) {
		terms, err := charter.Discover(root)
		if err != nil {
			t.Fatalf("discovering Strictly's charter: %v", err)
		}
		if !terms.Enables(size.Axiom) {
			t.Fatalf("the charter at %s does not enable %s", root, size.Axiom)
		}
		target := project(t, map[string]string{"go.mod": goMod, charter.FileName: string(raw), "tally/tally.go": longType()})
		judgment, err := audit.Conduct(audit.Scope{TargetPath: target})
		if err != nil {
			t.Fatalf("auditing a long type under Strictly's charter: %v", err)
		}
		var reported []verdict.Severity
		for violation := range judgment.AllViolations() {
			reported = append(reported, severityOf(violation, size.Axiom)...)
		}
		if len(reported) != 1 || reported[0] != verdict.Error {
			t.Errorf("got %s violations with severities %v, want exactly one error", size.Axiom, reported)
		}
	})

	t.Run("SELF-02 Strictly's .strictly.yaml enables small-entities as an error with no limits of its own", func(t *testing.T) {
		var written struct {
			Axioms map[string]map[string]any `yaml:"axioms"`
		}
		if err := yaml.Unmarshal(raw, &written); err != nil {
			t.Fatal(err)
		}
		entry, found := written.Axioms[size.Axiom]
		if !found {
			t.Fatalf("%s has no entry for %s", charter.FileName, size.Axiom)
		}
		if entry["enabled"] != true || entry["severity"] != "error" {
			t.Errorf("%s: got enabled %v and severity %v, want true and error", size.Axiom, entry["enabled"], entry["severity"])
		}
		for _, parameter := range []string{"max_lines", "max_files"} {
			assertUnset(t, entry, parameter)
		}
	})
}

// severityOf gives the severity of a violation of the axiom, and nothing for a violation of
// another axiom.
func severityOf(violation verdict.Violation, axiom string) []verdict.Severity {
	if violation.Axiom == axiom {
		return []verdict.Severity{violation.Severity}
	}
	return nil
}

// assertUnset checks that the small-entities entry sets no value for the parameter.
func assertUnset(t *testing.T, entry map[string]any, parameter string) {
	t.Helper()
	if value, set := entry[parameter]; set {
		t.Errorf("%s sets %s to %v; Strictly holds itself to the default", size.Axiom, parameter, value)
	}
}

// Strictly holds itself to calisthenics/wrap-primitives, as an error, through the .strictly.yaml at
// the root of the repository.
func TestConduct_StrictlyHoldsItselfToWrapPrimitives(t *testing.T) {
	root := strictlyRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, charter.FileName))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("SELF-01 Strictly's charter rejects two parameters sharing a primitive as a wrap-primitives error", func(t *testing.T) {
		terms, err := charter.Discover(root)
		if err != nil {
			t.Fatalf("discovering Strictly's charter: %v", err)
		}
		if !terms.Enables(primitives.Axiom) {
			t.Fatalf("the charter at %s does not enable %s", root, primitives.Axiom)
		}
		target := project(t, map[string]string{
			"go.mod": goMod, charter.FileName: string(raw), "ledger/ledger.go": "package ledger\n\nfunc Transfer(from, to string) {}\n",
		})
		judgment, err := audit.Conduct(audit.Scope{TargetPath: target})
		if err != nil {
			t.Fatalf("auditing a repeated primitive parameter under Strictly's charter: %v", err)
		}
		var reported []verdict.Severity
		for violation := range judgment.AllViolations() {
			reported = append(reported, severityOf(violation, primitives.Axiom)...)
		}
		if len(reported) != 2 || reported[0] != verdict.Error || reported[1] != verdict.Error {
			t.Errorf("got %s violations with severities %v, want exactly two errors", primitives.Axiom, reported)
		}
	})

	t.Run("SELF-02 Strictly's .strictly.yaml enables wrap-primitives as an error", func(t *testing.T) {
		var written struct {
			Axioms map[string]map[string]any `yaml:"axioms"`
		}
		if err := yaml.Unmarshal(raw, &written); err != nil {
			t.Fatal(err)
		}
		entry, found := written.Axioms[primitives.Axiom]
		if !found {
			t.Fatalf("%s has no entry for %s", charter.FileName, primitives.Axiom)
		}
		if entry["enabled"] != true || entry["severity"] != "error" {
			t.Errorf("%s: got enabled %v and severity %v, want true and error", primitives.Axiom, entry["enabled"], entry["severity"])
		}
	})
}

// productionGrades is every axiom Strictly's .strictly.yaml enforced on 36c8144, before its tests
// were judged, with the severity it held there. The values are copied by hand from that file and
// the default_severity of each specification, not read from Git history when the test runs, so
// the test holds on any clone.
func productionGrades() map[string]verdict.Severity {
	return map[string]verdict.Severity{
		trust.Axiom:                            verdict.Error,
		indentation.Axiom:                      verdict.Error,
		"calisthenics/no-else":                 verdict.Error,
		"calisthenics/first-class-collections": verdict.Error,
		"calisthenics/no-getters-setters":      verdict.Error,
		naming.Axiom:                           verdict.Error,
		state.Axiom:                            verdict.Error,
		size.Axiom:                             verdict.Error,
		primitives.Axiom:                       verdict.Error,
	}
}

// strictlyCharter discovers the Charter at the root of Strictly's repository.
func strictlyCharter(t *testing.T) charter.Charter {
	t.Helper()
	root := strictlyRoot(t)
	terms, err := charter.Discover(root)
	if err != nil {
		t.Fatalf("discovering Strictly's charter at %s: %v", root, err)
	}
	return terms
}

// assertJudgesTests checks that the axiom judges test files under the charter.
func assertJudgesTests(t *testing.T, terms *charter.Charter, axiom string) {
	t.Helper()
	if !terms.JudgesTests(axiom) {
		t.Errorf("%s does not judge test files under Strictly's charter", axiom)
	}
}

// assertLeavesTestsToTheTop checks that the entry of an axiom sets no `tests` of its own.
func assertLeavesTestsToTheTop(t *testing.T, axiom string, entry map[string]any) {
	t.Helper()
	if value, set := entry["tests"]; set {
		t.Errorf("%s sets tests: %v under %s; Strictly sets tests only at the top", charter.FileName, value, axiom)
	}
}

// Strictly judges its tests through the top `tests: true` of its .strictly.yaml, and no axiom
// sets a `tests` of its own.
func TestConduct_StrictlyJudgesTestsFromTheTop(t *testing.T) {
	t.Run("SELF-01 the top tests: true judges tests for every axiom that sets none", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(strictlyRoot(t), charter.FileName))
		if err != nil {
			t.Fatal(err)
		}
		var written struct {
			Tests  *bool                     `yaml:"tests"`
			Axioms map[string]map[string]any `yaml:"axioms"`
		}
		if err := yaml.Unmarshal(raw, &written); err != nil {
			t.Fatal(err)
		}
		if written.Tests == nil || !*written.Tests {
			t.Fatalf("%s does not set tests: true at the top", charter.FileName)
		}
		terms := strictlyCharter(t)
		for _, axiom := range catalog.AvailableAxioms() {
			assertLeavesTestsToTheTop(t, axiom, written.Axioms[axiom])
			assertJudgesTests(t, &terms, axiom)
		}
	})
}

// assertKeeps checks that the charter still enforces the axiom, judges test files with it, and
// grades it as on 36c8144.
func assertKeeps(t *testing.T, terms *charter.Charter, axiom string, severity verdict.Severity) {
	t.Helper()
	if !terms.Enables(axiom) {
		t.Errorf("%s is disabled; on 36c8144 Strictly enforced it", axiom)
	}
	assertJudgesTests(t, terms, axiom)
	if got := terms.Severity(axiom); got != severity {
		t.Errorf("%s: got severity %s, want %s as on 36c8144", axiom, got, severity)
	}
}

// assertJudgesTestsWhenEnforced checks that an axiom the charter enforces judges test files.
func assertJudgesTestsWhenEnforced(t *testing.T, terms *charter.Charter, axiom string) {
	t.Helper()
	if terms.Enables(axiom) {
		assertJudgesTests(t, terms, axiom)
	}
}

// Judging its tests does not loosen Strictly's charter: every limit, severity and axiom it held on
// 36c8144 stands, and no axiom leaves tests out.
func TestConduct_StrictlyKeepsItsCharterForTests(t *testing.T) {
	t.Run("SELF-02 no axiom sets tests: false, and limits, severities and enabled axioms are those of 36c8144", func(t *testing.T) {
		terms := strictlyCharter(t)
		for _, axiom := range catalog.AvailableAxioms() {
			assertJudgesTestsWhenEnforced(t, &terms, axiom)
		}
		for axiom, severity := range productionGrades() {
			assertKeeps(t, &terms, axiom, severity)
		}
		// The limits of 36c8144: max_fields 5, the small-entities defaults, every max_depth at 1.
		if terms.FieldLimit() != state.Allow(5) {
			t.Errorf("%s: the field limit is not max_fields 5", state.Axiom)
		}
		if terms.SizeLimit() != size.Allow(size.Maximums{Lines: size.DefaultLines, Files: size.DefaultFiles}) {
			t.Errorf("%s: the limits are not the defaults of %d lines and %d files", size.Axiom, size.DefaultLines, size.DefaultFiles)
		}
		if terms.Ceiling() != indentation.Enforce(1) {
			t.Errorf("%s: max_depth is not 1", indentation.Axiom)
		}
		if terms.Boundary() != trust.Establish(1, true) {
			t.Errorf("%s: max_depth is not 1", trust.Axiom)
		}
	})
}

// twinBreach is a function that breaks calisthenics/no-else and calisthenics/wrap-primitives,
// under the name given, which is exported so that wrap-primitives reads it.
func twinBreach(name string) string {
	return "package ledger\n\nfunc " + name + "(from, to string) {\n\tif from == to {\n\t\treturn\n\t} else {\n\t\treturn\n\t}\n}\n"
}

// gradesIn lists each violation the audit of a single file finds, as its axiom and severity. The
// file lies next to the charter, which governs it when there is no repository.
func gradesIn(t *testing.T, file string) []string {
	t.Helper()
	judgment, err := audit.Conduct(audit.Scope{TargetPath: file})
	if err != nil {
		t.Fatalf("auditing %s under Strictly's charter: %v", file, err)
	}
	var grades []string
	for violation := range judgment.AllViolations() {
		severity := violation.Severity
		grades = append(grades, violation.Axiom+" "+severity.String())
	}
	return grades
}

// assertGradedAsProduction checks that an axiom the charter enforces judges test files at the
// severity it has for production files on 36c8144.
func assertGradedAsProduction(t *testing.T, terms *charter.Charter, axiom string) {
	t.Helper()
	if terms.Enables(axiom) {
		assertKeeps(t, terms, axiom, productionGrades()[axiom])
	}
}

// Strictly judges its test files with every axiom it enforces, at the severity of production files.
func TestConduct_StrictlyJudgesTestsAsProduction(t *testing.T) {
	t.Run("SELF-04 every enforced axiom judges _test.go files at its production severity", func(t *testing.T) {
		terms := strictlyCharter(t)
		for _, axiom := range catalog.AvailableAxioms() {
			assertGradedAsProduction(t, &terms, axiom)
		}
		raw, err := os.ReadFile(filepath.Join(strictlyRoot(t), charter.FileName))
		if err != nil {
			t.Fatal(err)
		}
		target := project(t, map[string]string{
			"go.mod": goMod, charter.FileName: string(raw),
			"ledger.go": twinBreach("Transfer"), "ledger_test.go": twinBreach("TransferTwice"),
		})
		production := gradesIn(t, filepath.Join(target, "ledger.go"))
		tests := gradesIn(t, filepath.Join(target, "ledger_test.go"))
		if len(production) == 0 || !slices.Equal(production, tests) {
			t.Errorf("got %v in production and %v in tests, want the same non-empty grades", production, tests)
		}
	})
}

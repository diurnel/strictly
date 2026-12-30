package audit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/primitives"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/size"
	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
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
			if violation.Axiom == size.Axiom {
				reported = append(reported, violation.Severity)
			}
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
			if value, set := entry[parameter]; set {
				t.Errorf("%s sets %s to %v; Strictly holds itself to the default", size.Axiom, parameter, value)
			}
		}
	})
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
			if violation.Axiom == primitives.Axiom {
				reported = append(reported, violation.Severity)
			}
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

package audit_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

// labelSource holds one else, a violation of calisthenics/no-else.
const labelSource = "package ledger\n\nfunc label(n int) string {\n\tif n > 9 {\n\t\treturn \"big\"\n\t} else {\n\t\treturn \"small\"\n\t}\n}\n"

// graded renders each Violation of a Verdict as <file>:<line>:<severity>.
func graded(root string, judgment verdict.Verdict) string {
	lines := make([]string, 0, judgment.ViolationCount())
	for found := range judgment.AllViolations() {
		rel, _ := filepath.Rel(root, found.At.Path)
		lines = append(lines, fmt.Sprintf("%s:%d:%s", filepath.ToSlash(rel), found.At.Line, found.Severity))
	}
	return strings.Join(lines, " ")
}

func TestConduct_GradesEachViolationAsTheCharterSays(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod":          goMod,
		"cart/cart.go":    cartSource,
		"ledger/label.go": labelSource,
		".strictly.yaml": "axioms:\n  calisthenics/no-else:\n    severity: warning\n" +
			"  calisthenics/first-class-collections:\n    severity: notice\n",
	})
	conduct := func(threshold verdict.Severity) verdict.Verdict {
		judgment, err := audit.Conduct(audit.Scope{TargetPath: root, FailOn: threshold})
		if err != nil {
			t.Fatalf("unexpected audit error: %v", err)
		}
		return judgment
	}

	judgment := conduct(verdict.Error)
	if got := graded(root, judgment); got != "cart/cart.go:11:notice ledger/label.go:6:warning" {
		t.Errorf("got %q, want each violation with the severity its axiom has in the Charter", got)
	}
	if judgment.IsRejected() || !judgment.IsApproved() {
		t.Errorf("got %q, want a warning and a notice to approve by default", judgment.Summary(0))
	}
	if judgment := conduct(verdict.Warning); !judgment.IsRejected() {
		t.Errorf("got %q, want the warning to reject when warnings fail", judgment.Summary(0))
	}
}

func TestConduct_GradesTestFilesAsProduction(t *testing.T) {
	t.Run("TEST-07 a violation in a test file carries the severity its axiom has for production", func(t *testing.T) {
		root := project(t, map[string]string{
			"go.mod":               goMod,
			"ledger/label.go":      labelSource,
			"ledger/label_test.go": labelSource,
			".strictly.yaml":       "axioms:\n  calisthenics/no-else:\n    severity: warning\n    tests: true\n",
		})
		judgment, err := audit.Conduct(audit.Scope{TargetPath: root})
		if err != nil {
			t.Fatalf("unexpected audit error: %v", err)
		}
		if got := graded(root, judgment); got != "ledger/label.go:6:warning ledger/label_test.go:6:warning" {
			t.Errorf("got %q, want the else in the test file graded as the one in production", got)
		}
	})
}

func TestConduct_GradesByTheSpecificationWithoutACharter(t *testing.T) {
	root := project(t, map[string]string{"go.mod": goMod, "ledger/label.go": labelSource})
	judgment, err := audit.Conduct(audit.Scope{TargetPath: root})
	if err != nil {
		t.Fatalf("unexpected audit error: %v", err)
	}
	if got := graded(root, judgment); got != "ledger/label.go:6:error" || !judgment.IsRejected() {
		t.Errorf("got %q (%q), want the default_severity of the specification, error", got, judgment.Summary(0))
	}
}

func TestConduct_GradesTheNewViolationsOfAChange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := project(t, map[string]string{
		"go.mod":         goMod,
		"cart/cart.go":   cartSource,
		".strictly.yaml": "axioms:\n  calisthenics/no-else:\n    severity: warning\n",
	})
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "start")
	mustCreate(t, root, "ledger/label.go", labelSource)

	for threshold, rejected := range map[verdict.Severity]bool{verdict.Error: false, verdict.Warning: true} {
		assertGradesTheNewWarning(t, root, threshold, rejected)
	}
}

// assertGradesTheNewWarning checks that the audit of what changed in root, failing at threshold,
// reports only the new warning and is rejected exactly when rejected is true.
func assertGradesTheNewWarning(t *testing.T, root string, threshold verdict.Severity, rejected bool) {
	t.Helper()
	judgment, err := audit.Conduct(audit.Scope{TargetPath: root, Diff: audit.Diff{NewOnly: true}, FailOn: threshold})
	if err != nil {
		t.Fatalf("unexpected audit error: %v", err)
	}
	if got := graded(root, judgment); got != "ledger/label.go:6:warning" {
		t.Errorf("fail on %v: got %q, want only the new warning", threshold, got)
	}
	if judgment.IsRejected() != rejected {
		t.Errorf("fail on %v: got %q, want rejected %v", threshold, judgment.Summary(0), rejected)
	}
}

func mustCreate(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, filepath.FromSlash(name))), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, root, name, content)
}

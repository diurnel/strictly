package charter_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
	"github.com/diurnel/strictly/governance/compliance/auditing/charter"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

func TestParse_ReadsTheTermsOfEachAxiom(t *testing.T) {
	terms, err := charter.Parse([]byte(`
axioms:
  calisthenics/first-class-collections:
    enabled: true
    level: restrictive
    dedicated:
      - github.com/acme/shop/cart.Cart
      - gopkg.in/acme.v2/cart.Lines
  calisthenics/no-else:
    enabled: false
  demeter/train-wreck:
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !terms.Enables("calisthenics/first-class-collections") || !terms.Enables("demeter/train-wreck") {
		t.Error("axioms without 'enabled: false' must stay enabled")
	}
	if terms.Enables("calisthenics/no-else") {
		t.Error("expected calisthenics/no-else to be disabled")
	}
	want := []artifact.Identity{
		{Package: "github.com/acme/shop/cart", Name: "Cart"},
		{Package: "gopkg.in/acme.v2/cart", Name: "Lines"},
	}
	got := terms.DedicatedTypes()
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got dedicated types %v, want %v", got, want)
	}
	assertCustody(t, &terms, collections.LevelRestrictive, want)
}

// assertCustody checks that a Charter establishes the terms of first-class-collections at a level,
// with these dedicated types entrusted.
func assertCustody(t *testing.T, terms *charter.Charter, level string, dedicated []artifact.Identity) {
	t.Helper()
	got, err := terms.Custody()
	if err != nil {
		t.Fatalf("unexpected custody error: %v", err)
	}
	want, err := collections.Establish(level, dedicated)
	if err != nil {
		t.Fatalf("unexpected error establishing the expected custody: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got custody %+v, want %+v at level %q", got, want, level)
	}
}

// everyAxiom is the enforcement of an audit that enforces every axiom.
func everyAxiom(string) bool { return true }

func TestParse_ReadsWhetherTestsAreJudged(t *testing.T) {
	for raw, want := range map[string]bool{"": false, "tests: false\n": false, "tests: true\n": true} {
		assertAdmitsTests(t, raw, want)
	}
}

// assertAdmitsTests checks that the configuration raw admits test files exactly when want is true,
// always admits Go source and nothing else, and hints at tests only when it leaves them out.
func assertAdmitsTests(t *testing.T, raw string, want bool) {
	t.Helper()
	terms, err := charter.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("%q: unexpected error: %v", raw, err)
	}
	admission := terms.Admission(everyAxiom)
	if admission.Admits(charter.Test) != want {
		t.Errorf("%q: got tests admitted %v, want %v", raw, admission.Admits(charter.Test), want)
	}
	if !admission.Admits(charter.Source) || admission.Admits(charter.Unread) {
		t.Errorf("%q: Go source must always be admitted, and nothing else but tests", raw)
	}
	if strings.Contains(admission.Sought(), "tests: true") == want {
		t.Errorf("%q: got %q, want the hint about tests only when they are left out", raw, admission.Sought())
	}
}

// ownParameters holds, for each axiom, parameters of its own written beside the terms every axiom
// accepts; an axiom that has none writes nothing.
var ownParameters = map[string]string{
	"demeter/train-wreck":                  "    max_depth: 2\n",
	"calisthenics/one-level-indentation":   "    max_depth: 2\n",
	"calisthenics/no-else":                 "",
	"calisthenics/first-class-collections": "    level: restrictive\n    dedicated: [github.com/acme/shop/cart.Cart]\n",
	"calisthenics/no-getters-setters":      "",
	"calisthenics/no-abbreviations":        "    min_length: 2\n    allowed: [id]\n    forbidden: [mgr]\n",
	"calisthenics/max-instance-variables":  "    max_fields: 3\n",
	"calisthenics/small-entities":          "    max_lines: 50\n    max_files: 5\n",
	"calisthenics/wrap-primitives":         "",
}

func TestParse_AcceptsTestsUnderEveryAxiom(t *testing.T) {
	listed := catalog.AvailableAxioms()
	if len(listed) != 9 || len(listed) != len(ownParameters) {
		t.Fatalf("got %d axioms listed, want the 9 the parameters above cover", len(listed))
	}
	for _, axiom := range listed {
		t.Run("TEST-10 accepts tests beside the parameters of "+axiom, func(t *testing.T) {
			assertAcceptsTests(t, axiom, true)
			assertAcceptsTests(t, axiom, false)
		})
	}
}

// assertAcceptsTests parses tests under an axiom, beside enabled, severity and the axiom's own
// parameters, under the opposite top tests, and checks that the axiom judges test files as written.
func assertAcceptsTests(t *testing.T, axiom string, judged bool) {
	t.Helper()
	parameters, known := ownParameters[axiom]
	if !known {
		t.Fatalf("no parameters written for %s", axiom)
	}
	raw := fmt.Sprintf("tests: %v\naxioms:\n  %s:\n    enabled: true\n    severity: warning\n%s    tests: %v\n", !judged, axiom, parameters, judged)
	terms, err := charter.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("%q: unexpected error: %v", raw, err)
	}
	if terms.JudgesTests(axiom) != judged || !terms.Enables(axiom) || terms.Severity(axiom) != verdict.Warning {
		t.Errorf("%q: got tests judged %v, enabled %v, severity %v; want %v, true, warning",
			raw, terms.JudgesTests(axiom), terms.Enables(axiom), terms.Severity(axiom), judged)
	}
}

// answerFiveCharter is the configuration of answer Q5: the top tests: true, train-wreck set to
// tests: false, and small-entities enabled with a severity and no tests of its own.
const answerFiveCharter = `tests: true
axioms:
  demeter/train-wreck:
    enabled: true
    tests: false
  calisthenics/small-entities:
    enabled: true
    severity: error
`

func TestParse_InheritsTheTopTests(t *testing.T) {
	t.Run("TEST-03 an axiom that sets no tests follows the top tests: true", func(t *testing.T) {
		terms := mustParse(t, answerFiveCharter)
		if !terms.JudgesTests("calisthenics/small-entities") || terms.JudgesTests("demeter/train-wreck") {
			t.Errorf("got small-entities judging tests %v and train-wreck %v, want true and false",
				terms.JudgesTests("calisthenics/small-entities"), terms.JudgesTests("demeter/train-wreck"))
		}
	})

	for written, raw := range map[string]string{
		"an empty file":                "",
		"an axiom entry with no tests": "axioms:\n  calisthenics/small-entities:\n    enabled: true\n    severity: error\n",
	} {
		t.Run("TEST-04 no axiom judges test files when no tests is set, in "+written, func(t *testing.T) {
			assertJudgesNoTests(t, mustParse(t, raw))
		})
	}

	for _, empty := range []string{"tests:", "tests: null", "tests: ~"} {
		t.Run("TEST-09 "+empty+" under an axiom follows the top tests", func(t *testing.T) {
			assertFollowsTheTop(t, empty, true)
			assertFollowsTheTop(t, empty, false)
		})
	}
}

// mustParse parses a configuration and fails the test when it is rejected.
func mustParse(t *testing.T, raw string) charter.Charter {
	t.Helper()
	terms, err := charter.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("%q: unexpected error: %v", raw, err)
	}
	return terms
}

// assertJudgesNoTests checks that none of the axioms strictly axioms lists judges test files.
func assertJudgesNoTests(t *testing.T, terms charter.Charter) {
	t.Helper()
	for _, axiom := range catalog.AvailableAxioms() {
		assertLeavesTestsOut(t, terms, axiom)
	}
}

// assertLeavesTestsOut checks that the axiom does not judge test files under terms.
func assertLeavesTestsOut(t *testing.T, terms charter.Charter, axiom string) {
	t.Helper()
	if terms.JudgesTests(axiom) {
		t.Errorf("%s judges test files, want none to", axiom)
	}
}

// assertFollowsTheTop writes an empty tests under no-else, below the top tests, and checks that
// no-else judges test files as the top says.
func assertFollowsTheTop(t *testing.T, empty string, top bool) {
	t.Helper()
	terms := mustParse(t, fmt.Sprintf("tests: %v\naxioms:\n  calisthenics/no-else:\n    %s\n", top, empty))
	if terms.JudgesTests("calisthenics/no-else") != top {
		t.Errorf("%q under the top tests: %v: got tests judged %v, want %v", empty, top, !top, top)
	}
}

func TestParse_ReadsTheSeverityOfEachAxiom(t *testing.T) {
	terms, err := charter.Parse([]byte(`
axioms:
  calisthenics/no-else:
    severity: warning
  demeter/train-wreck:
    max_depth: 2
    severity: notice
  calisthenics/first-class-collections:
    level: restrictive
    severity: error
  calisthenics/max-instance-variables:
    enabled: true
    max_fields: 3
    severity: warning
  calisthenics/small-entities:
    severity: notice
  calisthenics/no-abbreviations:
    allowed: [tx]
    severity: warning
  calisthenics/one-level-indentation:
    enabled: true
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := map[string]verdict.Severity{
		"calisthenics/no-else":                 verdict.Warning,
		"demeter/train-wreck":                  verdict.Notice,
		"calisthenics/first-class-collections": verdict.Error,
		"calisthenics/max-instance-variables":  verdict.Warning,
		"calisthenics/small-entities":          verdict.Notice,
		"calisthenics/no-abbreviations":        verdict.Warning,
	}
	for axiom, severity := range want {
		assertSeverity(t, terms, axiom, severity)
	}
	if !terms.Enables("calisthenics/no-else") || terms.Enables("calisthenics/small-entities") {
		t.Error("a severity must not switch an axiom on or off")
	}
}

// assertSeverity checks that terms grade the axiom at severity.
func assertSeverity(t *testing.T, terms charter.Charter, axiom string, severity verdict.Severity) {
	t.Helper()
	if got := terms.Severity(axiom); got != severity {
		t.Errorf("%s: got %v, want %v", axiom, got, severity)
	}
}

func TestSeverity_DefaultsToTheSpecification(t *testing.T) {
	terms, err := charter.Parse([]byte("axioms:\n  calisthenics/no-else:\n    enabled: true\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, axiom := range catalog.AvailableAxioms() {
		assertDefaultSeverity(t, terms, axiom)
	}
}

// assertDefaultSeverity checks that terms and the built-in Charter both grade the axiom at the
// default_severity of its specification.
func assertDefaultSeverity(t *testing.T, terms charter.Charter, axiom string) {
	t.Helper()
	want, err := catalog.DefaultSeverity(axiom)
	if err != nil {
		t.Fatalf("%s: %v", axiom, err)
	}
	if got := terms.Severity(axiom); got != want {
		t.Errorf("%s: got %v, want the default_severity of its specification, %v", axiom, got, want)
	}
	var zero charter.Charter
	if got := zero.Severity(axiom); got != want {
		t.Errorf("%s: the built-in Charter gives %v, want %v", axiom, got, want)
	}
}

func TestParse_DefaultsWhenEmpty(t *testing.T) {
	for _, raw := range []string{"", "# only a comment\n", "axioms:\n"} {
		assertDefaults(t, raw)
	}
}

// assertDefaults checks that the configuration raw keeps the built-in defaults.
func assertDefaults(t *testing.T, raw string) {
	t.Helper()
	terms, err := charter.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("%q: unexpected error: %v", raw, err)
	}
	if !terms.Enables("calisthenics/no-else") || len(terms.DedicatedTypes()) != 0 {
		t.Errorf("%q: expected the built-in defaults, got %+v", raw, terms)
	}
	assertCustody(t, &terms, collections.LevelDefault, nil)
}

func TestParse_RejectsWhatItDoesNotUnderstand(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"unknown top-level key", "rules: {}\n", "rules"},
		{"unknown axiom", "axioms:\n  calisthenics/no-goto:\n    enabled: true\n", `unknown axiom "calisthenics/no-goto"`},
		{"unknown level", "axioms:\n  calisthenics/first-class-collections:\n    level: strict\n", `unknown level "strict"`},
		{"unknown axiom parameter", "axioms:\n  calisthenics/no-else:\n    level: restrictive\n", "level"},
		{"dedicated type without a type name", "axioms:\n  calisthenics/first-class-collections:\n    dedicated: [github.com/acme/shop/cart]\n", "<import path>.<TypeName>"},
		{"dedicated type without a package", "axioms:\n  calisthenics/first-class-collections:\n    dedicated: [.Cart]\n", "<import path>.<TypeName>"},
		{"max_depth that allows nothing", "axioms:\n  demeter/train-wreck:\n    max_depth: 0\n", "max_depth must be at least 1"},
		{"max_depth on an axiom that has no depth", "axioms:\n  calisthenics/no-else:\n    max_depth: 2\n", "max_depth"},
		{"tests that is not a boolean", "tests: sometimes\n", "sometimes"},
		{"malformed yaml", "axioms: [\n", "yaml"},
		{"unknown severity", "axioms:\n  calisthenics/no-else:\n    severity: info\n", `unknown severity "info" (want error, warning or notice)`},
		{"unknown severity beside parameters", "axioms:\n  demeter/train-wreck:\n    max_depth: 2\n    severity: fatal\n", "axiom demeter/train-wreck: unknown severity"},
		{"severity that is not a word", "axioms:\n  calisthenics/no-else:\n    severity: [error]\n", "yaml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRejects(t, tt.raw, tt.want)
		})
	}
}

// assertRejects checks that the configuration raw is rejected with an error that mentions want.
func assertRejects(t *testing.T, raw, want string) {
	t.Helper()
	_, err := charter.Parse([]byte(raw))
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not mention %q", err, want)
	}
}

func TestDiscover(t *testing.T) {
	disabled := "axioms:\n  calisthenics/no-else:\n    enabled: false\n"

	t.Run("reads the file at the root of the Git repository", func(t *testing.T) {
		root := t.TempDir()
		nested := filepath.Join(root, "internal", "cart")
		mustMkdir(t, filepath.Join(root, ".git"))
		mustMkdir(t, nested)
		mustWrite(t, filepath.Join(root, charter.FileName), disabled)
		mustWrite(t, filepath.Join(nested, "cart.go"), "package cart\n")

		for _, target := range []string{root, nested, filepath.Join(nested, "cart.go")} {
			assertDiscoversTheRepositoryFile(t, target)
		}
	})

	t.Run("outside a repository, reads the file next to the target", func(t *testing.T) {
		root := t.TempDir()
		nested := filepath.Join(root, "cart")
		mustMkdir(t, nested)
		mustWrite(t, filepath.Join(root, charter.FileName), disabled)
		mustWrite(t, filepath.Join(nested, "cart.go"), "package cart\n")

		terms, err := charter.Discover(root)
		if err != nil || terms.Enables("calisthenics/no-else") {
			t.Errorf("expected the file in the target directory to be applied (err=%v)", err)
		}
		terms, err = charter.Discover(nested)
		if err != nil || !terms.Enables("calisthenics/no-else") {
			t.Errorf("a file in a parent directory must not apply outside a repository (err=%v)", err)
		}
	})

	t.Run("an invalid file is an error that names the file", func(t *testing.T) {
		root := t.TempDir()
		mustWrite(t, filepath.Join(root, charter.FileName), "axioms:\n  nope/nope: {}\n")

		_, err := charter.Discover(root)
		if err == nil || !strings.Contains(err.Error(), charter.FileName) {
			t.Errorf("expected an error naming %s, got %v", charter.FileName, err)
		}
	})
}

// assertDiscoversTheRepositoryFile checks that the configuration found for target is the one at
// the root of its repository, which disables no-else.
func assertDiscoversTheRepositoryFile(t *testing.T, target string) {
	t.Helper()
	terms, err := charter.Discover(target)
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", target, err)
	}
	if terms.Enables("calisthenics/no-else") {
		t.Errorf("%s: expected the repository file to be applied", target)
	}
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParse_RefusesSizeLimitsThatAllowNothing(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"SIZE-07 max_lines: 0 is refused", "axioms:\n  calisthenics/small-entities:\n    max_lines: 0\n", "max_lines must be at least 1, got 0"},
		{"SIZE-07 max_files: 0 is refused", "axioms:\n  calisthenics/small-entities:\n    max_files: 0\n", "max_files must be at least 1, got 0"},
		{"SIZE-07 a negative max_lines is refused", "axioms:\n  calisthenics/small-entities:\n    max_lines: -1\n", "max_lines must be at least 1, got -1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRefusesLimit(t, tt.raw, tt.want)
		})
	}
}

// assertRefusesLimit checks that the configuration raw is refused with an error that mentions want.
func assertRefusesLimit(t *testing.T, raw, want string) {
	t.Helper()
	_, err := charter.Parse([]byte(raw))
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one that mentions %q", err, want)
	}
}

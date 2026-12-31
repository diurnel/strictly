package catalog_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/branching"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/encapsulation"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/indentation"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/naming"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/primitives"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/size"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/state"
	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
)

func TestCatalog_MatchesImplementedAxioms(t *testing.T) {
	implemented := []string{
		branching.Axiom, collections.Axiom, encapsulation.Axiom, indentation.Axiom, naming.Axiom,
		primitives.Axiom, size.Axiom, state.Axiom, trust.Axiom,
	}
	slices.Sort(implemented)

	available := catalog.AvailableAxioms()
	if !slices.Equal(available, implemented) {
		t.Fatalf("specifications and implemented axioms differ:\n specs: %v\n axioms: %v", available, implemented)
	}
}

func TestCatalog_ExplainReturnsTheSpecOfTheAxiom(t *testing.T) {
	for _, id := range catalog.AvailableAxioms() {
		assertExplains(t, id)
	}
}

// assertExplains checks that the catalog explains the axiom id with a specification that declares
// that id, and knows it.
func assertExplains(t *testing.T, id string) {
	t.Helper()
	doc, err := catalog.Explain(id)
	if err != nil {
		t.Fatalf("explain %s: %v", id, err)
	}
	if !strings.Contains(doc, "\nid: "+id+"\n") {
		t.Errorf("the specification stored for %s declares another id", id)
	}
	if !catalog.Knows(id) {
		t.Errorf("expected the catalog to know %s", id)
	}
}

func TestCatalog_RejectsUnknownAxiom(t *testing.T) {
	if _, err := catalog.Explain("calisthenics/does-not-exist"); err == nil {
		t.Fatal("expected an error for an unknown axiom")
	}
	if catalog.Knows("../go") || catalog.Knows("") {
		t.Error("only axiom ids may be known")
	}
}

func TestCatalog_KnowsWhichAxiomsAreOptIn(t *testing.T) {
	for _, id := range []string{encapsulation.Axiom, naming.Axiom, primitives.Axiom, size.Axiom, state.Axiom} {
		assertOptIn(t, id)
	}
	for _, id := range []string{branching.Axiom, collections.Axiom, indentation.Axiom, trust.Axiom, "calisthenics/does-not-exist"} {
		assertEnabledByDefault(t, id)
	}
}

// assertOptIn checks that the axiom id is opt-in.
func assertOptIn(t *testing.T, id string) {
	t.Helper()
	if !catalog.IsOptIn(id) {
		t.Errorf("expected %s to be opt-in", id)
	}
}

// assertEnabledByDefault checks that the axiom id is not opt-in.
func assertEnabledByDefault(t *testing.T, id string) {
	t.Helper()
	if catalog.IsOptIn(id) {
		t.Errorf("expected %s to be enabled by default", id)
	}
}

func TestCatalog_EverySpecDeclaresAValidDefaultSeverity(t *testing.T) {
	for _, id := range catalog.AvailableAxioms() {
		assertDefaultSeverity(t, id)
	}
	if _, err := catalog.DefaultSeverity("calisthenics/does-not-exist"); err == nil {
		t.Error("expected an error for an unknown axiom")
	}
}

// assertDefaultSeverity checks that the specification of the axiom id declares a valid default
// severity.
func assertDefaultSeverity(t *testing.T, id string) {
	t.Helper()
	if _, err := catalog.DefaultSeverity(id); err != nil {
		t.Errorf("%s: %v", id, err)
	}
}

// testsBullet opens the bullet that lists tests among the Configuration Parameters.
const testsBullet = "- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files."

// listsTestsAfterSeverity reports whether a specification lists tests on the line after severity.
func listsTestsAfterSeverity(doc string) bool {
	lines := strings.Split(doc, "\n")
	severity := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "- `severity`") })
	return severity >= 0 && severity+1 < len(lines) && strings.HasPrefix(lines[severity+1], testsBullet)
}

// assertExplainsTests checks that the specification the catalog explains for the axiom id lists
// tests after severity.
func assertExplainsTests(t *testing.T, id string) {
	t.Helper()
	doc, err := catalog.Explain(id)
	if err != nil {
		t.Fatalf("explain %s: %v", id, err)
	}
	if !listsTestsAfterSeverity(doc) {
		t.Errorf("the Configuration Parameters of %s do not list %q after severity", id, testsBullet)
	}
}

func TestCatalog_EverySpecListsTestsAfterSeverity(t *testing.T) {
	for _, id := range catalog.AvailableAxioms() {
		t.Run("DOC-04 "+id+" lists tests after severity, so explain prints it", func(t *testing.T) {
			assertExplainsTests(t, id)
		})
	}

	t.Run("DOC-04 the template lists tests after severity", func(t *testing.T) {
		template, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "knowledge", "_template.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !listsTestsAfterSeverity(string(template)) {
			t.Errorf("knowledge/_template.md does not list %q after severity", testsBullet)
		}
	})
}

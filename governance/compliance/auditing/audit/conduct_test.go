package audit_test

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/branching"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/primitives"
	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

const goMod = "module example.com/shop\n\ngo 1.27\n"

// The cart package keeps a direct collection next to another field and handles it itself.
const cartSource = `package cart

type Item struct{ Price int }

type Cart struct {
	Owner string
	Items []Item
}

func (c *Cart) Add(item Item) {
	c.Items = append(c.Items, item)
}
`

// The checkout package walks the cart's collection from another package.
const checkoutSource = `package checkout

import "example.com/shop/cart"

func Total(c *cart.Cart) int {
	total := 0
	for _, item := range c.Items {
		total += item.Price
	}
	return total
}
`

// The ledger package follows the axiom: the collection has a type of its own.
const ledgerSource = `package ledger

type Entries []int

func (e Entries) With(amount int) Entries { return append(e, amount) }

type Ledger struct {
	name    string
	entries Entries
}

func (l *Ledger) Record(amount int) { l.entries = l.entries.With(amount) }
`

func project(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		mustCreate(t, root, name, content)
	}
	return root
}

// conduct audits target for the collections axiom only and renders each violation as "file:line guidance".
func conduct(t *testing.T, root, target string, axioms ...string) []string {
	t.Helper()
	judgment, err := audit.Conduct(audit.Scope{TargetPath: filepath.Join(root, filepath.FromSlash(target)), Axioms: audit.Axioms{Enabled: axioms}})
	if err != nil {
		t.Fatalf("unexpected audit error: %v", err)
	}
	violations := judgment.Violations()
	rendered := make([]string, 0, len(violations))
	for _, v := range violations {
		rendered = append(rendered, guidanceOf(root, v)...)
	}
	return rendered
}

// guidanceOf renders a violation of the collections axiom as "file:line guidance", and any other
// violation as nothing.
func guidanceOf(root string, violation verdict.Violation) []string {
	if violation.Axiom != collections.Axiom {
		return nil
	}
	rel, _ := filepath.Rel(root, violation.At.Path)
	return []string{fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), violation.At.Line, violation.Guidance)}
}

func assertViolations(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d violation(s), want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i, prefix := range want {
		assertPrefix(t, i, got[i], prefix)
	}
}

// assertPrefix checks that the violation at position, as rendered, starts with prefix.
func assertPrefix(t *testing.T, position int, got, prefix string) {
	t.Helper()
	if !strings.HasPrefix(got, prefix) {
		t.Errorf("violation %d:\n got  %s\n want prefix %s", position, got, prefix)
	}
}

func TestConduct_FirstClassCollections(t *testing.T) {
	shop := map[string]string{
		"go.mod":               goMod,
		"cart/cart.go":         cartSource,
		"checkout/checkout.go": checkoutSource,
		"ledger/ledger.go":     ledgerSource,
	}
	with := func(config string) map[string]string {
		files := map[string]string{".strictly.yaml": config}
		maps.Copy(files, shop)
		return files
	}

	t.Run("default level flags handling outside a first-class collection", func(t *testing.T) {
		got := conduct(t, project(t, shop), ".")
		assertViolations(t, got,
			"cart/cart.go:11 collection 'Cart.Items' is mutated in 'Add' outside a First-Class Collection",
			"checkout/checkout.go:7 collection 'Cart.Items' is iterated in 'Total' outside a First-Class Collection",
		)
	})

	t.Run("types declared outside the audit target are resolved through the project", func(t *testing.T) {
		got := conduct(t, project(t, shop), "checkout")
		assertViolations(t, got, "checkout/checkout.go:7 collection 'Cart.Items' is iterated in 'Total'")
	})

	t.Run("types declared in another file of the package are resolved for a single-file target", func(t *testing.T) {
		files := map[string]string{
			"go.mod":        goMod,
			"cart/types.go": "package cart\n\ntype Cart struct {\n\tOwner string\n\tItems []int\n}\n",
			"cart/add.go":   "package cart\n\nfunc (c *Cart) Add(n int) {\n\tc.Items = append(c.Items, n)\n}\n",
		}
		got := conduct(t, project(t, files), "cart/add.go")
		assertViolations(t, got, "cart/add.go:4 collection 'Cart.Items' is mutated in 'Add'")
	})

	t.Run("restrictive level also requires direct collections to be isolated", func(t *testing.T) {
		config := "axioms:\n  calisthenics/first-class-collections:\n    level: restrictive\n"
		got := conduct(t, project(t, with(config)), ".")
		assertViolations(t, got,
			"cart/cart.go:7 collection 'Cart.Items' shares its struct with 1 other field(s)",
			"cart/cart.go:11 collection 'Cart.Items' is mutated in 'Add'",
			"checkout/checkout.go:7 collection 'Cart.Items' is iterated in 'Total'",
		)
	})

	t.Run("a configured dedicated struct may handle its own collection", func(t *testing.T) {
		config := "axioms:\n  calisthenics/first-class-collections:\n    dedicated:\n      - example.com/shop/cart.Cart\n"
		got := conduct(t, project(t, with(config)), ".")
		assertViolations(t, got, "checkout/checkout.go:7 collection 'Cart.Items' is iterated in 'Total' outside its dedicated type 'Cart'")
	})

	t.Run("a configured dedicated struct outside the audit target is still found", func(t *testing.T) {
		config := "axioms:\n  calisthenics/first-class-collections:\n    dedicated:\n      - example.com/shop/cart.Cart\n"
		got := conduct(t, project(t, with(config)), "ledger")
		assertViolations(t, got)
	})

	t.Run("an axiom disabled in the configuration is skipped unless selected explicitly", func(t *testing.T) {
		config := "axioms:\n  calisthenics/first-class-collections:\n    enabled: false\n"
		root := project(t, with(config))
		assertViolations(t, conduct(t, root, "."))
		if got := conduct(t, root, ".", collections.Axiom); len(got) != 2 {
			t.Errorf("explicit selection must re-enable the axiom, got %d violation(s)", len(got))
		}
	})

	t.Run("violations come out in a stable order", func(t *testing.T) {
		root := project(t, shop)
		first := strings.Join(conduct(t, root, "."), "\n")
		for range 5 {
			assertSameOrder(t, root, first)
		}
	})
}

// assertSameOrder checks that auditing root again renders its violations as first, in the same order.
func assertSameOrder(t *testing.T, root, first string) {
	t.Helper()
	if again := strings.Join(conduct(t, root, "."), "\n"); again != first {
		t.Fatalf("order changed between runs:\n%s\n---\n%s", first, again)
	}
}

func TestConduct_RejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		config string
		want   string
	}{
		{
			name:   "unknown level",
			config: "axioms:\n  calisthenics/first-class-collections:\n    level: strict\n",
			want:   `unknown level "strict"`,
		},
		{
			name:   "dedicated type that does not exist in the project",
			config: "axioms:\n  calisthenics/first-class-collections:\n    dedicated:\n      - example.com/shop/cart.Basket\n",
			want:   `dedicated type "example.com/shop/cart.Basket"`,
		},
		{
			name:   "dedicated type in an external library",
			config: "axioms:\n  calisthenics/first-class-collections:\n    dedicated:\n      - example.com/elsewhere/cart.Cart\n",
			want:   "does not exist in the project",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRejectsConfiguration(t, tt.config, tt.want)
		})
	}
}

// assertRejectsConfiguration checks that the audit of the cart under config is rejected with an
// error that mentions want.
func assertRejectsConfiguration(t *testing.T, config, want string) {
	t.Helper()
	root := project(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, ".strictly.yaml": config})
	_, err := audit.Conduct(audit.Scope{TargetPath: root})
	if err == nil {
		t.Fatal("expected the audit to reject the configuration")
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not mention %q", err, want)
	}
}

func TestConduct_TrainWreckKnowsFieldsOfTypesDeclaredInAnotherFile(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"ledger/ledger.go": `package ledger

type Ledger struct {
	entries book
}

type book struct{}

func (b *book) add(line string) bool { return true }
func (b *book) has(line string) bool { return true }
func (b *book) pocket() *book        { return b }

func (l *Ledger) Has(line string) bool {
	return l.entries.has(line)
}
`,
		"ledger/post.go": `package ledger

func (l *Ledger) Post(line string) bool {
	return l.entries.add(line)
}
`,
		"ledger/deep.go": `package ledger

func (l *Ledger) Deep(line string) bool {
	return l.entries.pocket().add(line)
}
`,
	})

	audited := func(target string) []string {
		judgment, err := audit.Conduct(audit.Scope{TargetPath: filepath.Join(root, filepath.FromSlash(target)), Axioms: audit.Axioms{Enabled: []string{trust.Axiom}}})
		if err != nil {
			t.Fatalf("unexpected audit error: %v", err)
		}
		rendered := make([]string, 0, len(judgment.Violations()))
		for _, v := range judgment.Violations() {
			rendered = append(rendered, fmt.Sprintf("%s:%d %s", filepath.Base(v.At.Path), v.At.Line, v.Guidance))
		}
		return rendered
	}

	t.Run("only the chain that reaches past the owned field is rejected", func(t *testing.T) {
		assertViolations(t, audited("ledger"), "deep.go:4 don't hand your wallet to strangers: 'l.entries.pocket.add' reaches 2 hops deep")
	})

	t.Run("a single-file target still finds the owner type in its package", func(t *testing.T) {
		assertViolations(t, audited("ledger/post.go"))
	})
}

// walkerSource declares the interfaces a chain of calls walks through, three hops deep.
const walkerSource = `package cart

type Walker interface{ B() Bee }
type Bee interface{ C() Sea }
type Sea interface{ D() }
`

// labelTestSource is a test file that holds an else and nothing else any axiom reports.
const labelTestSource = `package cart

func label(size int) string {
	if size > 9 {
		return "big"
	} else {
		return "small"
	}
}
`

// everyBreachTestSource is a test file that holds a violation of each of the 9 axioms.
var everyBreachTestSource = `package cart

type Box struct {
	name  string
	items []int
	count int
}

func (b *Box) Add(item int) { b.items = append(b.items, item) }

func (b *Box) Name() string { return b.name }

func Pay(amount, tip int) {}

func label(a Walker, size int) string {
	a.B().C().D()
	if size > 9 {
		return "big"
	} else {
		return "small"
	}
}

func total(rows []int) int {
	sum := 0
	for _, row := range rows {
		if row > 0 {
			sum++
		}
	}
	return sum
}

func cfg() {}

type Tall struct {
` + strings.Repeat("\tfield int\n", 101) + "}\n"

// inTests renders each violation of an axiom found in a test file as "file:line axiom".
func inTests(t *testing.T, root, axiom string) []string {
	t.Helper()
	violations := judge(t, root, ".").Violations()
	rendered := make([]string, 0, len(violations))
	for _, v := range violations {
		rendered = append(rendered, testLineOf(root, v, axiom)...)
	}
	return rendered
}

// testLineOf renders a violation of an axiom found in a test file as "file:line axiom", and any
// other violation as nothing.
func testLineOf(root string, violation verdict.Violation, axiom string) []string {
	if violation.Axiom != axiom || !strings.HasSuffix(violation.At.Path, "_test.go") {
		return nil
	}
	rel, _ := filepath.Rel(root, violation.At.Path)
	return []string{fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), violation.At.Line, violation.Axiom)}
}

func TestConduct_JudgesTestFilesWithTheAxiomsThatJudgeThem(t *testing.T) {
	for under, top := range map[string]string{"no top tests": "", "the top tests: false": "tests: false\n"} {
		t.Run("TEST-01 an axiom with tests: true judges test files under "+under, func(t *testing.T) {
			root := project(t, map[string]string{
				"go.mod":            goMod,
				"cart/walker.go":    walkerSource,
				"cart/cart_test.go": labelTestSource,
				".strictly.yaml":    top + "axioms:\n  calisthenics/no-else:\n    tests: true\n",
			})
			assertViolations(t, inTests(t, root, branching.Axiom), "cart/cart_test.go:6 calisthenics/no-else")
		})
	}
	for _, axiom := range catalog.AvailableAxioms() {
		t.Run("TEST-02 "+axiom+" with tests: false judges no test file under the top tests: true", func(t *testing.T) {
			assertLeavesTestsOut(t, axiom)
		})
	}
}

// assertLeavesTestsOut checks that an axiom set to tests: false reports nothing in a test file
// that breaks it, while the same axiom following the top tests: true reports it there.
func assertLeavesTestsOut(t *testing.T, axiom string) {
	t.Helper()
	files := map[string]string{"go.mod": goMod, "cart/walker.go": walkerSource, "cart/cart_test.go": everyBreachTestSource}
	entry := "tests: true\naxioms:\n  " + axiom + ":\n    enabled: true\n"
	files[".strictly.yaml"] = entry
	if inherited := inTests(t, project(t, files), axiom); len(inherited) == 0 {
		t.Fatalf("%s following the top tests: true reports nothing in the test file: the fixture does not break it", axiom)
	}
	files[".strictly.yaml"] = entry + "    tests: false\n"
	if got := inTests(t, project(t, files), axiom); len(got) > 0 {
		t.Errorf("%s with tests: false judged a test file:\n%s", axiom, strings.Join(got, "\n"))
	}
}

// chainedLabelTestSource is a test file that holds a chain three hops deep through the interfaces
// of walkerSource, and an else.
const chainedLabelTestSource = `package cart

func label(a Walker, size int) string {
	a.B().C().D()
	if size > 9 {
		return "big"
	} else {
		return "small"
	}
}
`

// judgedIn renders each violation of an axiom as "file:line axiom", keeping those in test files
// or those in production files.
func judgedIn(root string, judgment verdict.Verdict, axiom string, tests bool) []string {
	var rendered []string
	for v := range judgment.AllViolations() {
		rendered = append(rendered, lineOf(root, v, axiom, tests)...)
	}
	return rendered
}

// lineOf renders a violation of an axiom as "file:line axiom" when it is in a test file and tests
// is true, or in a production file and tests is false, and any other violation as nothing.
func lineOf(root string, violation verdict.Violation, axiom string, tests bool) []string {
	if violation.Axiom != axiom || strings.HasSuffix(violation.At.Path, "_test.go") != tests {
		return nil
	}
	rel, _ := filepath.Rel(root, violation.At.Path)
	return []string{fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), violation.At.Line, violation.Axiom)}
}

// audited conducts the audit of root with an explicit choice of axioms, and fails the test when
// the audit itself cannot run.
func audited(t *testing.T, root string, axioms audit.Axioms) verdict.Verdict {
	t.Helper()
	judgment, err := audit.Conduct(audit.Scope{TargetPath: root, Axioms: axioms})
	if err != nil {
		t.Fatalf("unexpected audit error: %v", err)
	}
	return judgment
}

func TestConduct_JudgesProductionWhateverTestsSays(t *testing.T) {
	for _, axiom := range catalog.AvailableAxioms() {
		t.Run("TEST-05 "+axiom+" judges every production file whatever tests says", func(t *testing.T) {
			assertKeepsProductionWhole(t, axiom)
		})
	}
}

// assertKeepsProductionWhole checks that an enforced axiom reports the same violations in a
// production file that breaks it under every tests setting, top or under the axiom.
func assertKeepsProductionWhole(t *testing.T, axiom string) {
	t.Helper()
	files := map[string]string{"go.mod": goMod, "cart/walker.go": walkerSource, "cart/box.go": everyBreachTestSource, "cart/label_test.go": labelTestSource}
	entry := "axioms:\n  " + axiom + ":\n    enabled: true\n"
	files[".strictly.yaml"] = entry
	root := project(t, files)
	want := judgedIn(root, audited(t, root, audit.Axioms{}), axiom, false)
	if len(want) == 0 {
		t.Fatalf("%s reports nothing in the production file: the fixture does not break it", axiom)
	}
	for _, config := range []string{
		"tests: true\n" + entry,
		"tests: true\n" + entry + "    tests: false\n",
		"tests: false\n" + entry + "    tests: true\n",
		entry + "    tests: false\n",
		entry + "    tests: true\n",
	} {
		files[".strictly.yaml"] = config
		assertProduction(t, files, axiom, config, want)
	}
}

// assertProduction checks that the audit of files, under config, reports the violations want of
// the axiom in production.
func assertProduction(t *testing.T, files map[string]string, axiom, config string, want []string) {
	t.Helper()
	root := project(t, files)
	got := judgedIn(root, audited(t, root, audit.Axioms{}), axiom, false)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%q: got in production:\n%s\nwant:\n%s", config, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestConduct_ASelectionKeepsTheTestsOfEachAxiom(t *testing.T) {
	tests := []struct {
		name    string
		axioms  audit.Axioms
		axiom   string
		config  string
		judging bool
	}{
		{
			"TEST-11 --only keeps tests: false of the axiom it names",
			audit.Axioms{Only: audit.Selection{trust.Axiom}},
			trust.Axiom,
			"tests: true\naxioms:\n  demeter/train-wreck:\n    tests: false\n", false,
		},
		{
			"TEST-11 --only keeps the top tests: true for an axiom that sets none",
			audit.Axioms{Only: audit.Selection{trust.Axiom}},
			trust.Axiom,
			"tests: true\n", true,
		},
		{
			"TEST-11 --only keeps tests: true of the axiom it names",
			audit.Axioms{Only: audit.Selection{trust.Axiom}},
			trust.Axiom,
			"axioms:\n  demeter/train-wreck:\n    tests: true\n", true,
		},
		{
			"TEST-11 --axioms keeps tests: false of the axiom it adds",
			audit.Axioms{Enabled: audit.Selection{primitives.Axiom}},
			primitives.Axiom,
			"tests: true\naxioms:\n  calisthenics/wrap-primitives:\n    tests: false\n", false,
		},
		{
			"TEST-11 --axioms keeps the top tests: true for an axiom that sets none",
			audit.Axioms{Enabled: audit.Selection{primitives.Axiom}},
			primitives.Axiom,
			"tests: true\n", true,
		},
		{
			"TEST-11 --axioms keeps tests: true of the axiom it adds",
			audit.Axioms{Enabled: audit.Selection{primitives.Axiom}},
			primitives.Axiom,
			"axioms:\n  calisthenics/wrap-primitives:\n    tests: true\n", true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertJudgesTheTestFile(t, tt.config, tt.axioms, tt.axiom, tt.judging)
		})
	}
}

// assertJudgesTheTestFile checks that the audit under config, with axioms, reports violations of
// the axiom in the test file exactly when judging is true.
func assertJudgesTheTestFile(t *testing.T, config string, axioms audit.Axioms, axiom string, judging bool) {
	t.Helper()
	root := project(t, map[string]string{
		"go.mod": goMod, "cart/walker.go": walkerSource, "cart/cart_test.go": everyBreachTestSource, ".strictly.yaml": config,
	})
	got := judgedIn(root, audited(t, root, axioms), axiom, true)
	if (len(got) > 0) != judging {
		t.Errorf("got %d violation(s) of %s in the test file, want it judged: %v\n%s", len(got), axiom, judging, strings.Join(got, "\n"))
	}
}

func TestConduct_AnAxiomNotEnforcedReadsNoTestFile(t *testing.T) {
	files := map[string]string{"go.mod": goMod, "ledger/ledger.go": ledgerSource, "ledger/ledger_test.go": ledgerTestSource}
	tests := []struct {
		name   string
		config string
		axioms audit.Axioms
		files  int
	}{
		{
			"TEST-13 an opt-in axiom without enabled: true reads no test file with tests: true",
			"axioms:\n  calisthenics/max-instance-variables:\n    tests: true\n",
			audit.Axioms{},
			1,
		},
		{
			"TEST-13 an axiom --only does not name reads no test file with tests: true",
			"axioms:\n  demeter/train-wreck:\n    tests: true\n",
			audit.Axioms{Only: audit.Selection{branching.Axiom}},
			1,
		},
		{
			"TEST-13 the same opt-in axiom enabled reads the test file",
			"axioms:\n  calisthenics/max-instance-variables:\n    enabled: true\n    tests: true\n",
			audit.Axioms{},
			2,
		},
		{
			"TEST-13 the same axiom named by --only reads the test file",
			"axioms:\n  demeter/train-wreck:\n    tests: true\n",
			audit.Axioms{Only: audit.Selection{trust.Axiom}},
			2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files[".strictly.yaml"] = tt.config
			assertInspects(t, files, tt.axioms, tt.files)
		})
	}
}

// assertInspects checks that the audit of files, with axioms, inspects want artifacts.
func assertInspects(t *testing.T, files map[string]string, axioms audit.Axioms, want int) {
	t.Helper()
	if judgment := audited(t, project(t, files), axioms); !inspects(judgment, want) {
		t.Errorf("got %q, want %d artifact(s) inspected", judgment.Summary(0), want)
	}
}

func TestConduct_JudgesATestFileTargetWithTheAxiomsThatJudgeTests(t *testing.T) {
	t.Run("TEST-19 a test file target is judged by no-else, which judges tests, and by no other", func(t *testing.T) {
		root := project(t, map[string]string{
			"go.mod":              goMod,
			"cart/walker.go":      walkerSource,
			"cart/cart_test.go":   chainedLabelTestSource,
			"cart/.strictly.yaml": "axioms:\n  calisthenics/no-else:\n    tests: true\n",
		})
		judgment := judge(t, root, "cart/cart_test.go")
		if !inspects(judgment, 1) {
			t.Errorf("got %q, want the test file inspected", judgment.Summary(0))
		}
		assertViolations(t, found(t, root, "cart/cart_test.go"), "cart/cart_test.go:7 calisthenics/no-else")
	})
}

// defaultsLeaveTestsOut sets tests: false on each axiom enforced by default, under the top tests: true.
const defaultsLeaveTestsOut = `tests: true
axioms:
  demeter/train-wreck:
    tests: false
  calisthenics/one-level-indentation:
    tests: false
  calisthenics/first-class-collections:
    tests: false
  calisthenics/no-else:
    tests: false
`

func TestConduct_ReadsTestFilesOnlyWhenAnEnforcedAxiomJudgesThem(t *testing.T) {
	files := map[string]string{"go.mod": goMod, "ledger/ledger.go": ledgerSource, "ledger/ledger_test.go": ledgerTestSource}
	tests := []struct {
		name   string
		config string
		files  int
	}{
		{"TEST-12 the top tests: true reads and counts the test file", "tests: true\n", 2},
		{"TEST-12 one enforced axiom with tests: true reads and counts the test file", "axioms:\n  calisthenics/no-else:\n    tests: true\n", 2},
		{"TEST-12 every enforced axiom with tests: false under the top tests: true reads no test file", defaultsLeaveTestsOut, 1},
		{"TEST-12 no tests anywhere reads no test file", "", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files[".strictly.yaml"] = tt.config
			assertInspects(t, files, audit.Axioms{}, tt.files)
		})
	}
}

// noneEnabled sets enabled: false on each of the axioms, after the top lines of a configuration.
func noneEnabled(top string) string {
	var config strings.Builder
	config.WriteString(top + "axioms:\n")
	for _, axiom := range catalog.AvailableAxioms() {
		config.WriteString("  " + axiom + ":\n    enabled: false\n")
	}
	return config.String()
}

// brokenSource cannot be parsed: an audit that reads it reports it as an Omission.
const brokenSource = "package cart\n\nfunc broken( {\n"

// unjudged audits a project of a file that cannot be parsed and a test file under a configuration,
// and returns the error of the audit.
func unjudged(t *testing.T, config string, axioms audit.Axioms) error {
	t.Helper()
	root := project(t, map[string]string{"go.mod": goMod, "cart/broken.go": brokenSource, "cart/cart_test.go": labelTestSource, ".strictly.yaml": config})
	_, err := audit.Conduct(audit.Scope{TargetPath: root, Axioms: axioms})
	return err
}

func TestConduct_JudgesNothingWhenNoAxiomIsEnforced(t *testing.T) {
	t.Run("TEST-23 every axiom disabled reads no Go file and returns ErrNothingEnforced", func(t *testing.T) {
		if err := unjudged(t, noneEnabled(""), audit.Axioms{}); !errors.Is(err, audit.ErrNothingEnforced) {
			t.Errorf("got %v, want %v before the unparsable file is read", err, audit.ErrNothingEnforced)
		}
	})

	tops := []struct{ name, top string }{
		{"the top tests: true", "tests: true\n"},
		{"the top tests: false", "tests: false\n"},
		{"no tests anywhere", ""},
	}
	for _, tt := range tops {
		t.Run("TEST-25 "+tt.name+" leaves nothing to judge", func(t *testing.T) {
			assertNothingEnforced(t, noneEnabled(tt.top))
		})
	}

	t.Run("TEST-25 tests: true under a disabled axiom leaves nothing to judge", func(t *testing.T) {
		disabled := branching.Axiom + ":\n    enabled: false\n"
		config := strings.Replace(noneEnabled(""), disabled, disabled+"    tests: true\n", 1)
		if err := unjudged(t, config, audit.Axioms{}); !errors.Is(err, audit.ErrNothingEnforced) {
			t.Errorf("got %v, want %v", err, audit.ErrNothingEnforced)
		}
	})

	selections := []struct {
		name   string
		axioms audit.Axioms
	}{
		{"TEST-23 --axioms bringing one axiom back judges with it", audit.Axioms{Enabled: audit.Selection{branching.Axiom}}},
		{"TEST-23 --only naming one axiom judges with it", audit.Axioms{Only: audit.Selection{branching.Axiom}}},
	}
	for _, tt := range selections {
		t.Run(tt.name, func(t *testing.T) {
			assertJudgesWith(t, tt.axioms)
		})
	}

	failures := []struct {
		name   string
		config string
		axioms audit.Axioms
	}{
		{"TEST-23 an invalid configuration still fails first", noneEnabled("tests: maybe\n"), audit.Axioms{}},
		{"TEST-23 an unknown axiom still fails first", noneEnabled(""), audit.Axioms{Only: audit.Selection{"calisthenics/no-such-axiom"}}},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			assertFailsFirst(t, tt.config, tt.axioms)
		})
	}
}

// assertNothingEnforced checks that the audit under config, with no axiom selected, finds nothing
// to judge.
func assertNothingEnforced(t *testing.T, config string) {
	t.Helper()
	if err := unjudged(t, config, audit.Axioms{}); !errors.Is(err, audit.ErrNothingEnforced) {
		t.Errorf("got %v, want %v", err, audit.ErrNothingEnforced)
	}
}

// assertJudgesWith checks that the audit with every axiom disabled runs once axioms brings one back.
func assertJudgesWith(t *testing.T, axioms audit.Axioms) {
	t.Helper()
	if err := unjudged(t, noneEnabled(""), axioms); err != nil {
		t.Errorf("unexpected audit error: %v", err)
	}
}

// assertFailsFirst checks that the audit under config, with axioms, fails on the configuration or
// the selection before it finds nothing to judge.
func assertFailsFirst(t *testing.T, config string, axioms audit.Axioms) {
	t.Helper()
	if err := unjudged(t, config, axioms); err == nil || errors.Is(err, audit.ErrNothingEnforced) {
		t.Errorf("got %v, want the error of the configuration or the selection", err)
	}
}

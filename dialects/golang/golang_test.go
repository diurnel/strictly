package golang_test

import (
	"slices"
	"testing"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

func TestInspect_ExtractsTypesAndFluentMethods(t *testing.T) {
	src := []byte(`
package store

type QueryBuilder struct {
	table string
	limit int
}

func (q *QueryBuilder) Where(cond string) *QueryBuilder {
	return q
}

func (q *QueryBuilder) Execute() []string {
	return nil
}
`)

	art, err := golang.Inspect("query.go", src)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	types := typesIn(art)
	if len(types) != 1 {
		t.Fatalf("got %d types, want 1", len(types))
	}
	if types[0].Name != "QueryBuilder" {
		t.Errorf("got type name %q, want QueryBuilder", types[0].Name)
	}

	owned := art.FieldsOwnedBy("QueryBuilder")
	if !owned["table"] || !owned["limit"] {
		t.Errorf("expected fields 'table' and 'limit' to be indexed, got %+v", owned)
	}

	fluent := art.FluentMethods()
	if !fluent["Where"] {
		t.Errorf("expected 'Where' to be detected as a fluent method (returns *QueryBuilder)")
	}
	if fluent["Execute"] {
		t.Errorf("did not expect 'Execute' to be marked as fluent (returns []string)")
	}
}

func TestInspect_ExtractsCallChainsAndPackageScope(t *testing.T) {
	src := []byte(`
package checkout

import (
	"fmt"
	"net/http"
)

type Customer struct {
	wallet *Wallet
}

func (c *Customer) Pay(amount float64) {
	c.wallet.Deduct(amount)
}

func Checkout(customer *Customer) {
	fmt.Println("starting checkout")
	http.DefaultClient.Get("https://example.com")
	customer.GetWallet().TakeMoney(50.0)
}
`)

	art, err := golang.Inspect("checkout.go", src)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	pay := findBehavior(t, art, "Pay")
	if pay.OwnerType() != "Customer" || receiverOf(pay.Signature).Alias != "c" {
		t.Errorf("got owner (%s, %s), want (Customer, c)", pay.OwnerType(), receiverOf(pay.Signature).Alias)
	}
	paid := chainsIn(pay)
	if len(paid) != 1 {
		t.Fatalf("got %d chains in Pay, want 1", len(paid))
	}
	if paid[0].Initiator != "c" || len(paid[0].Steps) != 2 {
		t.Errorf("unexpected chain in Pay: %+v", paid[0])
	}

	checkout := findBehavior(t, art, "Checkout")
	chains := chainsIn(checkout)
	if len(chains) != 3 {
		t.Fatalf("got %d chains in Checkout, want 3", len(chains))
	}

	// 1. fmt.Println -> package call
	if !chains[0].IsPackageCall || chains[0].Initiator != "fmt" {
		t.Errorf("expected fmt.Println to be marked as package call, got %+v", chains[0])
	}

	// 2. http.DefaultClient.Get -> package call
	if !chains[1].IsPackageCall || chains[1].Initiator != "http" {
		t.Errorf("expected http.DefaultClient.Get to be marked as package call, got %+v", chains[1])
	}

	// 3. customer.GetWallet().TakeMoney() -> object collaboration chain (2 steps)
	trainWreck := chains[2]
	if trainWreck.IsPackageCall {
		t.Errorf("did not expect customer chain to be marked as package call")
	}
	if trainWreck.Initiator != "customer" || len(trainWreck.Steps) != 2 {
		t.Errorf("expected customer.[GetWallet TakeMoney], got %+v", trainWreck)
	}
}

func TestInspect_ExtractsNestedBlocksAndElseBranches(t *testing.T) {
	src := []byte(`
package billing

func Process(items []int) int {
	total := 0
	for _, item := range items {
		if item > 0 {
			total += item
		} else {
			total -= item
		}
	}
	return total
}
`)

	art, err := golang.Inspect("billing.go", src)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	fn := findBehavior(t, art, "Process")
	blocks := blocksIn(fn)
	if len(blocks) != 1 || blocks[0].Kind != artifact.BlockLoop {
		t.Fatalf("expected 1 top-level LOOP block, got %+v", blocks)
	}

	loopBlock := blocks[0]
	children := childrenOf(loopBlock)
	if len(children) != 1 || children[0].Kind != artifact.BlockIf {
		t.Fatalf("expected 1 nested IF block inside loop, got %+v", children)
	}

	ifBlock := children[0]
	if elseBranch, found := ifBlock.Else(); !found || elseBranch.At.Line == 0 {
		t.Errorf("expected an else branch with a valid line, got %+v", ifBlock)
	}
}

func findBehavior(t *testing.T, art *artifact.Artifact, name string) artifact.Behavior {
	t.Helper()
	behaviors := slices.Collect(art.AllBehaviors())
	at := slices.IndexFunc(behaviors, func(b artifact.Behavior) bool { return b.Name == name })
	if at < 0 {
		t.Fatalf("behavior %q not found in artifact", name)
	}
	return behaviors[at]
}

func TestInspect_RecordsTheParametersAsWritten(t *testing.T) {
	t.Run("WRAP-07 WRAP-09 records the pointers and leaves variadic parameters without a primitive", func(t *testing.T) {
		src := []byte(`
package shop

type Cart struct{}

func F(a *int, b **int, c int, e *Cart, d ...int) {}

func G(*int, (*string)) {}
`)
		art, err := golang.Inspect("shop.go", src)
		if err != nil {
			t.Fatalf("unexpected parse error: %v", err)
		}

		want := []artifact.Input{
			{Name: "a", Primitive: "int", Pointers: 1},
			{Name: "b", Primitive: "int", Pointers: 2},
			{Name: "c", Primitive: "int", Pointers: 0},
			{Name: "e", Primitive: "", Pointers: 1},
			{Name: "d", Primitive: "", Pointers: 0},
		}
		assertWritten(t, findBehavior(t, art, "F"), want)
		if variadic := inputsOf(findBehavior(t, art, "F"))[4]; variadic.Type.Shape != artifact.ShapeOpaque {
			t.Errorf("variadic parameter: got shape %q, want %q", variadic.Type.Shape, artifact.ShapeOpaque)
		}

		assertWritten(t, findBehavior(t, art, "G"), []artifact.Input{
			{Primitive: "int", Pointers: 1},
			{Primitive: "string", Pointers: 1},
		})
	})
}

// assertWritten compares the name, the primitive and the pointers of each parameter of a behavior.
func assertWritten(t *testing.T, behavior artifact.Behavior, want []artifact.Input) {
	t.Helper()
	inputs := inputsOf(behavior)
	if len(inputs) != len(want) {
		t.Fatalf("%s: got %d parameters, want %d", behavior.Name, len(inputs), len(want))
	}
	for i, input := range inputs {
		assertInput(t, behavior.Name, i, input, want[i])
	}
}

// assertInput compares the name, the primitive and the pointers of the parameter at position of
// a behavior.
func assertInput(t *testing.T, behavior string, position int, input, want artifact.Input) {
	t.Helper()
	if input.Name != want.Name || input.Primitive != want.Primitive || input.Pointers != want.Pointers {
		t.Errorf("%s parameter %d: got name %q, primitive %q, %d pointers; want name %q, primitive %q, %d pointers",
			behavior, position, input.Name, input.Primitive, input.Pointers, want.Name, want.Primitive, want.Pointers)
	}
}

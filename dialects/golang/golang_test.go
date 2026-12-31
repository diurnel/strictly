package golang_test

import (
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

	if len(art.Contents.Types) != 1 {
		t.Fatalf("got %d types, want 1", len(art.Contents.Types))
	}
	if art.Contents.Types[0].Name != "QueryBuilder" {
		t.Errorf("got type name %q, want QueryBuilder", art.Contents.Types[0].Name)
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
	if pay.OwnerType() != "Customer" || pay.Signature.Receiver.Alias != "c" {
		t.Errorf("got owner (%s, %s), want (Customer, c)", pay.OwnerType(), pay.Signature.Receiver.Alias)
	}
	if len(pay.Body.Chains) != 1 {
		t.Fatalf("got %d chains in Pay, want 1", len(pay.Body.Chains))
	}
	if pay.Body.Chains[0].Initiator != "c" || len(pay.Body.Chains[0].Steps) != 2 {
		t.Errorf("unexpected chain in Pay: %+v", pay.Body.Chains[0])
	}

	checkout := findBehavior(t, art, "Checkout")
	if len(checkout.Body.Chains) != 3 {
		t.Fatalf("got %d chains in Checkout, want 3", len(checkout.Body.Chains))
	}

	// 1. fmt.Println -> package call
	if !checkout.Body.Chains[0].IsPackageCall || checkout.Body.Chains[0].Initiator != "fmt" {
		t.Errorf("expected fmt.Println to be marked as package call, got %+v", checkout.Body.Chains[0])
	}

	// 2. http.DefaultClient.Get -> package call
	if !checkout.Body.Chains[1].IsPackageCall || checkout.Body.Chains[1].Initiator != "http" {
		t.Errorf("expected http.DefaultClient.Get to be marked as package call, got %+v", checkout.Body.Chains[1])
	}

	// 3. customer.GetWallet().TakeMoney() -> object collaboration chain (2 steps)
	trainWreck := checkout.Body.Chains[2]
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
	if len(fn.Body.Blocks) != 1 || fn.Body.Blocks[0].Kind != artifact.BlockLoop {
		t.Fatalf("expected 1 top-level LOOP block, got %+v", fn.Body.Blocks)
	}

	loopBlock := fn.Body.Blocks[0]
	if len(loopBlock.Children) != 1 || loopBlock.Children[0].Kind != artifact.BlockIf {
		t.Fatalf("expected 1 nested IF block inside loop, got %+v", loopBlock.Children)
	}

	ifBlock := loopBlock.Children[0]
	if elseBranch, found := ifBlock.Else(); !found || elseBranch.At.Line == 0 {
		t.Errorf("expected an else branch with a valid line, got %+v", ifBlock)
	}
}

func findBehavior(t *testing.T, art *artifact.Artifact, name string) artifact.Behavior {
	t.Helper()
	for _, b := range art.Contents.Behaviors {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("behavior %q not found in artifact", name)
	return artifact.Behavior{}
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
		if variadic := findBehavior(t, art, "F").Signature.Inputs[4]; variadic.Type.Shape != artifact.ShapeOpaque {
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
	inputs := behavior.Signature.Inputs
	if len(inputs) != len(want) {
		t.Fatalf("%s: got %d parameters, want %d", behavior.Name, len(inputs), len(want))
	}
	for i, input := range inputs {
		if input.Name != want[i].Name || input.Primitive != want[i].Primitive || input.Pointers != want[i].Pointers {
			t.Errorf("%s parameter %d: got name %q, primitive %q, %d pointers; want name %q, primitive %q, %d pointers",
				behavior.Name, i, input.Name, input.Primitive, input.Pointers, want[i].Name, want[i].Primitive, want[i].Pointers)
		}
	}
}

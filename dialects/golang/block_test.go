package golang_test

import (
	"fmt"
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// shapeOf renders a block tree as "KIND(children)", with the else branch after a slash.
func shapeOf(blocks iter.Seq[artifact.Block]) string {
	var rendered []string
	for block := range blocks {
		rendered = append(rendered, shapeOfBlock(block))
	}
	return strings.Join(rendered, " ")
}

func shapeOfBlock(block artifact.Block) string {
	shape := string(block.Kind)
	if len(block.Children) > 0 {
		shape += "(" + shapeOf(block.AllChildren()) + ")"
	}
	if block.ElseBranch != nil {
		shape += "/" + shapeOfBlock(*block.ElseBranch)
	}
	return shape
}

func blocksOf(t *testing.T, body string) string {
	t.Helper()
	art, err := golang.Inspect("flow.go", []byte("package flow\n\nfunc F(xs []int, ch chan int, v any) {\n"+body+"\n}\n"))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	return shapeOf(findBehavior(t, art, "F").AllBlocks())
}

func TestInspect_ExtractsControlBlocks(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "statements inside a case are children of the switch",
			body: `switch len(xs) { case 0: if v == nil { return }; default: for range xs {} }`,
			want: "SWITCH(IF LOOP)",
		},
		{
			name: "statements inside a type switch case are children of the switch",
			body: `switch v.(type) { case int: if len(xs) > 0 { return } }`,
			want: "SWITCH(IF)",
		},
		{
			name: "select is a block and its clauses hold children",
			body: `select { case x := <-ch: if x > 0 { return }; default: }`,
			want: "SELECT(IF)",
		},
		{
			name: "a closure keeps the depth of where it is written",
			body: `for range xs { func() { if v == nil { return } }() }`,
			want: "LOOP(IF)",
		},
		{
			name: "a closure at the top of a function adds no level",
			body: `run := func() { if v == nil { return } }; run()`,
			want: "IF",
		},
		{
			name: "closures in go, defer, return values and arguments are seen",
			body: `go func() { for range xs {} }(); defer func() { if v == nil {} }(); apply(func() { switch {} })`,
			want: "LOOP IF SWITCH",
		},
		{
			name: "a bare block and a label are transparent",
			body: `{ if v == nil {} }; outer: for range xs { continue outer }`,
			want: "IF LOOP",
		},
		{
			name: "a closure in the header of a statement belongs to the level of the statement",
			body: `if ok(func() { for range xs {} }) { return }`,
			want: "LOOP IF",
		},
		{
			name: "else if chains keep every branch",
			body: `if len(xs) == 0 { for range xs {} } else if v == nil { return } else { if ch == nil {} }`,
			want: "IF(LOOP)/IF/IF(IF)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertBlocks(t, tt.body, tt.want)
		})
	}
}

// assertBlocks checks that the blocks of body render as want.
func assertBlocks(t *testing.T, body, want string) {
	t.Helper()
	if got := blocksOf(t, body); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func chainsOf(t *testing.T, body string) []string {
	t.Helper()
	src := "package flow\n\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n\nfunc (c *Cart) F(orders []Order, v any) {\n" + body + "\n}\n"
	art, err := golang.Inspect("flow.go", []byte(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	chains := chainsIn(findBehavior(t, art, "F"))
	rendered := make([]string, 0, len(chains))
	for _, chain := range chains {
		rendered = append(rendered, chain.Expression())
	}
	return rendered
}

func TestInspect_ExtractsCallChains(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "a chain inside the arguments of another call",
			body: `fmt.Println(c.Wallet().Pocket().Money())`,
			want: []string{"fmt.Println", "c.Wallet.Pocket.Money"},
		},
		{
			name: "a chain inside the arguments of a hop of another chain",
			body: `c.Pay(c.Wallet().Balance()).Confirm()`,
			want: []string{"c.Pay.Confirm", "c.Wallet.Balance"},
		},
		{
			name: "a chain inside a closure",
			body: `c.Each(func(o Order) { o.Customer().Wallet().Open() })`,
			want: []string{"c.Each", "o.Customer.Wallet.Open"},
		},
		{
			name: "indexing, parentheses, dereference and assertion are transparent",
			body: `orders[0].Customer().Wallet(); (*c).Wallet().Open(); v.(Order).Customer().Wallet()`,
			want: []string{"orders.Customer.Wallet", "c.Wallet.Open", "v.Customer.Wallet"},
		},
		{
			name: "a chain inside an index expression",
			body: `orders[c.Wallet().Position()].Ship()`,
			want: []string{"orders.Ship", "c.Wallet.Position"},
		},
		{
			name: "a chain that starts at a function result or a composite literal",
			body: `load().Customer().Wallet(); Order{}.Customer().Wallet()`,
			want: []string{"load.Customer.Wallet", "Order.Customer.Wallet"},
		},
		{
			name: "a chain of field reads is recorded from two hops on, also where it is assigned to",
			body: `_ = c.wallet.pocket.coins; _ = c.owner; orders[0].customer.name = "x"`,
			want: []string{"c.wallet.pocket.coins", "orders.customer.name"},
		},
		{
			name: "a chain that starts at a called function literal starts at func",
			body: `func() *Cart { return c }().Wallet().Open()`,
			want: []string{"func.Wallet.Open"},
		},
		{
			name: "a plain function call is not a chain",
			body: `load(); func() {}()`,
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertChains(t, tt.body, tt.want)
		})
	}
}

// assertChains checks that the chains of body render as want.
func assertChains(t *testing.T, body string, want []string) {
	t.Helper()
	got := chainsOf(t, body)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestInspect_PackageCallIsOnlyABareImportedName(t *testing.T) {
	src := "package flow\n\nimport \"fmt\"\n\nfunc F(fmts []Order) {\n\tfmt.Sprint(1)\n\tfmts[0].Customer().Wallet()\n}\n"
	art, err := golang.Inspect("flow.go", []byte(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	chains := chainsIn(findBehavior(t, art, "F"))
	if len(chains) != 2 || !chains[0].IsPackageCall || chains[1].IsPackageCall {
		t.Fatalf("got %+v, want a package call followed by an object chain", chains)
	}
}

func TestInspect_GivesEachChainTheTypeItStartsAt(t *testing.T) {
	const src = `package flow

type Cart struct{ wallet Wallet }

func (c *Cart) F(orders []Order, v any) {
	c.wallet.Pocket().Open()
	orders[0].customer.Name()
	w := c.wallet
	w.pocket.coins.Count()
	made := load()
	made.Ship().Track()
	received := <-queue
	received.Ship().Track()
	v.(Order).customer.Name()
	c.wallet.owner.(*Cart).wallet.Pocket()
	unknown := min(1, 2)
	unknown.Ship().Track()
}
`
	art, err := golang.Inspect("flow.go", []byte(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	chains := chainsIn(findBehavior(t, art, "F"))
	got := make([]string, 0, len(chains))
	for _, chain := range chains {
		route := chain.Route
		root := route.Root
		got = append(got, fmt.Sprintf("%s %s %s", root.Shape, root.Name, strings.Join(stepsOf(route), " ")))
	}
	want := []string{
		"NAMED Cart wallet Pocket() Open()",
		"NAMED Order customer Name()",
		"NAMED Cart wallet pocket coins Count()",
		"RESULT load Ship() Track()",
		"VARIABLE queue [<] Ship() Track()",
		"NAMED Order customer Name()",
		"NAMED Cart wallet Pocket()",
		"  Ship() Track()",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("routes\n got: %q\nwant: %q", got, want)
	}
}

func TestInspect_ReadsTheInitializersOfPackageVariables(t *testing.T) {
	const src = `package flow

var limit = 10

var handle = func(c *Cart) {
	for range c.items {
		if c.owner == "" {
			return
		}
	}
	c.Wallet().Pocket().Open()
}

var routes = map[string]func(*Cart){
	"clear": func(c *Cart) { c.items = append(c.items, 1) },
}
`
	art, err := golang.Inspect("flow.go", []byte(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if behaviors := slices.Collect(art.AllBehaviors()); len(behaviors) != 2 {
		t.Fatalf("got %d behaviors, want one for each initializer that does something", len(behaviors))
	}
	handle := findBehavior(t, art, "handle")
	if got := shapeOf(handle.AllBlocks()); got != "LOOP(IF)" {
		t.Errorf("blocks of handle: got %q, want %q", got, "LOOP(IF)")
	}
	if len(chainsIn(handle)) != 1 || len(handlingsIn(handle)) != 1 {
		t.Errorf("handle: got %d chains and %d handlings, want 1 and 1", len(chainsIn(handle)), len(handlingsIn(handle)))
	}
	if routes := findBehavior(t, art, "routes"); len(handlingsIn(routes)) != 1 {
		t.Errorf("routes: got %d handlings, want the append inside the table", len(handlingsIn(routes)))
	}
}

package golang_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

const cartPreamble = `
package shop

import (
	"slices"
	"sort"

	"example.com/acme/shop"
)

type Item struct{ Price int }

type Cart struct {
	owner  string
	items  []Item
	prices map[string]int
}

type Order struct{ cart Cart }

var shared = &Cart{}
`

// handlingsOf inspects body as the content of a file that already declares Cart and Order,
// and renders each Handling of the named behavior as "KIND Root.path".
func handlingsOf(t *testing.T, behavior, body string) []string {
	t.Helper()
	art, err := golang.Inspect("shop.go", []byte(cartPreamble+body))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	handlings := handlingsIn(findBehavior(t, art, behavior))
	rendered := make([]string, 0, len(handlings))
	for _, h := range handlings {
		rendered = append(rendered, fmt.Sprintf("%s %s.%s", h.Kind, rootOf(h.Subject), strings.Join(stepsOf(h.Subject), ".")))
	}
	return rendered
}

// rootOf renders where an Access starts: a type, or the function whose result it is.
func rootOf(access artifact.Access) string {
	root := access.Root
	if root.Shape == artifact.ShapeResult {
		return root.Name + "()"
	}
	return root.Name
}

func TestInspect_RecordsHandlingsOfFields(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "append to a receiver field is a mutation",
			body: `func (c *Cart) F(i Item) { c.items = append(c.items, i) }`,
			want: []string{"MUTATION Cart.items"},
		},
		{
			name: "element write, compound write and increment are mutations",
			body: `func (c *Cart) F() { c.prices["a"] = 1; c.prices["a"] += 2; c.prices["a"]++ }`,
			want: []string{"MUTATION Cart.prices", "MUTATION Cart.prices", "MUTATION Cart.prices"},
		},
		{
			name: "delete, clear and copy are mutations",
			body: `func (c *Cart) F(src []Item) { delete(c.prices, "a"); clear(c.items); copy(c.items, src) }`,
			want: []string{"MUTATION Cart.prices", "MUTATION Cart.items", "MUTATION Cart.items"},
		},
		{
			name: "reslicing the field onto itself is a mutation",
			body: `func (c *Cart) F() { c.items = c.items[1:] }`,
			want: []string{"MUTATION Cart.items"},
		},
		{
			name: "removal idiom reports the append",
			body: `func (c *Cart) F(i int) { c.items = append(c.items[:i], c.items[i+1:]...) }`,
			want: []string{"MUTATION Cart.items"},
		},
		{
			name: "range, range over len and counted loop are iterations",
			body: `func (c *Cart) F() {
				for range c.items {}
				for range len(c.items) {}
				for i := 0; i < len(c.items); i++ {}
			}`,
			want: []string{"ITERATION Cart.items", "ITERATION Cart.items", "ITERATION Cart.items"},
		},
		{
			name: "toolkit functions mutate or aggregate",
			body: `func (c *Cart) F(i Item) bool {
				sort.Slice(c.items, func(a, b int) bool { return a < b })
				slices.Reverse(c.items)
				return slices.Contains(c.items, i)
			}`,
			want: []string{"MUTATION Cart.items", "MUTATION Cart.items", "AGGREGATION Cart.items"},
		},
		{
			name: "size, emptiness, point reads, replacement and delegation are not handlings",
			body: `func (c *Cart) F(other []Item) (Item, int) {
				if c.items == nil || len(c.items) == 0 || cap(c.items) == 0 { c.items = make([]Item, 0) }
				c.items = other
				c.items = nil
				price, ok := c.prices["a"]
				_ = ok
				tail := c.items[1:]
				_ = tail
				return c.items[0], price
			}`,
			want: nil,
		},
		{
			name: "local slices and parameters are not fields",
			body: `func F(items []Item) { local := []Item{}; local = append(local, items...); for range items {} }`,
			want: nil,
		},
		{
			name: "a variable of unknown type is not resolved",
			body: `func F(v any) { c := v.(interface{ get() *Cart }); d := <-make(chan *Cart); d.items = nil; _ = c }`,
			want: nil,
		},
		{
			name: "the result of a function or of a method is followed",
			body: `func load() *Cart { return nil }
			func (o *Order) F(r Repo) {
				c := load()
				c.items = append(c.items, Item{})
				clear(r.Cart().items)
				clear(shop.Load().items)
			}`,
			want: []string{"MUTATION load().items", "MUTATION Repo.Cart().items", "MUTATION Load().items"},
		},
		{
			name: "the first of several results is followed",
			body: `func F(r Repo) { c, err := r.Find(); _ = err; clear(c.items); clear(err.items) }`,
			want: []string{"MUTATION Repo.Find().items"},
		},
		{
			name: "a call through a variable gives what its function type returns; a builtin gives nothing",
			body: `func F(load func() *Cart, opaque func()) {
				a := load(); clear(a.items)
				b := new(Cart); clear(b.items)
				c := min(1, 2); _ = c
				d := opaque; _ = d
				make := func() *Cart { return nil }; e := make(); clear(e.items)
			}`,
			want: []string{"MUTATION Cart.items", "MUTATION Cart.items", "MUTATION Cart.items"},
		},
		{
			name: "a type assertion and a channel receive give the type they name",
			body: `func F(v any, queue chan *Cart, done <-chan struct{}) {
				a := v.(*Cart); clear(a.items)
				b, ok := v.(Cart); _ = ok; clear(b.items)
				c := <-queue; clear(c.items)
				for d := range queue { clear(d.items) }
				<-done
			}`,
			want: []string{"MUTATION Cart.items", "MUTATION Cart.items", "MUTATION Cart.items", "MUTATION Cart.items"},
		},
		{
			name: "a range variable is an element of the collection",
			body: `type Shop struct{ carts []Cart }
			func (s *Shop) F(orders []Order, byName map[string]*Cart) {
				for _, o := range orders { clear(o.cart.items) }
				for _, c := range byName { clear(c.items) }
				for _, c := range s.carts { clear(c.items) }
				for i := range s.carts { clear(s.carts[i].items) }
			}`,
			want: []string{
				"MUTATION Order.cart.items",
				"MUTATION Cart.items",
				"ITERATION Shop.carts", "MUTATION Shop.carts.[].items",
				"ITERATION Shop.carts", "MUTATION Shop.carts.[].items",
			},
		},
		{
			name: "elements of local collections have known types",
			body: `func F() {
				made := make([]Cart, 1)
				for _, c := range made { clear(c.items) }
				literal := []*Cart{{}}
				clear(literal[0].items)
				var declared map[string]Cart
				v, ok := declared["a"]
				_ = ok
				clear(v.items)
			}`,
			want: []string{"MUTATION Cart.items", "MUTATION Cart.items", "MUTATION Cart.items"},
		},
		{
			name: "a name declared in an inner scope shadows only until the scope ends",
			body: `func (c *Cart) F() {
				apply(func(c int) { _ = c })
				if c := 1; c > 0 { _ = c }
				{ c := Order{}; clear(c.cart.items) }
				for _, c := range []int{1} { _ = c }
				clear(c.items)
			}`,
			want: []string{"MUTATION Order.cart.items", "MUTATION Cart.items"},
		},
		{
			name: "an assignment inside a closure or a block changes the outer variable",
			body: `func (c *Cart) F(o *Order) {
				alias := c
				func() { alias = nil }()
				clear(alias.items)
				other := c
				if true { other = &o.cart }
				clear(other.items)
			}`,
			want: []string{"MUTATION Order.cart.items"},
		},
		{
			name: "parameters, constructed values and package variables have known types",
			body: `func F(p *Cart) {
				a := Cart{}
				b := &Cart{}
				c := new(Cart)
				var d Cart
				for range p.items {}
				for range a.items {}
				for range b.items {}
				for range c.items {}
				for range d.items {}
				for range shared.items {}
			}`,
			want: []string{
				"ITERATION Cart.items", "ITERATION Cart.items", "ITERATION Cart.items",
				"ITERATION Cart.items", "ITERATION Cart.items", "ITERATION shared.items",
			},
		},
		{
			name: "nested field paths keep every step",
			body: `func (o *Order) F() { for range o.cart.items {} }`,
			want: []string{"ITERATION Order.cart.items"},
		},
		{
			name: "local aliases are followed, including pointers and intermediate structs",
			body: `func (o *Order) F(i Item) {
				items := o.cart.items
				items = append(items, i)
				for range items {}
				p := &o.cart.prices
				(*p)["a"] = 1
				cart := o.cart
				clear(cart.items)
			}`,
			want: []string{
				"MUTATION Order.cart.items", "ITERATION Order.cart.items",
				"MUTATION Order.cart.prices", "MUTATION Order.cart.items",
			},
		},
		{
			name: "an alias ends when the variable receives something else",
			body: `func (c *Cart) F(other []Item) { items := c.items; items = other; items = append(items, Item{}) }`,
			want: nil,
		},
		{
			name: "closures are inspected as part of the enclosing behavior",
			body: `func (c *Cart) F() func() { return func() { for range c.items {} } }`,
			want: []string{"ITERATION Cart.items"},
		},
		{
			name: "a loop variable shadows a known variable",
			body: `func (c *Cart) F(carts []struct{ items []Item }) { for _, c := range carts { for range c.items {} } }`,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertHandlings(t, tt.body, tt.want)
		})
	}
}

// assertHandlings checks that the handlings of F in body render as want.
func assertHandlings(t *testing.T, body string, want []string) {
	t.Helper()
	got := handlingsOf(t, "F", body)
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestInspect_DescribesTypeShapes(t *testing.T) {
	src := []byte(`
package shop

import (
	"sync"

	billing "example.com/shop/money"
)

type Items []Item
type Lookup = map[string]Item
type Item struct{}
type Stack[T any] struct{ elems []T }

func (s *Stack[T]) Push(v T) {}

type Cart struct {
	sync.Mutex
	*Item
	items   Items
	direct  []Item
	pointer *[]Item
	grid    [3][3]int
	lookup  Lookup
	raw     []byte
	text    [8]rune
	ledger  billing.Ledger
	stack   Stack[Item]
	a, b    int
}
`)
	art, err := golang.Inspect("shop.go", src)
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if art.PackageName != "shop" {
		t.Errorf("got package name %q, want shop", art.PackageName)
	}
	wantImports := []artifact.Import{{Path: "sync"}, {Alias: "billing", Path: "example.com/shop/money"}}
	if imports := slices.Collect(art.AllImports()); fmt.Sprint(imports) != fmt.Sprint(wantImports) {
		t.Errorf("got imports %v, want %v", imports, wantImports)
	}

	types := map[string]artifact.TypeSpec{}
	for spec := range art.AllTypes() {
		types[spec.Name] = spec
	}
	if got := types["Items"]; underlyingOf(got.Definition).Shape != artifact.ShapeCollection || isAlias(got.Definition) {
		t.Errorf("Items: got %+v, want a defined type over a collection", got)
	}
	if got := types["Lookup"]; underlyingOf(got.Definition).Shape != artifact.ShapeCollection || !isAlias(got.Definition) {
		t.Errorf("Lookup: got %+v, want an alias of a collection", got)
	}
	if got := findBehavior(t, art, "Push").OwnerType(); got != "Stack" {
		t.Errorf("generic receiver: got owner %q, want Stack", got)
	}

	ofItems := artifact.CollectionOf(artifact.Named("", "Item"))
	opaque := artifact.Reference{Shape: artifact.ShapeOpaque}
	want := []struct {
		name     string
		ref      artifact.Reference
		embedded bool
	}{
		{"Mutex", artifact.Named("sync", "Mutex"), true},
		{"Item", artifact.Named("", "Item"), true},
		{"items", artifact.Named("", "Items"), false},
		{"direct", ofItems, false},
		{"pointer", ofItems, false},
		{"grid", artifact.CollectionOf(artifact.CollectionOf(artifact.Named("", "int"))), false},
		{"lookup", artifact.Named("", "Lookup"), false},
		{"raw", opaque, false},
		{"text", opaque, false},
		{"ledger", artifact.Named("billing", "Ledger"), false},
		{"stack", artifact.Reference{Shape: artifact.ShapeNamed, Name: "Stack", Arguments: artifact.ArgumentsOf(artifact.Named("", "Item"))}, false},
		{"a", artifact.Named("", "int"), false},
		{"b", artifact.Named("", "int"), false},
	}
	fields := slices.Collect(types["Cart"].AllFields())
	if len(fields) != len(want) {
		t.Fatalf("got %d fields, want %d: %+v", len(fields), len(want), fields)
	}
	for i, w := range want {
		assertField(t, i, fields[i], w.name, w.ref, w.embedded)
	}
}

// assertField checks the name, the type and the embedding of the field at position.
func assertField(t *testing.T, position int, got artifact.FieldSpec, name string, ref artifact.Reference, embedded bool) {
	t.Helper()
	if got.Name != name || got.Type != ref || got.Kind.IsEmbedded() != embedded {
		t.Errorf("field %d: got (%s, %+v, embedded=%v), want (%s, %+v, embedded=%v)",
			position, got.Name, got.Type, got.Kind.IsEmbedded(), name, ref, embedded)
	}
}

// exchangesOf renders what a behavior does to its own parameters ("KIND #position") and the
// fields it hands over to other functions ("Root.path => callee @position").
func exchangesOf(t *testing.T, behavior, body string) (intakes, handovers []string) {
	t.Helper()
	art, err := golang.Inspect("shop.go", []byte(cartPreamble+body))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	seen := findBehavior(t, art, behavior)
	traffic := seen.Traffic
	for _, intake := range intakesIn(traffic.Intakes) {
		intakes = append(intakes, fmt.Sprintf("%s #%d%s", intake.Kind, intake.Position, convertedTo(intake.Via)))
	}
	for _, h := range handoversIn(seen) {
		handovers = append(handovers, fmt.Sprintf("%s.%s%s => %s.%s @%d",
			rootOf(h.Subject), strings.Join(stepsOf(h.Subject), "."), convertedTo(h.Subject.Via),
			rootOf(h.Through), strings.Join(stepsOf(h.Through), "."), h.Position))
	}
	return intakes, handovers
}

// convertedTo renders the type a value is converted to; nothing when it is not converted.
func convertedTo(via artifact.Reference) string {
	if via.Name == "" {
		return ""
	}
	return " as " + via.Name
}

func TestInspect_RecordsWhatIsDoneToParameters(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "mutation, iteration and aggregation of a parameter",
			body: `func F(items []Item, prices map[string]int, seen []int) {
				sort.Slice(items, func(i, j int) bool { return true })
				for range prices {}
				_ = slices.Contains(seen, 1)
			}`,
			want: []string{"MUTATION #0", "ITERATION #1", "AGGREGATION #2"},
		},
		{
			name: "positions count every name and skip the receiver",
			body: `func (c *Cart) F(a, b []Item, _ int, last []Item) { clear(b); clear(last) }`,
			want: []string{"MUTATION #1", "MUTATION #3"},
		},
		{
			name: "element write, append, counted loop and range over len",
			body: `func F(items []Item, more []Item, counted []Item, sized []Item) {
				items[0] = Item{}
				more = append(more, Item{})
				for i := 0; i < len(counted); i++ {}
				for range len(sized) {}
			}`,
			want: []string{"MUTATION #0", "MUTATION #1", "ITERATION #2", "ITERATION #3"},
		},
		{
			name: "through a pointer, a slice of it and a local alias",
			body: `func F(p *[]Item, items []Item, aliased []Item) {
				*p = append(*p, Item{})
				for range items[1:] {}
				xs := aliased
				clear(xs)
			}`,
			want: []string{"MUTATION #0", "ITERATION #1", "MUTATION #2"},
		},
		{
			name: "reading, measuring, storing and passing on are not handlings",
			body: `func (c *Cart) F(items []Item, other []Item) int {
				c.items = items
				forward(other)
				return len(items) + items[0].Price
			}`,
			want: nil,
		},
		{
			name: "a name that shadows the parameter is not the parameter",
			body: `func F(items []Item) {
				if items := []Item{}; len(items) == 0 { clear(items) }
				func(items []Item) { clear(items) }(nil)
			}`,
			want: nil,
		},
		{
			name: "a parameter that receives something else stops being the parameter",
			body: `func F(items []Item) { items = nil; clear(items) }`,
			want: nil,
		},
		{
			name: "the receiver has a position of its own, and a converted parameter counts on condition",
			body: `func (b byPrice) F(items []Item) { clear(b); sort.Sort(byPrice(items)) }`,
			want: []string{"MUTATION #-1", "MUTATION #0 as byPrice"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertIntakes(t, tt.body, tt.want)
		})
	}
}

// assertIntakes checks that what F in body does to its own parameters renders as want.
func assertIntakes(t *testing.T, body string, want []string) {
	t.Helper()
	got, _ := exchangesOf(t, "F", body)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestInspect_RecordsFieldsHandedOver(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "to a function of the package, of another package and to a method",
			body: `func (c *Cart) F(r Repo) {
				order(c.items)
				shop.Order(1, c.prices)
				r.Save(c.items, c.owner)
			}`,
			want: []string{
				"Cart.items => order(). @0",
				"Cart.prices => Order(). @1",
				"Cart.items => Repo.Save() @0",
				"Cart.owner => Repo.Save() @1",
			},
		},
		{
			name: "by address, sliced, and to a method of another field",
			body: `func (o *Order) F(c *Cart) {
				order(&c.items)
				order(c.items[1:])
				o.cart.items.Merge(c.items)
			}`,
			want: []string{
				"Cart.items => order(). @0",
				"Cart.items => order(). @0",
				"Cart.items => Order.cart.items.Merge() @0",
			},
		},
		{
			name: "a converted field stands for the field, also as the receiver of a method",
			body: `func (c *Cart) F() {
				order(byPrice(c.items))
				byPrice(c.items).Swap(0, 1)
			}`,
			want: []string{
				"Cart.items as byPrice => order(). @0",
				"Cart.items => byPrice(). @0",
				"Cart.items as byPrice => byPrice().Swap() @-1",
				"Cart.items => byPrice(). @0",
			},
		},
		{
			name: "a variable given a method or a function is called like it",
			body: `func (c *Cart) F(r Repo) {
				save := r.Save
				save(c.items)
				build := order
				build(c.prices)
			}`,
			want: []string{"Cart.items => Repo.Save() @0", "Cart.prices => order(). @0"},
		},
		{
			name: "builtins, calls through variables and non-field arguments hand nothing over",
			body: `func (c *Cart) F(run func([]Item), local []Item) {
				_ = len(c.items)
				run(c.items)
				order(local)
				order(c.items[0])
			}`,
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertHandedOver(t, tt.body, tt.want)
		})
	}
}

// assertHandedOver checks that the fields F in body hands over render as want.
func assertHandedOver(t *testing.T, body string, want []string) {
	t.Helper()
	_, got := exchangesOf(t, "F", body)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestInspect_RecordsTheTypesOfACallToAGenericFunction(t *testing.T) {
	art, err := golang.Inspect("shop.go", []byte(cartPreamble+`
func F(carts []Cart, handlers map[string]func([]Cart) Cart, kind string, s *Shelf) {
	clear(First[Cart](carts).items)
	clear(shop.First(carts).items)
	clear(First(s.carts).items)
	clear(handlers[kind](carts).items)
}`))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	cart := artifact.Named("", "Cart")
	want := []artifact.Arguments{
		artifact.ArgumentsOf(cart),
		artifact.InferredFrom(artifact.CollectionOf(cart)),
		{},
	}
	handlings := handlingsIn(findBehavior(t, art, "F"))
	if len(handlings) != len(want)+1 {
		t.Fatalf("got %d handlings, want %d: %+v", len(handlings), len(want)+1, handlings)
	}
	for i, handling := range handlings[:len(want)] {
		assertFirstWith(t, i, handling, want[i])
	}
	if root := handlings[len(want)].Subject.Root; root != cart {
		t.Errorf("an index on a variable is not a generic function, but an element of function type: got root %+v, want %+v", root, cart)
	}
}

// assertFirstWith checks that the handling at position handles the result of First with the type
// arguments want.
func assertFirstWith(t *testing.T, position int, handling artifact.Handling, want artifact.Arguments) {
	t.Helper()
	if root := handling.Subject.Root; root.Shape != artifact.ShapeResult || root.Name != "First" || root.Arguments != want {
		t.Errorf("handling %d: got root %+v, want First() with %+v", position, root, want)
	}
}

func TestInspect_ResolvesCallsThroughDeclaredFunctionTypes(t *testing.T) {
	art, err := golang.Inspect("shop.go", []byte(cartPreamble+`
func F(loaders map[string]func() *Cart, s *Shop, r *Repo) {
	load := loaders["db"]
	clear(load().items)
	clear(loaders["db"]().items)
	clear(s.load().items)
	clear(makeLoader(r)().items)
}`))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	want := []string{"Cart.items", "Cart.items", "Shop.load().items", "makeLoader().().items"}
	handlings := handlingsIn(findBehavior(t, art, "F"))
	if len(handlings) != len(want) {
		t.Fatalf("got %d handlings, want %d: %+v", len(handlings), len(want), handlings)
	}
	for i, handling := range handlings {
		assertSubject(t, i, handling, want[i])
	}
}

// assertSubject checks that the subject of the handling at position renders as want.
func assertSubject(t *testing.T, position int, handling artifact.Handling, want string) {
	t.Helper()
	if got := rootOf(handling.Subject) + "." + strings.Join(stepsOf(handling.Subject), "."); got != want {
		t.Errorf("handling %d: got %s, want %s", position, got, want)
	}
}

func TestInspect_RecordsYieldsForwardsAndPackageVariables(t *testing.T) {
	src := `package shop

import (
	"iter"

	"example.com/acme/depot"
)

type Item struct{ Price int }

type Cart struct {
	owner string
	items []Item
}

type Stock interface {
	Cart() *Cart
	Each() iter.Seq[Item]
	Close()
}

var (
	registry = map[string]Item{}
	shared   = &Cart{}
	loaded   = depot.Load()
	limit    int
	hooks    []func()
	rows     = make([][]byte, 0)
	raw      []byte
)

func (c *Cart) Items() []Item { return c.items }

func (c *Cart) Aliased() []Item {
	items := c.items
	return items
}

func (c *Cart) Copy() []Item { return append([]Item(nil), c.items...) }

func (c *Cart) Later() func() []Item {
	return func() []Item { return c.items }
}

func (c *Cart) Pairs() iter.Seq2[string, Item] { return nil }

func Registry() map[string]Item { return registry }

func relay(first int, items []Item, c *Cart) {
	order(items)
	c.Take(1, items[1:])
	depot.Store(&items)
	order(c.items)
}

func touch() {
	for range registry {
	}
	clear(elsewhere)
	clear(depot.Shelf)
	_ = limit
}
`
	art, err := golang.Inspect("shop.go", []byte(src))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	t.Run("a function yields the field or variable it returns as it is", func(t *testing.T) {
		want := map[string]string{
			"Items": "Cart.items", "Aliased": "Cart.items", "Registry": "registry.",
			"Copy": ".", "Later": ".", "Pairs": ".",
		}
		for name, yielded := range want {
			assertYields(t, art, name, yielded)
		}
	})

	t.Run("a parameter passed on is a forward, a field passed on is a handover", func(t *testing.T) {
		relay := findBehavior(t, art, "relay")
		traffic := relay.Traffic
		passed := forwardsIn(traffic.Forwards)
		forwards := make([]string, 0, len(passed))
		for _, f := range passed {
			forwards = append(forwards, fmt.Sprintf("#%d => %s.%s @%d", f.Position, rootOf(f.Through), strings.Join(stepsOf(f.Through), "."), f.To))
		}
		want := "[#1 => order(). @0 #1 => Cart.Take() @1 #1 => Store(). @0]"
		if fmt.Sprint(forwards) != want {
			t.Errorf("got  %v\nwant %s", forwards, want)
		}
		if handovers := handoversIn(relay); len(handovers) != 1 || handovers[0].Subject.Path[0] != "items" {
			t.Errorf("got handovers %+v, want only Cart.items", handovers)
		}
	})

	t.Run("package variables are declared with their types", func(t *testing.T) {
		variables := slices.Collect(art.AllVariables())
		declared := make([]string, 0, len(variables))
		for _, v := range variables {
			declared = append(declared, fmt.Sprintf("%s:%s:%s", v.Name, v.Type.Shape, v.Type.Name))
		}
		want := "[registry:COLLECTION:Item shared:NAMED:Cart loaded:RESULT:Load limit:NAMED:int hooks:COLLECTION: rows:COLLECTION: raw:OPAQUE:]"
		if fmt.Sprint(declared) != want {
			t.Errorf("got  %v\nwant %s", declared, want)
		}
	})

	t.Run("a handled name stands for the package variable, declared here, elsewhere or imported", func(t *testing.T) {
		handlings := handlingsIn(findBehavior(t, art, "touch"))
		handled := make([]string, 0, len(handlings))
		for _, h := range handlings {
			root := h.Subject.Root
			handled = append(handled, fmt.Sprintf("%s %s %s.%s", h.Kind, root.Shape, root.Qualifier, root.Name))
		}
		want := "[ITERATION VARIABLE .registry MUTATION VARIABLE .elsewhere MUTATION VARIABLE depot.Shelf]"
		if fmt.Sprint(handled) != want {
			t.Errorf("got  %v\nwant %s", handled, want)
		}
	})

	t.Run("an interface declares its methods and iterators say what they deliver", func(t *testing.T) {
		declared := slices.Collect(lastType(art, "Stock").AllMethods())
		methods := make([]string, 0, len(declared))
		for _, m := range declared {
			methods = append(methods, fmt.Sprintf("%s:%s:%s", m.Name, m.Result.Shape, m.Result.Name))
		}
		if want := "[Cart:NAMED:Cart Each:SEQUENCE:Item Close::]"; fmt.Sprint(methods) != want {
			t.Errorf("got  %v\nwant %s", methods, want)
		}
		if got := resultOf(findBehavior(t, art, "Pairs").Signature); got != artifact.PairsOf(artifact.Named("", "Item")) {
			t.Errorf("got %+v, want pairs of Item", got)
		}
	})
}

// assertYields checks that the behavior name of art yields what renders as yielded.
func assertYields(t *testing.T, art *artifact.Artifact, name, yielded string) {
	t.Helper()
	access := yieldsOf(findBehavior(t, art, name).Traffic)
	root := access.Root
	if got := root.Name + "." + strings.Join(stepsOf(access), "."); got != yielded {
		t.Errorf("%s: got %q, want %q", name, got, yielded)
	}
}

// lastType returns the last type of art with the name, or the zero TypeSpec when none has it.
func lastType(art *artifact.Artifact, name string) artifact.TypeSpec {
	var found artifact.TypeSpec
	for spec := range art.AllTypes() {
		found = pick(found, spec, name)
	}
	return found
}

// pick returns spec when it has the name, and found otherwise.
func pick(found, spec artifact.TypeSpec, name string) artifact.TypeSpec {
	if spec.Name == name {
		return spec
	}
	return found
}

func TestInspect_RecordsWhatTheToolkitDoesToEachArgument(t *testing.T) {
	const source = `
package shop

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	order "golang.org/x/exp/slices"
)

type Shelf struct {
	names  []string
	sizes  []int
	failed []error
	index  map[string]int
}
`
	tests := []struct {
		name string
		body string
		want []string
	}{
		{
			name: "only the first argument of a mutating function is changed",
			body: `func (s *Shelf) F(o *Shelf, local map[string]int) {
				maps.Copy(s.index, o.index)
				maps.Copy(local, s.index)
				s.names = slices.Insert(s.names, 0, o.names...)
			}`,
			want: []string{
				"MUTATION Shelf.index", "AGGREGATION Shelf.index", "AGGREGATION Shelf.index",
				"MUTATION Shelf.names", "AGGREGATION Shelf.names",
			},
		},
		{
			name: "every collection a reading function receives is read",
			body: `func (s *Shelf) F(o *Shelf) bool { return slices.Equal(s.names, o.names) }`,
			want: []string{"AGGREGATION Shelf.names", "AGGREGATION Shelf.names"},
		},
		{
			name: "the wrappers of sort are looked through",
			body: `func (s *Shelf) F() {
				sort.Sort(sort.Reverse(sort.IntSlice(s.sizes)))
				sort.Sort(sort.StringSlice(s.names))
				_ = sort.IntSlice(s.sizes)
			}`,
			want: []string{"MUTATION Shelf.sizes", "MUTATION Shelf.names"},
		},
		{
			name: "Join reads the collection it receives",
			body: `func (s *Shelf) F() (string, string, error) {
				return strings.Join(s.names, ","), filepath.Join(s.names...), errors.Join(s.failed...)
			}`,
			want: []string{"AGGREGATION Shelf.names", "AGGREGATION Shelf.names", "AGGREGATION Shelf.failed"},
		},
		{
			name: "a package is known by its import path, under the name the file gives it",
			body: `func (s *Shelf) F() { order.Sort(s.names) }`,
			want: []string{"MUTATION Shelf.names"},
		},
		{
			name: "other functions of a package that only joins, and shadowed packages, are not followed",
			body: `func (s *Shelf) F(sort sorter) {
				_ = strings.Fields(s.names[0])
				_ = errors.Is(s.failed[0], nil)
				sort.Sort(s.names)
			}`,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertToolkit(t, source+tt.body, tt.want)
		})
	}
}

// assertToolkit checks that the handlings of F in source render as want.
func assertToolkit(t *testing.T, source string, want []string) {
	t.Helper()
	art, err := golang.Inspect("shelf.go", []byte(source))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	handlings := handlingsIn(findBehavior(t, art, "F"))
	got := make([]string, 0, len(handlings))
	for _, h := range handlings {
		got = append(got, fmt.Sprintf("%s %s.%s", h.Kind, rootOf(h.Subject), strings.Join(stepsOf(h.Subject), ".")))
	}
	if !slices.Equal(got, want) {
		t.Errorf("handlings\n got: %q\nwant: %q", got, want)
	}
}

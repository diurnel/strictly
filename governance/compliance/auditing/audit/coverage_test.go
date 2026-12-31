package audit_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/branching"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/indentation"
	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

func TestConduct_SeesControlFlowInsideClausesAndClosures(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"flow/flow.go": `package flow

func Clauses(kind int, ready bool) int {
	switch kind {
	case 1:
		if ready {
			return 1
		}
	}
	return 0
}

func Closures(xs []int, each func(func(int))) {
	each(func(x int) {
		for range xs {
			if x > 0 {
				return
			}
		}
	})
}

func Flat(xs []int, each func(func(int))) {
	each(func(x int) {
		if x > 0 {
			return
		}
	})
}

func Chained(a, b bool) int {
	if a {
		return 1
	} else if b {
		return 2
	} else {
		return 3
	}
}

func Hidden(xs []int, each func(func(int))) {
	each(func(x int) {
		if x > 0 {
			return
		} else {
			return
		}
	})
}
`,
	})

	t.Run("a block inside a case or a closure counts from where it is written", func(t *testing.T) {
		assertViolations(t, found(t, root, ".", indentation.Axiom),
			"flow/flow.go:6 calisthenics/one-level-indentation",
			"flow/flow.go:16 calisthenics/one-level-indentation",
		)
	})

	t.Run("every else of a chain and an else inside a closure are reported", func(t *testing.T) {
		assertViolations(t, found(t, root, ".", branching.Axiom),
			"flow/flow.go:34 calisthenics/no-else",
			"flow/flow.go:36 calisthenics/no-else",
			"flow/flow.go:45 calisthenics/no-else",
		)
	})
}

func TestConduct_TrainWreckSeesArgumentsAndFluentBuildersOfTheProject(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"query/query.go": `package query

type Query struct{ limit int }

func New() *Query                    { return &Query{} }
func (q *Query) Where(string) *Query { return q }
func (q *Query) Limit(n int) *Query  { q.limit = n; return q }
func (q *Query) Run() []string       { return nil }
`,
		"app/filter.go": `package app

type Filter struct{ active bool }

func (f *Filter) Active() *Filter { f.active = true; return f }
func (f *Filter) Recent() *Filter { return f }
func (f *Filter) Count() int      { return 0 }
`,
		"app/report.go": `package app

import (
	"fmt"

	"example.com/shop/query"
)

type Wallet struct{}

func (w *Wallet) Pocket() *Wallet { return nil }
func (w *Wallet) Money() int      { return 0 }

type Customer struct{}

func (c *Customer) Wallet() *Wallet { return nil }

func Report(q *query.Query, f *Filter, c *Customer) {
	q.Where("active").Limit(10).Run()
	f.Active().Recent().Count()
	fmt.Println(c.Wallet().Money())
}
`,
	})

	t.Run("builders of another file and of an imported package are fluent; a chain inside an argument is not hidden", func(t *testing.T) {
		assertViolations(t, found(t, root, ".", trust.Axiom), "app/report.go:21 demeter/train-wreck")
	})

	t.Run("a single-file target still knows the builders it uses", func(t *testing.T) {
		assertViolations(t, found(t, root, "app/report.go", trust.Axiom), "app/report.go:21 demeter/train-wreck")
	})
}

func TestConduct_CollectionsReachedThroughElementsAndResults(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"sales/sales.go": `package sales

type Line struct{ Price int }

type Order struct {
	ID    string
	Lines []Line
}

type Book struct {
	Name   string
	Orders []Order
}

func Open() *Book { return &Book{} }

func (b *Book) Latest() *Order { return &Order{} }
`,
		"app/app.go": `package app

import "example.com/shop/sales"

func Discount(orders []sales.Order) {
	for _, o := range orders {
		clear(o.Lines)
	}
}

func Reset(b *sales.Book) {
	clear(b.Latest().Lines)
	clear(b.Orders[0].Lines)
}

func Fresh() {
	book := sales.Open()
	book.Orders = append(book.Orders, sales.Order{})
}

func Shadowed(b *sales.Book, each func(func(b int))) {
	each(func(b int) { _ = b })
	clear(b.Orders)
}
`,
	})

	got := conduct(t, root, "app", collections.Axiom)
	assertViolations(t, got,
		"app/app.go:7 collection 'Order.Lines' is mutated in 'Discount'",
		"app/app.go:12 collection 'Order.Lines' is mutated in 'Reset'",
		"app/app.go:13 collection 'Order.Lines' is mutated in 'Reset'",
		"app/app.go:18 collection 'Book.Orders' is mutated in 'Fresh'",
		"app/app.go:23 collection 'Book.Orders' is mutated in 'Shadowed'",
	)
}

func TestConduct_CollectionsHandedToAnotherFunction(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"stock/stock.go": `package stock

import "sort"

type Items []int

func (i Items) Merge(other Items) Items {
	for _, item := range other {
		i = append(i, item)
	}
	return i
}

type Shelf struct {
	Name  string
	Goods Items
	Raw   []int
}

func (s *Shelf) Absorb(other *Shelf) { s.Goods = s.Goods.Merge(other.Goods) }

func (s *Shelf) Tidy() { order(s.Raw) }

func (s *Shelf) Count() int { return size(s.Raw) }

func (s *Shelf) Keep() { store(s.Raw) }

func (s *Shelf) Deep() { relay(s.Raw) }

func order(values []int) {
	total(values)
	sort.Ints(values)
}

func total(values []int) int {
	sum := 0
	for _, value := range values {
		sum += value
	}
	return sum
}

func size(values []int) int { return len(values) }

var kept []int

func store(values []int) { kept = values }

func relay(values []int) { order(values) }
`,
		"audit/audit.go": `package audit

import "example.com/shop/stock"

type Report struct{ lines []int }

func (r *Report) Add(values stock.Items) {
	for _, value := range values {
		r.lines = append(r.lines, value)
	}
}

func Inspect(shelf *stock.Shelf, report *Report) {
	report.Add(shelf.Goods)
	stock.Sum(shelf.Raw)
}
`,
		"stock/sum.go": `package stock

func Sum(values []int) int { return total(values) + len(values) }

func Max(values []int) int {
	best := 0
	for _, value := range values {
		best = max(best, value)
	}
	return best
}

func (s *Shelf) Highest() int { return Max(s.Raw) }
`,
	})

	got := conduct(t, root, ".", collections.Axiom)
	assertViolations(t, got,
		"audit/audit.go:14 collection 'Shelf.Goods' is iterated in 'Inspect' through 'Add' outside its dedicated type 'Items'",
		"audit/audit.go:15 collection 'Shelf.Raw' is iterated in 'Inspect' through 'Sum' outside a First-Class Collection",
		"stock/stock.go:22 collection 'Shelf.Raw' is mutated in 'Tidy' through 'order' outside a First-Class Collection",
		"stock/stock.go:28 collection 'Shelf.Raw' is mutated in 'Deep' through 'relay' outside a First-Class Collection",
		"stock/sum.go:13 collection 'Shelf.Raw' is iterated in 'Highest' through 'Max' outside a First-Class Collection",
	)
}

func TestConduct_CollectionsBehindGettersIteratorsAndVariables(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"sales/sales.go": `package sales

import (
	"iter"
	"slices"
)

type Line struct{ Price int }

type Order struct {
	ID    string
	Lines []Line
}

type Base struct {
	Name   string
	Orders []Order
}

func (b *Base) Latest() *Order { return &b.Orders[0] }

type Book struct {
	Base
	Grid   [][]Order
	ByDay  map[string][]Order
	Total  int
}

func (b *Book) Raw() []Order { return b.Orders }

func (b *Book) Kept() []Order {
	orders := b.Orders
	return orders
}

func (b *Book) Copy() []Order { return slices.Clone(b.Orders) }

func (b *Book) All() iter.Seq[Order] { return slices.Values(b.Copy()) }

func (b *Book) Indexed() iter.Seq2[int, Order] { return slices.All(b.Copy()) }

type Store interface {
	Book() *Book
}

var Registry = map[string]Order{}

type Index map[string]Order

var Catalog Index

func (i Index) Add(o Order) { i[o.ID] = o }

func Everything() map[string]Order { return Registry }
`,
		"app/app.go": `package app

import "example.com/shop/sales"

func Getter(b *sales.Book) {
	for range b.Raw() {
	}
	kept := b.Kept()
	clear(kept)
	for range b.Copy() {
	}
}

func Iterators(b *sales.Book) {
	for o := range b.All() {
		clear(o.Lines)
	}
	for _, o := range b.Indexed() {
		clear(o.Lines)
	}
}

func Nested(b *sales.Book) {
	for _, row := range b.Grid {
		for _, o := range row {
			clear(o.Lines)
		}
	}
	clear(b.ByDay["monday"][0].Lines)
}

func Promoted(b *sales.Book, s sales.Store) {
	clear(b.Latest().Lines)
	clear(s.Book().Latest().Lines)
}

func Variables(o sales.Order) {
	sales.Registry[o.ID] = o
	for range sales.Everything() {
	}
	sales.Catalog.Add(o)
	delete(sales.Catalog, o.ID)
	_ = sales.Registry[o.ID]
}
`,
		"app/local.go": `package app

var pending []int

func Queue(n int) { pending = append(pending, n) }
`,
		"app/drain.go": `package app

func Drain() {
	for range pending {
	}
	_ = len(pending)
}
`,
	})

	got := conduct(t, root, "app", collections.Axiom)
	assertViolations(t, got,
		"app/app.go:6 collection 'Base.Orders' is iterated in 'Getter'",
		"app/app.go:9 collection 'Base.Orders' is mutated in 'Getter'",
		"app/app.go:16 collection 'Order.Lines' is mutated in 'Iterators'",
		"app/app.go:19 collection 'Order.Lines' is mutated in 'Iterators'",
		"app/app.go:24 collection 'Book.Grid' is iterated in 'Nested'",
		"app/app.go:26 collection 'Order.Lines' is mutated in 'Nested'",
		"app/app.go:29 collection 'Order.Lines' is mutated in 'Nested'",
		"app/app.go:33 collection 'Order.Lines' is mutated in 'Promoted'",
		"app/app.go:34 collection 'Order.Lines' is mutated in 'Promoted'",
		"app/app.go:38 collection 'Registry' is mutated in 'Variables' outside a First-Class Collection",
		"app/app.go:39 collection 'Registry' is iterated in 'Variables' outside a First-Class Collection",
		"app/app.go:42 collection 'Catalog' is mutated in 'Variables' outside its dedicated type 'Index'",
		"app/drain.go:4 collection 'pending' is iterated in 'Drain' outside a First-Class Collection",
		"app/local.go:5 collection 'pending' is mutated in 'Queue' outside a First-Class Collection",
	)
}

func TestConduct_CollectionsHandedToTheStandardLibrary(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

import (
	"encoding/json"
	"maps"
	"sort"
	"strings"
)

type Tags []string

func (t Tags) Line() string { return strings.Join(t, ",") }

type Shelf struct {
	owner string
	names []string
	sizes []int
	index map[string]int
	tags  Tags
}

func (s *Shelf) Order() {
	sort.Sort(sort.Reverse(sort.IntSlice(s.sizes)))
	sort.Strings(s.names)
}

func (s *Shelf) Label() string { return strings.Join(s.names, ", ") }

func (s *Shelf) Snapshot() map[string]int {
	out := map[string]int{}
	maps.Copy(out, s.index)
	return out
}

func (s *Shelf) Absorb(other map[string]int) { maps.Copy(s.index, other) }

func (s *Shelf) Tagged() string { return s.tags.Line() + strings.Join(s.tags, "|") }

func (s *Shelf) Encoded() ([]byte, error) { return json.Marshal(s.names) }

func arrange(names []string) { sort.Strings(names) }

func (s *Shelf) Arrange() { arrange(s.names) }
`,
	})

	got := conduct(t, root, "app", collections.Axiom)
	assertViolations(t, got,
		"app/app.go:23 collection 'Shelf.sizes' is mutated in 'Order'",
		"app/app.go:24 collection 'Shelf.names' is mutated in 'Order'",
		"app/app.go:27 collection 'Shelf.names' is aggregated in 'Label'",
		"app/app.go:31 collection 'Shelf.index' is aggregated in 'Snapshot'",
		"app/app.go:35 collection 'Shelf.index' is mutated in 'Absorb'",
		"app/app.go:37 collection 'Shelf.tags' is aggregated in 'Tagged'",
		"app/app.go:43 collection 'Shelf.names' is mutated in 'Arrange' through 'arrange'",
	)
}

const chainsSource = `package app

import (
	"net/http"

	sq "github.com/Masterminds/squirrel"
)

type Address struct{ City string }

type Profile struct{ Home Address }

type Wallet struct{ balance int }

func (w *Wallet) Balance() int { return w.balance }

type Customer struct {
	profile Profile
	wallet  *Wallet
	query   sq.SelectBuilder
}

func (c *Customer) Wallet() *Wallet { return c.wallet }

type Order struct{ customer *Customer }

func (o *Order) Customer() *Customer { return o.customer }

func Fields(o *Order, p Profile) (int, string) {
	city := p.Home.City
	city = o.customer.profile.Home.City
	return o.customer.wallet.balance, city
}

func (c *Customer) Own() int {
	_ = c.profile.Home.City
	return c.wallet.balance
}

func External(resp *http.Response, req *http.Request) string {
	defer resp.Body.Close()
	return req.URL.Path
}

func Builders(c *Customer, q sq.SelectBuilder) {
	q.Where("a").OrderBy("b").Limit(1)
	made := sq.Select("id")
	made.From("t").Where("x").Limit(2)
	c.query.Where("a").Limit(3)
}

func Literal() int {
	return func() *Order { return nil }().Customer().Wallet().Balance()
}

func Leading(o *Order, resp *http.Response) string {
	o.customer.query.Where("a").Limit(1)
	return resp.Request.URL.Query().Get("id")
}
`

// guided audits target for one axiom and renders each violation as "file:line guidance".
func guided(t *testing.T, root, target, axiom string) []string {
	t.Helper()
	violations := judge(t, root, target, axiom).Violations()
	rendered := make([]string, 0, len(violations))
	for _, v := range violations {
		rendered = append(rendered, guidedLineOf(root, v, axiom)...)
	}
	return rendered
}

// guidedLineOf renders a violation of an axiom as "file:line guidance", and any other violation as
// nothing.
func guidedLineOf(root string, violation verdict.Violation, axiom string) []string {
	if violation.Axiom != axiom {
		return nil
	}
	rel, _ := filepath.Rel(root, violation.At.Path)
	return []string{fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), violation.At.Line, violation.Guidance)}
}

func TestConduct_TrainWreckJudgesOnlyWhatIsAskedOfTheProject(t *testing.T) {
	root := project(t, map[string]string{"go.mod": goMod, "app/app.go": chainsSource})
	assertViolations(t, guided(t, root, "app", trust.Axiom),
		"app/app.go:31 don't hand your wallet to strangers: 'o.customer.profile.Home.City' reaches 2 hops deep",
		"app/app.go:32 don't hand your wallet to strangers: 'o.customer.wallet.balance' reaches 3 hops deep",
		"app/app.go:53 don't hand your wallet to strangers: 'func.Customer.Wallet.Balance' reaches 3 hops deep",
		"app/app.go:57 don't hand your wallet to strangers: 'o.customer.query.Where.Limit' reaches 2 hops deep",
	)
}

func TestConduct_JudgesTheInitializersOfPackageVariables(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

type Wallet struct{ coins []int }

func (w *Wallet) Pocket() *Wallet { return w }

type Cart struct {
	owner  string
	items  []int
	wallet *Wallet
}

func (c *Cart) Wallet() *Wallet { return c.wallet }

var limit = 10

var handle = func(c *Cart) int {
	for range c.items {
		if c.owner == "" {
			return 0
		} else {
			return 1
		}
	}
	return len(c.Wallet().Pocket().coins)
}

var routes = map[string]func(*Cart){
	"add": func(c *Cart) { c.items = append(c.items, limit) },
}
`,
	})
	assertViolations(t, found(t, root, "app"),
		"app/app.go:18 calisthenics/first-class-collections",
		"app/app.go:19 calisthenics/one-level-indentation",
		"app/app.go:21 calisthenics/no-else",
		"app/app.go:25 demeter/train-wreck",
		"app/app.go:29 calisthenics/first-class-collections",
	)
}

func TestConduct_ReadsTheMaximumDepthsFromTheCharter(t *testing.T) {
	files := map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

type Purse struct{ coins int }

func (p *Purse) Count() int { return p.coins }

type Pocket struct{ purse *Purse }

func (p *Pocket) Purse() *Purse { return p.purse }

type Wallet struct{ pocket *Pocket }

func (w *Wallet) Pocket() *Pocket { return w.pocket }

func Deep(w *Wallet, xs []int) int {
	for range xs {
		if w == nil {
			for range xs {
			}
		}
	}
	_ = w.Pocket().Purse()
	return w.Pocket().Purse().Count() + w.Pocket().Purse().coins
}
`,
	}
	assertViolations(t, found(t, project(t, files), "app"),
		"app/app.go:17 calisthenics/one-level-indentation",
		"app/app.go:22 demeter/train-wreck",
		"app/app.go:23 demeter/train-wreck",
		"app/app.go:23 demeter/train-wreck",
	)

	files[".strictly.yaml"] = `axioms:
  demeter/train-wreck:
    max_depth: 2
  calisthenics/one-level-indentation:
    max_depth: 2
`
	assertViolations(t, found(t, project(t, files), "."),
		"app/app.go:18 calisthenics/one-level-indentation",
		"app/app.go:23 demeter/train-wreck",
		"app/app.go:23 demeter/train-wreck",
	)
}

func TestConduct_TrainWreckResolvesTypesBeyondTheDeclaration(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

import "net/http"

type Query struct{ limit int }

func (q *Query) Where(string) *Query { return q }
func (q *Query) Run() []Row          { return nil }

type Row struct{ cells Cells }

func (r Row) Cells() Cells { return r.cells }

type Cells struct{ size int }

func (c Cells) Where(string) Row { return Row{} }
func (c Cells) Size() int        { return c.size }

type Audited struct{ by string }

func (a Audited) By() string { return a.by }

type Profile struct {
	Audited
	Home Address
}

type Address struct {
	Audited
	City string
}

type Account struct{ profile Profile }

func Fluent(q *Query, c Cells) int {
	q.Where("a").Where("b").Run()
	return c.Where("a").Cells().Size()
}

func Embedded(a Account) string {
	return a.profile.Home.City
}

func Indexed(q *Query) int {
	return q.Run()[0].cells.size
}

func Inferred(v any, queue chan *Row, load func() *Row, respond func() *http.Response) {
	v.(*Row).Cells().Size()
	row := <-queue
	row.Cells().Size()
	load().Cells().Size()
	respond().Request.URL.Query().Get("id")
}
`,
	})
	assertViolations(t, guided(t, root, "app", trust.Axiom),
		"app/app.go:37 don't hand your wallet to strangers: 'c.Where.Cells.Size' reaches 3 hops deep",
		"app/app.go:41 don't hand your wallet to strangers: 'a.profile.Home.City' reaches 2 hops deep",
		"app/app.go:45 don't hand your wallet to strangers: 'q.Run.cells.size' reaches 3 hops deep",
		"app/app.go:49 don't hand your wallet to strangers: 'v.Cells.Size' reaches 2 hops deep",
		"app/app.go:51 don't hand your wallet to strangers: 'row.Cells.Size' reaches 2 hops deep",
		"app/app.go:52 don't hand your wallet to strangers: 'load.Cells.Size' reaches 2 hops deep",
	)
}

func TestConduct_CollectionsBehindGenericsIteratorsAndFunctionVariables(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

type Order struct {
	id    string
	lines []string
}

type Stack[T any] struct{ items []T }

func (s *Stack[E]) Pop() E {
	var zero E
	return zero
}

type Pair[K comparable, V any] struct {
	key   K
	value V
}

type Shop struct {
	name   string
	orders Stack[Order]
	latest Pair[string, Order]
}

func (s *Shop) Each() func(yield func(Order) bool) { return nil }

func (s *Shop) Indexed() func(func(int, Order) bool) { return nil }

func Generic(s *Shop) {
	popped := s.orders.Pop()
	clear(popped.lines)
	for _, each := range s.orders.items {
		clear(each.lines)
	}
	clear(s.latest.value.lines)
}

func Walk(s *Shop) {
	for o := range s.Each() {
		clear(o.lines)
	}
	for _, o := range s.Indexed() {
		clear(o.lines)
	}
}

var wipe = func(lines []string) { clear(lines) }

var keep = func(lines []string) int { return len(lines) }

func (o *Order) Reset() int {
	wipe(o.lines)
	return keep(o.lines)
}
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:32 collection 'Order.lines' is mutated in 'Generic'",
		"app/app.go:33 collection 'Stack.items' is iterated in 'Generic' outside its dedicated type 'Stack'",
		"app/app.go:34 collection 'Order.lines' is mutated in 'Generic'",
		"app/app.go:36 collection 'Order.lines' is mutated in 'Generic'",
		"app/app.go:41 collection 'Order.lines' is mutated in 'Walk'",
		"app/app.go:44 collection 'Order.lines' is mutated in 'Walk'",
		"app/app.go:53 collection 'Order.lines' is mutated in 'Reset' through 'wipe'",
	)
}

func TestConduct_CollectionsBehindConversionsToTypesOfTheProject(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

import (
	"sort"

	"github.com/acme/sorting"
)

type Item struct{ Price int }

type byPrice []Item

func (b byPrice) Len() int           { return len(b) }
func (b byPrice) Less(i, j int) bool { return b[i].Price < b[j].Price }
func (b byPrice) Swap(i, j int)      { b[i], b[j] = b[j], b[i] }

type Cart struct {
	owner string
	items []Item
}

var shared = &Cart{}

func (c *Cart) Sort() {
	sort.Sort(byPrice(c.items))
}

func (c *Cart) Exchange() int {
	byPrice(c.items).Swap(0, 1)
	return byPrice(c.items).Len()
}

func (c *Cart) Aliased() {
	items := c.items
	sort.Stable(sort.Reverse(byPrice(items)))
}

func sortByPrice(items []Item) { sort.Sort(byPrice(items)) }

func swapFirst(items []Item) { byPrice(items).Swap(0, 1) }

func measure(items []Item) int { return byPrice(items).Len() }

func (c *Cart) Delegate() int {
	sortByPrice(c.items)
	swapFirst(c.items)
	return measure(c.items)
}

func pick(_ []Item) []Item { return shared.items }

func (c *Cart) Outside() {
	sort.Sort(sorting.ByName(c.items))
	for range pick(c.items) {
	}
}

type Items []Item

func (i Items) Sort() { sort.Sort(byPrice(i)) }

type Shelf struct{ goods Items }

func (s *Shelf) Order() { s.goods.Sort() }

type Basket struct{ items []Item }

func (b *Basket) Sort() { sort.Sort(byPrice(b.items)) }
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:25 collection 'Cart.items' is mutated in 'Sort' outside a First-Class Collection",
		"app/app.go:29 collection 'Cart.items' is mutated in 'Exchange' through 'Swap' outside a First-Class Collection",
		"app/app.go:35 collection 'Cart.items' is mutated in 'Aliased' outside a First-Class Collection",
		"app/app.go:45 collection 'Cart.items' is mutated in 'Delegate' through 'sortByPrice' outside a First-Class Collection",
		"app/app.go:46 collection 'Cart.items' is mutated in 'Delegate' through 'swapFirst' outside a First-Class Collection",
		"app/app.go:54 collection 'Cart.items' is iterated in 'Outside' outside a First-Class Collection",
	)
}

func TestConduct_CollectionsBehindMethodAndFunctionValues(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

import "net/http/cookiejar"

type Item struct{ Price int }

type Cart struct {
	owner string
	items []Item
}

type Repo struct{ name string }

func (r *Repo) Load() *Cart { return &Cart{} }

func (r *Repo) Fill(items []Item) { clear(items) }

func buildCart() *Cart { return &Cart{} }

func Method(r *Repo) {
	load := r.Load
	load().items = append(load().items, Item{})
	cart := load()
	cart.items = append(cart.items, Item{})
}

func Function(c *Cart, r *Repo) {
	build := buildCart
	for range build().items {
	}
	var again = build
	clear(again().items)
	fill := r.Fill
	fill(c.items)
}

func Typed(load func() *Cart) {
	clear(load().items)
}

func External(jar *cookiejar.Jar) {
	cookies := jar.Cookies
	for range cookies(nil) {
	}
}
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:22 collection 'Cart.items' is mutated in 'Method'",
		"app/app.go:24 collection 'Cart.items' is mutated in 'Method'",
		"app/app.go:29 collection 'Cart.items' is iterated in 'Function'",
		"app/app.go:32 collection 'Cart.items' is mutated in 'Function'",
		"app/app.go:34 collection 'Cart.items' is mutated in 'Function' through 'Fill'",
		"app/app.go:38 collection 'Cart.items' is mutated in 'Typed'",
	)
}

func TestConduct_CollectionsBehindConversionsHeldOrReturned(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

import (
	"sort"

	"github.com/acme/sorting"
)

type Item struct{ Price int }

type byPrice []Item

func (b byPrice) Len() int           { return len(b) }
func (b byPrice) Less(i, j int) bool { return b[i].Price < b[j].Price }
func (b byPrice) Swap(i, j int)      { b[i], b[j] = b[j], b[i] }

type Cart struct {
	owner string
	items []Item
}

func (c *Cart) Held() {
	sorted := byPrice(c.items)
	sort.Sort(sorted)
	sorted.Swap(0, 1)
	for range sorted {
	}
	sorted[0] = Item{}
}

func (c *Cart) ReadOnly() int {
	sorted := byPrice(c.items)
	first := sorted[0]
	return sorted.Len() + first.Price + len(sorted)
}

func (c *Cart) Reassigned() {
	sorted := byPrice(c.items)
	sorted = byPrice{}
	sort.Sort(sorted)
}

func (c *Cart) ByPrice() byPrice { return byPrice(c.items) }

func (c *Cart) Returned() int {
	sort.Sort(c.ByPrice())
	return c.ByPrice().Len()
}

func Caller(c *Cart) {
	sort.Stable(c.ByPrice())
}

func sortAll(items []Item) {
	sorted := byPrice(items)
	sort.Sort(sorted)
}

func (c *Cart) Delegate() { sortAll(c.items) }

func (c *Cart) ByName() sorting.ByName { return sorting.ByName(c.items) }

func (c *Cart) Outside() {
	named := sorting.ByName(c.items)
	sort.Sort(named)
	sort.Sort(c.ByName())
}
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:24 collection 'Cart.items' is mutated in 'Held' outside a First-Class Collection",
		"app/app.go:25 collection 'Cart.items' is mutated in 'Held' through 'Swap' outside a First-Class Collection",
		"app/app.go:26 collection 'Cart.items' is iterated in 'Held' outside a First-Class Collection",
		"app/app.go:28 collection 'Cart.items' is mutated in 'Held' outside a First-Class Collection",
		"app/app.go:46 collection 'Cart.items' is mutated in 'Returned' outside a First-Class Collection",
		"app/app.go:51 collection 'Cart.items' is mutated in 'Caller' outside a First-Class Collection",
		"app/app.go:59 collection 'Cart.items' is mutated in 'Delegate' through 'sortAll' outside a First-Class Collection",
	)
}

func TestConduct_CollectionsBehindDeclaredFunctionTypes(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

import "github.com/acme/loading"

type Item struct{ Price int }

type Cart struct {
	owner string
	items []Item
}

type Repo struct{ name string }

func makeLoader(r *Repo) func() *Cart { return func() *Cart { return &Cart{} } }

type Loader func() *Cart

type Shop struct {
	load   func() *Cart
	reload Loader
	apply  func([]Item)
}

func Indexed(loaders map[string]func() *Cart, all []func() *Cart) {
	load := loaders["db"]
	load().items = append(load().items, Item{})
	clear(loaders["db"]().items)
	for _, each := range all {
		for range each().items {
		}
	}
}

func Returned(r *Repo, again Loader) {
	load := makeLoader(r)
	clear(load().items)
	clear(makeLoader(r)().items)
	clear(again().items)
}

func Fields(s *Shop) {
	s.load().items = append(s.load().items, Item{})
	clear(s.reload().items)
}

func Handed(c *Cart, s *Shop, handlers map[string]func([]Item) *Cart, kind string) {
	apply := handlers[kind]
	apply(c.items)
	handlers[kind](c.items)
	s.apply(c.items)
}

func External(loaders map[string]loading.Loader, one loading.Loader, s *loading.Shop) {
	clear(loaders["db"]().Items)
	clear(one().Items)
	clear(s.Load().Items)
}
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:26 collection 'Cart.items' is mutated in 'Indexed' outside a First-Class Collection",
		"app/app.go:27 collection 'Cart.items' is mutated in 'Indexed' outside a First-Class Collection",
		"app/app.go:29 collection 'Cart.items' is iterated in 'Indexed' outside a First-Class Collection",
		"app/app.go:36 collection 'Cart.items' is mutated in 'Returned' outside a First-Class Collection",
		"app/app.go:37 collection 'Cart.items' is mutated in 'Returned' outside a First-Class Collection",
		"app/app.go:38 collection 'Cart.items' is mutated in 'Returned' outside a First-Class Collection",
		"app/app.go:42 collection 'Cart.items' is mutated in 'Fields' outside a First-Class Collection",
		"app/app.go:43 collection 'Cart.items' is mutated in 'Fields' outside a First-Class Collection",
	)
}

func TestConduct_CollectionsBehindGenericFunctions(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"kit/kit.go": `package kit

func First[T any](xs []T) T { return xs[0] }

func Pick[K comparable, V any](m map[K]V, k K) V { return m[k] }

func Same[T any](x T) T { return x }

func Deref[T any](p *T) T { return *p }

func Wrap[T any](x T) []T { return []T{x} }

func Map[T, U any](xs []T, f func(T) U) []U { return nil }
`,
		"app/app.go": `package app

import "example.com/shop/kit"

type Line struct{ Price int }

type Order struct {
	id    string
	lines []Line
}

type Cart struct {
	owner  string
	orders []Order
}

type Box[T any] struct{ items []T }

func NewBox[T any]() *Box[T] { return &Box[T]{} }

func Explicit(carts []Cart) {
	clear(kit.First[Cart](carts).orders)
	for _, o := range kit.Map[Cart, Order](carts, nil) {
		clear(o.lines)
	}
	clear(NewBox[Order]().items)
}

func Inferred(carts []Cart, byName map[string]Cart, cart Cart, one *Cart) {
	clear(kit.First(carts).orders)
	clear(kit.Pick(byName, "a").orders)
	clear(kit.Same(cart).orders)
	clear(kit.Deref(one).orders)
	for _, each := range kit.Wrap(cart) {
		clear(each.orders)
	}
	local := []Cart{}
	clear(kit.First(local).orders)
}

type Shelf struct{ carts []Cart }

func NotInferred(s *Shelf, cart Cart, toOrder func(Cart) Order) {
	clear(kit.First(s.carts).orders)
	clear(kit.Same([]Cart{cart})[0].orders)
	for _, o := range kit.Map(s.carts, toOrder) {
		clear(o.lines)
	}
	clear(kit.Map[Cart](s.carts, toOrder)[0].lines)
}
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:22 collection 'Cart.orders' is mutated in 'Explicit'",
		"app/app.go:24 collection 'Order.lines' is mutated in 'Explicit'",
		"app/app.go:26 collection 'Box.items' is mutated in 'Explicit' outside its dedicated type 'Box'",
		"app/app.go:30 collection 'Cart.orders' is mutated in 'Inferred'",
		"app/app.go:31 collection 'Cart.orders' is mutated in 'Inferred'",
		"app/app.go:32 collection 'Cart.orders' is mutated in 'Inferred'",
		"app/app.go:33 collection 'Cart.orders' is mutated in 'Inferred'",
		"app/app.go:35 collection 'Cart.orders' is mutated in 'Inferred'",
		"app/app.go:38 collection 'Cart.orders' is mutated in 'Inferred'",
	)
}

func TestConduct_AConstructorBuildsTheCollectionThroughItsHome(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

type Item struct{ price int }

type Items struct{ list []Item }

func (i *Items) Add(item Item) { i.list = append(i.list, item) }

func NewItems(prices ...int) *Items {
	built := &Items{}
	for _, p := range prices {
		built.list = append(built.list, Item{price: p})
	}
	return built
}

func BuildItems(prices ...int) *Items {
	built := &Items{}
	for _, p := range prices {
		built.Add(Item{price: p})
	}
	return built
}

func WrapItems(list []Item) *Items { return &Items{list: list} }
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:12 collection 'Items.list' is mutated in 'NewItems' outside its dedicated type 'Items'",
	)
}

func TestConduct_PackageVariablesAreJudgedWhateverTheirElements(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod": goMod,
		"app/app.go": `package app

var hooks []func()

var rows [][]byte

var built = make([]func() error, 0)

var raw []byte

var letters []rune

var text [4]byte

type registry []func()

func (r *registry) add(f func()) { *r = append(*r, f) }

var handlers registry

func Hooks(f func()) {
	hooks = append(hooks, f)
	for _, hook := range hooks {
		hook()
	}
}

func Rows(row []byte) {
	rows = append(rows, row)
	built = append(built, nil)
}

func Text(b byte, r rune) {
	raw = append(raw, b)
	letters = append(letters, r)
	text[0] = b
}

func Registered(f func()) { handlers.add(f) }

type hookList = []func()

func loadHooks() []func() { return nil }

var aliased hookList

var loaded = loadHooks()

func Elsewhere(f func()) {
	aliased = append(aliased, f)
	loaded = append(loaded, f)
}
`,
	})
	assertViolations(t, guided(t, root, "app", collections.Axiom),
		"app/app.go:22 collection 'hooks' is mutated in 'Hooks' outside a First-Class Collection",
		"app/app.go:23 collection 'hooks' is iterated in 'Hooks' outside a First-Class Collection",
		"app/app.go:29 collection 'rows' is mutated in 'Rows' outside a First-Class Collection",
		"app/app.go:30 collection 'built' is mutated in 'Rows' outside a First-Class Collection",
		"app/app.go:50 collection 'aliased' is mutated in 'Elsewhere' outside a First-Class Collection",
		"app/app.go:51 collection 'loaded' is mutated in 'Elsewhere' outside a First-Class Collection",
	)
}

const calisthenicsSource = `package shop

type Email string

type Customer struct {
	Name    string
	Contact Email
	Age     *int
	tags    []string
	note    string
}

type ledger struct{ Total int }

func (c *Customer) Rename(name string, attempts ...int) {}

func (l *ledger) Post(amount int, memo Email) {}

func (c *Customer) note2(text string) {}

func (c *Customer) GetName() string { return c.Name }

func (c *Customer) Note() *string { return &c.note }

func (c *Customer) SetNote(note string) { c.note = note }

func (c *Customer) Greeting() string { return "hi " + c.Name }

func (c *Customer) Tag(tag Email) {
	if tag == "" {
		return
	}
	c.note = string(tag)
}

type UsrMgr struct{ cfg Email }

func (m *UsrMgr) Send(msg Email, n Email, orderID Email, HTTPReq Email, _ Email) {}

func to(id Email) {}

func Transfer(from, to string) {}
`

func TestConduct_OptInCalisthenicsRules(t *testing.T) {
	root := project(t, map[string]string{"go.mod": goMod, "shop/shop.go": calisthenicsSource})
	list := func(axiom string) []string { return guided(t, root, "shop", axiom) }

	t.Run("max instance variables", func(t *testing.T) {
		assertViolations(t, list("calisthenics/max-instance-variables"),
			"shop/shop.go:5 type 'Customer' holds 5 instance variables (max 2)",
		)
	})
	t.Run("wrap primitives", func(t *testing.T) {
		assertViolations(t, list("calisthenics/wrap-primitives"),
			"shop/shop.go:42 primitive 'string' exposed by parameter 'from' of 'Transfer'",
			"shop/shop.go:42 primitive 'string' exposed by parameter 'to' of 'Transfer'",
		)
	})
	t.Run("no getters or setters", func(t *testing.T) {
		assertViolations(t, list("calisthenics/no-getters-setters"),
			"shop/shop.go:21 getter 'Customer.GetName' only returns field 'Name'",
			"shop/shop.go:23 getter 'Customer.Note' only returns field 'note'",
			"shop/shop.go:25 setter 'Customer.SetNote' only stores field 'note'",
		)
	})
	t.Run("no abbreviations", func(t *testing.T) {
		assertViolations(t, list("calisthenics/no-abbreviations"),
			"shop/shop.go:36 type 'UsrMgr': 'usr' abbreviates 'user'",
			"shop/shop.go:36 field 'cfg' abbreviates 'configuration'",
			"shop/shop.go:38 parameter 'msg' abbreviates 'message'",
			"shop/shop.go:38 parameter 'n' is too short to say what it holds",
			"shop/shop.go:38 parameter 'HTTPReq': 'req' abbreviates 'request'",
		)
	})
	t.Run("small entities, within the default limits", func(t *testing.T) {
		assertViolations(t, list("calisthenics/small-entities"))
	})
}

func TestConduct_NoAbbreviationsAcceptsTheNamesGoGivesSomeTypes(t *testing.T) {
	root := project(t, map[string]string{"go.mod": goMod, "web/web.go": `package web

import (
	"io"
	"net/http"
	tst "testing"
)

func Serve(w http.ResponseWriter, r *http.Request) {}

func Copy(w io.Writer, r io.Reader) {}

func Check(t *tst.T, b *tst.B) {}

func Mixed(r io.Writer, w *http.Request, t string) {}
`})
	assertViolations(t, guided(t, root, "web", "calisthenics/no-abbreviations"),
		"web/web.go:15 parameter 'r' is too short to say what it holds",
		"web/web.go:15 parameter 'w' is too short to say what it holds",
		"web/web.go:15 parameter 't' is too short to say what it holds",
	)
}

func TestConduct_OptInCalisthenicsRulesReadTheirTerms(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod":       goMod,
		"shop/shop.go": calisthenicsSource,
		"shop/more.go": "package shop\n\nfunc (c *Customer) Forget() {\n\tc.note = \"\"\n}\n",
		"shop/gen.go":  "// Code generated by hand. DO NOT EDIT.\n\npackage shop\n",
		".strictly.yaml": `axioms:
  calisthenics/max-instance-variables:
    enabled: true
    max_fields: 5
  calisthenics/small-entities:
    enabled: true
    max_lines: 20
    max_files: 1
  calisthenics/no-abbreviations:
    enabled: true
    min_length: 1
    allowed: [usr, msg]
    forbidden: [http, Greeting]
`,
	})
	assertViolations(t, every(t, root),
		"shop/more.go:1 calisthenics/small-entities",
		"shop/shop.go:5 calisthenics/small-entities",
		"shop/shop.go:27 calisthenics/no-abbreviations",
		"shop/shop.go:36 calisthenics/no-abbreviations",
		"shop/shop.go:36 calisthenics/no-abbreviations",
		"shop/shop.go:38 calisthenics/no-abbreviations",
	)
	assertViolations(t, guided(t, root, ".", "calisthenics/small-entities"),
		"shop/more.go:1 package 'shop' has 2 files (max 1)",
		"shop/shop.go:5 type 'Customer' with its methods has 22 lines (max 20)",
	)
}

// commentedType writes a type and a method with the given number of lines of code. Each
// statement of the method is followed by a comment-only line, a blank line and a comment block,
// and the field has a doc comment, so the type spans many more lines than its lines of code.
func commentedType(name string, linesOfCode int) string {
	var source strings.Builder
	fmt.Fprintf(&source, "type %s struct {\n\t// value is what it holds.\n\tvalue int // in units\n}\n\n", name)
	fmt.Fprintf(&source, "// Fill sets the value.\nfunc (t *%s) Fill() {\n", name)
	for range linesOfCode - 5 {
		source.WriteString("\tt.value++ // once more\n\t// Comment-only line.\n\n\t/* A block\n\t   comment. */\n")
	}
	source.WriteString("}\n\n")
	return source.String()
}

func TestConduct_SmallEntitiesCountsLinesOfCode(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod":         goMod,
		"sized/sized.go": "package sized\n\n" + commentedType("Long", 101) + commentedType("Even", 100),
	})
	reported := guided(t, root, ".", "calisthenics/small-entities")

	t.Run("SIZE-03 the default limit reports a type at 101 lines of code and not one at 100", func(t *testing.T) {
		assertViolations(t, reported, "sized/sized.go:3 type 'Long' with its methods")
	})
	t.Run("SIZE-01 comment-only and blank lines of a type and its methods are left out of the count", func(t *testing.T) {
		assertViolations(t, reported, "sized/sized.go:3 type 'Long' with its methods has 101 lines")
	})
	t.Run("SIZE-09 the violation says how many lines of code the type holds, and the limit", func(t *testing.T) {
		want := "sized/sized.go:3 type 'Long' with its methods has 101 lines (max 100); split it along its responsibilities"
		if len(reported) != 1 || reported[0] != want {
			t.Errorf("got %q, want [%q]", reported, want)
		}
	})
}

// packageFiles writes a package with the given number of files, each holding only the package clause.
func packageFiles(name string, count int) map[string]string {
	files := make(map[string]string, count)
	for i := range count {
		files[fmt.Sprintf("%s/f%02d.go", name, i)] = "package " + name + "\n"
	}
	return files
}

func TestConduct_SmallEntitiesKeepsTenFilesPerPackage(t *testing.T) {
	files := map[string]string{"go.mod": goMod}
	maps.Copy(files, packageFiles("crowded", 11))
	maps.Copy(files, packageFiles("even", 10))
	reported := guided(t, project(t, files), ".", "calisthenics/small-entities")

	t.Run("SIZE-04 without max_files a package with 11 files is reported and one with 10 is not", func(t *testing.T) {
		assertViolations(t, reported, "crowded/f00.go:1 package 'crowded' has 11 files (max 10)")
	})
}

func TestConduct_SmallEntitiesReadsMaxLinesFromTheCharter(t *testing.T) {
	root := project(t, map[string]string{
		"go.mod":         goMod,
		"sized/sized.go": "package sized\n\n" + commentedType("Long", 51) + commentedType("Even", 50),
		".strictly.yaml": "axioms:\n  calisthenics/small-entities:\n    enabled: true\n    max_lines: 50\n",
	})

	t.Run("SIZE-05 max_lines: 50 in .strictly.yaml reports a type with 51 lines of code", func(t *testing.T) {
		assertViolations(t, every(t, root), "sized/sized.go:3 calisthenics/small-entities")
		assertViolations(t, guided(t, root, ".", "calisthenics/small-entities"),
			"sized/sized.go:3 type 'Long' with its methods has 51 lines (max 50)",
		)
	})
}

func TestConduct_SmallEntitiesCountsTheMethodsOfThePackage(t *testing.T) {
	statements := strings.Repeat("\tc.value++\n", 6)
	root := project(t, map[string]string{
		"go.mod":            goMod,
		"shop/cart.go":      "package shop\n\ntype Cart struct {\n\tvalue int\n}\n",
		"shop/fill.go":      "package shop\n\nfunc (c *Cart) Fill() {\n" + statements + "}\n",
		"shop/cart_test.go": "package shop\n\nfunc (c *Cart) Fake() {\n" + strings.Repeat(statements, 5) + "}\n",
		"shop/stub.go":      "// Code generated by hand. DO NOT EDIT.\n\npackage shop\n\nfunc (c *Cart) Stub() {\n" + strings.Repeat(statements, 5) + "}\n",
		".strictly.yaml":    "tests: true\naxioms:\n  calisthenics/small-entities:\n    enabled: true\n    max_lines: 10\n",
	})
	reported := guided(t, root, ".", "calisthenics/small-entities")

	t.Run("SIZE-06 a method declared in another file of the package counts", func(t *testing.T) {
		assertViolations(t, reported, "shop/cart.go:3 type 'Cart' with its methods has 11 lines (max 10)")
	})
	t.Run("SIZE-06 methods declared in a test file or in a generated file do not count", func(t *testing.T) {
		want := "shop/cart.go:3 type 'Cart' with its methods has 11 lines (max 10); split it along its responsibilities"
		if len(reported) != 1 || reported[0] != want {
			t.Errorf("got %q, want [%q]", reported, want)
		}
	})
}

// filterHelpersTestSource declares, in a test file, a fluent builder and a customer with a wallet
// that another test file of its package uses.
const filterHelpersTestSource = `package ledger

type Filter struct{ active bool }

func (f *Filter) Active() *Filter { f.active = true; return f }
func (f *Filter) Recent() *Filter { return f }
func (f *Filter) Count() int      { return 0 }

type Wallet struct{}

func (w *Wallet) Money() int { return 0 }

type Customer struct{}

func (c *Customer) Wallet() *Wallet { return nil }
`

// filterTestSource chains the fluent builder, which train-wreck allows once it knows Filter, and
// reaches through the customer into the wallet, which it never allows.
const filterTestSource = `package ledger

func count(f *Filter) int { return f.Active().Recent().Count() }
func money(c *Customer) int { return c.Wallet().Money() }
`

// assertNeedsTheHelpers checks that, without helpers_test.go, train-wreck reports both count and
// money in the test file of lone.
func assertNeedsTheHelpers(t *testing.T, lone string) {
	t.Helper()
	if got := found(t, lone, "ledger/ledger_test.go", trust.Axiom); len(got) != 2 {
		t.Fatalf("without helpers_test.go: got %v, want count and money reported: the fixture needs the helper types", got)
	}
}

func TestConduct_ResolvesTypesDeclaredInAnotherTestFile(t *testing.T) {
	for under, config := range map[string]string{
		"its own tests: true": "axioms:\n  demeter/train-wreck:\n    tests: true\n",
		"the top tests: true": "tests: true\n",
	} {
		t.Run("TEST-14 train-wreck resolves a type declared in helpers_test.go under "+under, func(t *testing.T) {
			files := map[string]string{"go.mod": goMod, "ledger/ledger.go": "package ledger\n", "ledger/ledger_test.go": filterTestSource, "ledger/.strictly.yaml": config}
			lone := project(t, files)
			files["ledger/helpers_test.go"] = filterHelpersTestSource
			root := project(t, files)
			assertNeedsTheHelpers(t, lone)
			assertViolations(t, found(t, root, "ledger/ledger_test.go", trust.Axiom), "ledger/ledger_test.go:4 demeter/train-wreck")
		})
	}
}

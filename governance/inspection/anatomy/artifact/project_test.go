package artifact_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

var (
	collection = artifact.Reference{Shape: artifact.ShapeCollection}
	structured = artifact.Reference{Shape: artifact.ShapeStruct}
)

func TestProject_NatureOf(t *testing.T) {
	money := &artifact.Artifact{
		Package:     "example.com/shop/go-money",
		PackageName: "money",
		Contents:    artifact.Contents{Types: []artifact.TypeSpec{{Name: "Ledger", Definition: artifact.Definition{Underlying: collection}}}},
	}
	shop := &artifact.Artifact{
		Package:     "example.com/shop",
		PackageName: "shop",
		Contents: artifact.Contents{
			Imports: []artifact.Import{
				{Path: "example.com/shop/go-money"},
				{Alias: "db", Path: "database/sql"},
			},
			Types: []artifact.TypeSpec{
				{Name: "Items", Definition: artifact.Definition{Underlying: collection}},
				{Name: "Lookup", Definition: artifact.Definition{Underlying: collection, IsAlias: true}},
				{Name: "Basket", Definition: artifact.Definition{Underlying: artifact.Named("", "Items"), IsAlias: true}},
				{Name: "Wishlist", Definition: artifact.Definition{Underlying: artifact.Named("", "Items")}},
				{Name: "Cart", Definition: artifact.Definition{Underlying: structured, Fields: []artifact.FieldSpec{{Name: "owner"}}}},
				{Name: "Special", Definition: artifact.Definition{Underlying: artifact.Named("", "Cart")}},
				{Name: "Loop", Definition: artifact.Definition{Underlying: artifact.Named("", "Loop"), IsAlias: true}},
			},
		},
	}
	project := artifact.Assemble([]*artifact.Artifact{money, shop, nil})

	tests := []struct {
		name      string
		ref       artifact.Reference
		wantShape artifact.Shape
		wantType  string // name of the declared type behind the nature; empty for none
	}{
		{"literal collection is direct", collection, artifact.ShapeCollection, ""},
		{"defined type over a collection is its own type", artifact.Named("", "Items"), artifact.ShapeCollection, "Items"},
		{"alias of a collection stays direct", artifact.Named("", "Lookup"), artifact.ShapeCollection, ""},
		{"alias of a defined collection type is that type", artifact.Named("", "Basket"), artifact.ShapeCollection, "Items"},
		{"defined type over a defined collection type is a new type", artifact.Named("", "Wishlist"), artifact.ShapeCollection, "Wishlist"},
		{"struct", artifact.Named("", "Cart"), artifact.ShapeStruct, "Cart"},
		{"defined type over a struct keeps its own identity", artifact.Named("", "Special"), artifact.ShapeStruct, "Special"},
		{"package named differently from its directory", artifact.Named("money", "Ledger"), artifact.ShapeCollection, "Ledger"},
		{"external library is opaque", artifact.Named("db", "Rows"), artifact.ShapeOpaque, ""},
		{"unknown qualifier is opaque", artifact.Named("nowhere", "Thing"), artifact.ShapeOpaque, ""},
		{"predeclared type is opaque", artifact.Named("", "string"), artifact.ShapeOpaque, ""},
		{"cyclic alias is opaque", artifact.Named("", "Loop"), artifact.ShapeOpaque, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertNature(t, project.NatureOf(shop, tt.ref), tt.wantShape, tt.wantType)
		})
	}

	special := project.NatureOf(shop, artifact.Named("", "Special"))
	declared := special.Declaration
	if definition := declared.Definition; len(definition.Fields) != 1 {
		t.Errorf("a defined type over a struct must expose that struct's fields, got %+v", definition.Fields)
	}
	if !project.Declares(artifact.Identity{Package: "example.com/shop", Name: "Cart"}) {
		t.Error("expected the project to declare shop.Cart")
	}
	if project.Declares(artifact.Identity{Package: "example.com/shop", Name: "Ledger"}) {
		t.Error("Ledger belongs to another package")
	}
}

func TestProject_ResolvesConversionsAndGenericFunctions(t *testing.T) {
	cart := artifact.Named("", "Cart")
	parameter := artifact.Named("", "T")
	generic := func(name string, result artifact.Reference, parameters artifact.Parameters, inputs ...artifact.Reference) artifact.Behavior {
		declared := make(artifact.Inputs, 0, len(inputs))
		for _, input := range inputs {
			declared = append(declared, artifact.Input{Type: input})
		}
		return artifact.Behavior{Name: name, Signature: artifact.Signature{Parameters: parameters, Inputs: declared, Result: result}}
	}
	shop := &artifact.Artifact{
		Package:     "example.com/shop",
		PackageName: "shop",
		Contents: artifact.Contents{
			Imports: []artifact.Import{{Path: "github.com/acme/sorting"}},
			Types: []artifact.TypeSpec{
				{Name: "Cart", Definition: artifact.Definition{Underlying: structured, Fields: []artifact.FieldSpec{{Name: "owner"}, {Name: "items", Type: collection}}}},
				{Name: "byPrice", Definition: artifact.Definition{Underlying: collection}},
				{Name: "Loader", Definition: artifact.Definition{Underlying: artifact.FunctionOf(cart)}},
				{Name: "Shop", Definition: artifact.Definition{Underlying: structured, Fields: []artifact.FieldSpec{
					{Name: "load", Type: artifact.FunctionOf(cart)},
					{Name: "reload", Type: artifact.Named("", "Loader")},
					{Name: "loaders", Type: artifact.CollectionOf(artifact.FunctionOf(cart))},
					{Name: "outside", Type: artifact.Named("loading", "Loader")},
				}}},
			},
			Behaviors: artifact.Behaviors{
				generic("First", parameter, artifact.Parameters{"T"}, artifact.CollectionOf(parameter)),
				generic("Same", parameter, artifact.Parameters{"T"}, parameter),
				generic("Pick", artifact.Named("", "V"), artifact.Parameters{"K", "V"}, artifact.CollectionOf(artifact.Named("", "V")), artifact.Named("", "K")),
				generic("Wrap", artifact.CollectionOf(parameter), artifact.Parameters{"T"}, parameter),
			},
		},
	}
	project := artifact.Assemble([]*artifact.Artifact{shop})
	called := func(name string, arguments artifact.Arguments) artifact.Reference {
		result := artifact.Result("", name)
		result.Arguments = arguments
		return result
	}

	t.Run("the result of a generic function takes the types passed or inferred", func(t *testing.T) {
		tests := []struct {
			name      string
			ref       artifact.Reference
			wantShape artifact.Shape
			wantType  string
		}{
			{"written type argument", called("First", artifact.ArgumentsOf(cart)), artifact.ShapeStruct, "Cart"},
			{"inferred from []T", called("First", artifact.InferredFrom(artifact.CollectionOf(cart))), artifact.ShapeStruct, "Cart"},
			{"inferred from T", called("Same", artifact.InferredFrom(cart)), artifact.ShapeStruct, "Cart"},
			{"inferred from the value of map[K]V", called("Pick", artifact.InferredFrom(artifact.CollectionOf(cart))), artifact.ShapeStruct, "Cart"},
			{"a result written as []T", called("Wrap", artifact.InferredFrom(cart)), artifact.ShapeCollection, ""},
			{"an argument of another shape infers nothing", called("First", artifact.InferredFrom(cart)), artifact.ShapeOpaque, ""},
			{"a type that is not named infers nothing", called("Same", artifact.InferredFrom(artifact.CollectionOf(cart))), artifact.ShapeOpaque, ""},
			{"no argument of known type infers nothing", called("Same", artifact.InferredFrom(artifact.Reference{})), artifact.ShapeOpaque, ""},
		}
		for _, tt := range tests {
			assertNamedNature(t, tt.name, project.NatureOf(shop, tt.ref), tt.wantShape, tt.wantType)
		}
	})

	t.Run("a conversion to a type of the Project stands for the value converted", func(t *testing.T) {
		items := artifact.Access{Root: cart, Path: artifact.Path{"items"}}
		if located, found := project.Locate(shop, items.Converted(artifact.Named("", "byPrice"))); !found || located.Label() != "Cart.items" {
			t.Errorf("got (%q, %v), want Cart.items", located.Label(), found)
		}
		if _, found := project.Locate(shop, items.Converted(artifact.Named("sorting", "ByName"))); found {
			t.Error("a conversion to a type outside the Project must stay unresolved")
		}
	})

	t.Run("a call of a value of a function type gives what the type returns", func(t *testing.T) {
		from := artifact.Access{Root: artifact.Named("", "Shop")}
		tests := []struct {
			name    string
			subject artifact.Access
			found   bool
		}{
			{"a field of function type", from.Calling("load").Reaching("items"), true},
			{"a field of a defined function type", from.Calling("reload").Reaching("items"), true},
			{"an element of a collection of functions", from.Reaching("loaders").Element().Invoking().Reaching("items"), true},
			{"a function type held in a variable", artifact.Access{Root: artifact.FunctionOf(cart)}.Invoking().Reaching("items"), true},
			{"a function type outside the Project", from.Calling("outside").Reaching("items"), false},
			{"a result that is not a function, called again", from.Reaching("load").Invoking().Invoking().Reaching("items"), false},
		}
		for _, tt := range tests {
			assertLocatesItems(t, tt.name, project, shop, tt.subject, tt.found)
		}
	})
}

// assertNature checks the shape and the declared type of a nature, and that it is a direct
// collection exactly when it is a collection with no declared type.
func assertNature(t *testing.T, got artifact.Nature, wantShape artifact.Shape, wantType string) {
	t.Helper()
	if identity := got.Identity(); got.Shape != wantShape || identity.Name != wantType {
		t.Errorf("got (%s, %q), want (%s, %q)", got.Shape, identity.Name, wantShape, wantType)
	}
	if got.IsDirectCollection() != (wantShape == artifact.ShapeCollection && wantType == "") {
		t.Errorf("IsDirectCollection=%v disagrees with the expected nature", got.IsDirectCollection())
	}
}

// assertNamedNature checks the shape and the declared type of the nature of the case name.
func assertNamedNature(t *testing.T, name string, got artifact.Nature, wantShape artifact.Shape, wantType string) {
	t.Helper()
	if identity := got.Identity(); got.Shape != wantShape || identity.Name != wantType {
		t.Errorf("%s: got (%s, %q), want (%s, %q)", name, got.Shape, identity.Name, wantShape, wantType)
	}
}

// assertLocatesItems checks that the subject of the case name is located at Cart.items when want
// is true, and is not located when want is false.
func assertLocatesItems(t *testing.T, name string, project *artifact.Project, within *artifact.Artifact, subject artifact.Access, want bool) {
	t.Helper()
	located, found := project.Locate(within, subject)
	if found != want || (found && located.Label() != "Cart.items") {
		t.Errorf("%s: got (%q, %v), want found=%v", name, located.Label(), found, want)
	}
}

func TestAccess_ReachingDoesNotShareStorage(t *testing.T) {
	base := artifact.Access{Root: artifact.Named("", "Order"), Path: []string{"cart"}}
	items := base.Reaching("items")
	prices := base.Reaching("prices")

	if !items.Matches(artifact.Access{Root: base.Root, Path: []string{"cart", "items"}}) {
		t.Errorf("unexpected path %v", items.Path)
	}
	if items.Matches(prices) || items.Matches(base) {
		t.Error("distinct fields must not match")
	}
	if base.ReachesField() != true || (artifact.Access{Root: base.Root}).ReachesField() {
		t.Error("only an access with a path reaches a field")
	}
}

func TestProject_LocateThroughElementsAndResults(t *testing.T) {
	lines := artifact.CollectionOf(artifact.Named("", "Line"))
	orders := artifact.CollectionOf(artifact.Named("", "Order"))
	sales := &artifact.Artifact{
		Package:     "example.com/shop/sales",
		PackageName: "sales",
		Contents: artifact.Contents{
			Types: []artifact.TypeSpec{
				{Name: "Line", Definition: artifact.Definition{Underlying: structured, Fields: []artifact.FieldSpec{{Name: "tags", Type: collection}}}},
				{Name: "Order", Definition: artifact.Definition{Underlying: structured, Fields: []artifact.FieldSpec{{Name: "lines", Type: lines}}}},
				{Name: "Orders", Definition: artifact.Definition{Underlying: orders}},
				{
					Name: "Book",
					Definition: artifact.Definition{
						Underlying: structured,
						Fields: []artifact.FieldSpec{
							{Name: "orders", Type: artifact.Named("", "Orders")},
							{Name: "recent", Type: orders},
						},
					},
				},
				{Name: "Clock", Definition: artifact.Definition{Underlying: artifact.Named("", "int")}},
			},
			Behaviors: []artifact.Behavior{
				{Name: "Latest", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}, Result: artifact.Named("", "Order")}},
				{Name: "All", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}, Result: artifact.Named("", "Orders")}},
				{Name: "First", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Orders"}, Result: artifact.Named("", "Order")}},
				{Name: "Today", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Clock"}, Result: artifact.Named("", "Order")}},
				{Name: "Open", Signature: artifact.Signature{Result: artifact.Named("", "Book")}},
				{Name: "Recent", Signature: artifact.Signature{Result: orders}},
				{Name: "Count", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}}},
			},
		},
	}
	app := &artifact.Artifact{
		Package:     "example.com/shop/app",
		PackageName: "app",
		Contents:    artifact.Contents{Imports: []artifact.Import{{Path: "example.com/shop/sales"}}},
	}
	project := artifact.Assemble([]*artifact.Artifact{sales, app})
	book := artifact.Access{Root: artifact.Named("", "Book")}

	tests := []struct {
		name   string
		within *artifact.Artifact
		access artifact.Access
		want   string // label of the located possession; empty when it must not be found
	}{
		{"element of a defined collection field", sales, book.Reaching("orders").Element().Reaching("lines"), "Order.lines"},
		{"element of a direct collection field", sales, book.Reaching("recent").Element().Reaching("lines"), "Order.lines"},
		{"element of an element", sales, book.Reaching("recent").Element().Reaching("lines").Element().Reaching("tags"), "Line.tags"},
		{"element of a collection variable", sales, artifact.Access{Root: orders}.Element().Reaching("lines"), "Order.lines"},
		{"result of a method", sales, book.Calling("Latest").Reaching("lines"), "Order.lines"},
		{"result of a method of a defined collection", sales, book.Calling("All").Calling("First").Reaching("lines"), "Order.lines"},
		{"result of a method of an opaque defined type", sales, artifact.Access{Root: artifact.Named("", "Clock")}.Calling("Today").Reaching("lines"), "Order.lines"},
		{"result of a function of the package", sales, artifact.Access{Root: artifact.Result("", "Open")}.Reaching("orders"), "Book.orders"},
		{"result of a function of an imported package", app, artifact.Access{Root: artifact.Result("sales", "Open")}.Reaching("orders"), "Book.orders"},
		{"element of the result of a function", sales, artifact.Access{Root: artifact.Result("", "Recent")}.Element().Reaching("lines"), "Order.lines"},
		{"a conversion reads as the type it converts to", sales, artifact.Access{Root: artifact.Result("", "Book")}.Reaching("orders"), "Book.orders"},
		{"a method that returns nothing leads nowhere", sales, book.Calling("Count").Reaching("lines"), ""},
		{"an unknown method leads nowhere", sales, book.Calling("Missing").Reaching("lines"), ""},
		{"an unknown function leads nowhere", sales, artifact.Access{Root: artifact.Result("", "missing")}.Reaching("orders"), ""},
		{"an element of a struct leads nowhere", sales, book.Element().Reaching("orders"), ""},
		{"an element of untyped elements leads nowhere", sales, artifact.Access{Root: collection}.Element().Reaching("lines"), ""},
		{"a path that ends at an element is not a field", sales, book.Reaching("recent").Element(), ""},
		{"a path that ends at a result is not a field", sales, book.Calling("Latest"), ""},
		{"a function of a package that is not imported", sales, artifact.Access{Root: artifact.Result("app", "Open")}.Reaching("orders"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertLocated(t, project, tt.within, tt.access, tt.want)
		})
	}
}

// assertLocated checks that the access within an Artifact is located at the field labelled want,
// or at nothing when want is empty.
func assertLocated(t *testing.T, project *artifact.Project, within *artifact.Artifact, access artifact.Access, want string) {
	t.Helper()
	possession, found := project.Locate(within, access)
	if got := labelOf(possession, found); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func labelOf(possession artifact.Possession, found bool) string {
	if !found {
		return ""
	}
	return possession.Label()
}

func TestProject_FluentMethodsReachAcrossFilesAndImports(t *testing.T) {
	builder := func(path, pkg, method string) *artifact.Artifact {
		return &artifact.Artifact{
			Path:    path,
			Package: pkg,
			Contents: artifact.Contents{Behaviors: []artifact.Behavior{
				{Name: method, Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Query"}, Result: artifact.Named("", "Query")}},
				{Name: "Run", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Query"}, Result: artifact.Named("", "Rows")}},
			}},
		}
	}
	caller := &artifact.Artifact{
		Path:     "app/report.go",
		Package:  "example.com/shop/app",
		Contents: artifact.Contents{Imports: []artifact.Import{{Path: "example.com/shop/query"}}},
	}
	project := artifact.Assemble([]*artifact.Artifact{
		caller,
		builder("app/filter.go", "example.com/shop/app", "Where"),
		builder("query/query.go", "example.com/shop/query", "Limit"),
		builder("other/other.go", "example.com/shop/other", "Skip"),
	})

	fluent := project.FluentMethods(caller)
	if !fluent["Where"] || !fluent["Limit"] {
		t.Errorf("got %v, want the fluent methods of the package and of its imports", fluent)
	}
	if fluent["Skip"] || fluent["Run"] {
		t.Errorf("got %v, want neither a package that is not imported nor a method that returns another type", fluent)
	}
	fluent["Polluted"] = true
	if project.FluentMethods(caller)["Polluted"] {
		t.Error("the caller must not be able to change what the project knows")
	}
}

func TestProject_RelayResolvesWhatTheCalleeDoesToAHandedField(t *testing.T) {
	items := artifact.CollectionOf(artifact.Named("", "Item"))
	shop := &artifact.Artifact{
		Package:     "example.com/shop",
		PackageName: "shop",
		Contents: artifact.Contents{
			Types: []artifact.TypeSpec{
				{Name: "Items", Definition: artifact.Definition{Underlying: items}},
				{
					Name: "Cart",
					Definition: artifact.Definition{
						Underlying: structured,
						Fields: []artifact.FieldSpec{
							{Name: "items", Type: artifact.Named("", "Items")},
							{Name: "raw", Type: items},
						},
					},
				},
			},
			Behaviors: []artifact.Behavior{
				{
					Name: "order",
					Traffic: artifact.Traffic{Intakes: artifact.Intakes{
						{Position: 0, Kind: artifact.HandlingAggregation},
						{Position: 0, Kind: artifact.HandlingMutation},
						{Position: 0, Kind: artifact.HandlingIteration},
						{Position: 2, Kind: artifact.HandlingIteration},
					}},
				},
				{Name: "keep"},
				{Name: "Merge", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Items"}}, Traffic: artifact.Traffic{Intakes: artifact.Intakes{{Position: 0, Kind: artifact.HandlingIteration}}}},
				{Name: "Fill", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Cart"}}, Traffic: artifact.Traffic{Intakes: artifact.Intakes{{Position: 1, Kind: artifact.HandlingMutation}}}},
			},
		},
	}
	app := &artifact.Artifact{
		Package:     "example.com/shop/app",
		PackageName: "app",
		Contents:    artifact.Contents{Imports: []artifact.Import{{Path: "example.com/shop"}}},
	}
	project := artifact.Assemble([]*artifact.Artifact{shop, app})

	cart := artifact.Access{Root: artifact.Named("", "Cart")}
	function := func(qualifier artifact.Qualifier, name string) artifact.Access {
		return artifact.Access{Root: artifact.Result(qualifier, name)}
	}

	tests := []struct {
		name     string
		within   *artifact.Artifact
		through  artifact.Access
		position int
		want     string // "KIND by <performer type> in <routine>"; empty when there is no relay
	}{
		{"the strongest handling of the position wins", shop, function("", "order"), 0, "MUTATION by  in order"},
		{"another position of the same function", shop, function("", "order"), 2, "ITERATION by  in order"},
		{"a position the function does not handle", shop, function("", "order"), 1, ""},
		{"a function that handles nothing", shop, function("", "keep"), 0, ""},
		{"a function of an imported package", app, function("shop", "order"), 0, "MUTATION by  in order"},
		{"a function of a package that is not imported", shop, function("app", "order"), 0, ""},
		{"an unknown function", shop, function("", "missing"), 0, ""},
		{"a method of the receiver type", shop, cart.Calling("Fill"), 1, "MUTATION by Cart in Fill"},
		{"a method of the type of a field", shop, cart.Reaching("items").Calling("Merge"), 0, "ITERATION by Items in Merge"},
		{"a method the type does not declare", shop, cart.Reaching("raw").Calling("Merge"), 0, ""},
		{"a method of an unknown receiver", shop, artifact.Access{Root: artifact.Named("", "Ghost")}.Calling("Fill"), 1, ""},
		{"something that is not a call", shop, cart.Reaching("items"), 0, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRelay(t, project, tt.within, artifact.Handover{Through: tt.through, Position: tt.position}, tt.want)
		})
	}
}

// assertRelay checks that the first relay of the handover within an Artifact renders as want, or
// that there is none when want is empty.
func assertRelay(t *testing.T, project *artifact.Project, within *artifact.Artifact, handover artifact.Handover, want string) {
	t.Helper()
	relays := project.Relays(within, handover)
	got := ""
	if len(relays) > 0 {
		performer := relays[0].Performer
		got = string(relays[0].Kind) + " by " + performer.Name + " in " + relays[0].Routine
	}
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestProject_LocateBeyondFields(t *testing.T) {
	orders := artifact.CollectionOf(artifact.Named("", "Order"))
	lines := artifact.CollectionOf(artifact.Named("", "Line"))
	sales := &artifact.Artifact{
		Package:     "example.com/shop/sales",
		PackageName: "sales",
		Contents: artifact.Contents{
			Types: []artifact.TypeSpec{
				{Name: "Line", Definition: artifact.Definition{Underlying: structured}},
				{Name: "Order", Definition: artifact.Definition{Underlying: structured, Fields: []artifact.FieldSpec{{Name: "lines", Type: lines}}}},
				{Name: "Base", Definition: artifact.Definition{Underlying: structured, Fields: []artifact.FieldSpec{{Name: "orders", Type: orders}}}},
				{
					Name: "Book",
					Definition: artifact.Definition{
						Underlying: structured,
						Fields: []artifact.FieldSpec{
							{Name: "Base", Type: artifact.Named("", "Base"), Kind: artifact.FieldEmbedded},
							{Name: "grid", Type: artifact.CollectionOf(orders)},
						},
					},
				},
				{
					Name: "Store",
					Definition: artifact.Definition{
						Underlying: artifact.Reference{Shape: artifact.ShapeOpaque},
						Methods: artifact.Methods{
							{Name: "Book", Result: artifact.Named("", "Book")},
						},
					},
				},
			},
			Variables: artifact.Variables{
				{Name: "registry", Type: orders},
				{Name: "current", Type: artifact.Named("", "Book")},
			},
			Behaviors: []artifact.Behavior{
				{Name: "Latest", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Base"}, Result: artifact.Named("", "Order")}},
				{Name: "Raw", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Base"}, Result: orders}, Traffic: artifact.Traffic{Yields: artifact.Access{Root: artifact.Named("", "Base")}.Reaching("orders")}},
				{Name: "Again", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}, Result: orders}, Traffic: artifact.Traffic{Yields: artifact.Access{Root: artifact.Named("", "Book")}.Calling("Raw")}},
				{Name: "Loop", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}, Result: orders}, Traffic: artifact.Traffic{Yields: artifact.Access{Root: artifact.Named("", "Book")}.Calling("Loop")}},
				{Name: "Copy", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}, Result: orders}},
				{Name: "All", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}, Result: artifact.SequenceOf(artifact.Named("", "Order"))}},
				{Name: "Indexed", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Book"}, Result: artifact.PairsOf(artifact.Named("", "Order"))}},
				{Name: "Everything", Signature: artifact.Signature{Result: orders}, Traffic: artifact.Traffic{Yields: artifact.Access{Root: artifact.Variable("", "registry")}}},
			},
		},
	}
	app := &artifact.Artifact{
		Package:     "example.com/shop/app",
		PackageName: "app",
		Contents:    artifact.Contents{Imports: []artifact.Import{{Path: "example.com/shop/sales"}}},
	}
	project := artifact.Assemble([]*artifact.Artifact{sales, app})
	book := artifact.Access{Root: artifact.Named("", "Book")}
	store := artifact.Access{Root: artifact.Named("", "Store")}

	tests := []struct {
		name   string
		within *artifact.Artifact
		access artifact.Access
		want   string
	}{
		{"a getter that returns the field", sales, book.Calling("Raw"), "Base.orders"},
		{"a getter that returns another getter", sales, book.Calling("Again"), "Base.orders"},
		{"a getter that returns itself resolves to nothing", sales, book.Calling("Loop"), ""},
		{"a getter that returns a copy", sales, book.Calling("Copy"), ""},
		{"a function that returns a package variable", sales, artifact.Access{Root: artifact.Result("", "Everything")}, "registry"},
		{"a package variable itself", sales, artifact.Access{Root: artifact.Variable("", "registry")}, "registry"},
		{"a package variable of an imported package", app, artifact.Access{Root: artifact.Variable("sales", "registry")}, "registry"},
		{"a field reached from a package variable", sales, artifact.Access{Root: artifact.Variable("", "current")}.Reaching("orders"), "Base.orders"},
		{"an unknown package variable", sales, artifact.Access{Root: artifact.Variable("", "missing")}, ""},
		{"a method promoted from an embedded type", sales, book.Calling("Latest").Reaching("lines"), "Order.lines"},
		{"a method declared by an interface", sales, store.Calling("Book").Reaching("grid"), "Book.grid"},
		{"the variable of a range over an iterator", sales, book.Calling("All").Leading().Reaching("lines"), "Order.lines"},
		{"the second variable of a range over an iterator of pairs", sales, book.Calling("Indexed").Element().Reaching("lines"), "Order.lines"},
		{"the first variable of a range over pairs is not the element", sales, book.Calling("Indexed").Leading().Reaching("lines"), ""},
		{"the first variable of a range over a collection is the index", sales, book.Reaching("orders").Leading().Reaching("lines"), ""},
		{"a collection of collections, level by level", sales, book.Reaching("grid").Element().Element().Reaching("lines"), "Order.lines"},
		{"one level of a collection of collections is still a collection", sales, book.Reaching("grid").Element().Reaching("lines"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertLocated(t, project, tt.within, tt.access, tt.want)
		})
	}
}

func TestProject_RelaysFollowAParameterPassedOn(t *testing.T) {
	call := func(name string) artifact.Access { return artifact.Access{Root: artifact.Result("", name)} }
	items := artifact.Access{Root: artifact.Named("", "Items")}
	shop := &artifact.Artifact{
		Package:     "example.com/shop",
		PackageName: "shop",
		Contents: artifact.Contents{
			Types: []artifact.TypeSpec{{Name: "Items", Definition: artifact.Definition{Underlying: collection}}},
			Behaviors: []artifact.Behavior{
				{Name: "first", Traffic: artifact.Traffic{Forwards: artifact.Forwards{{Position: 0, Through: call("second"), To: 1}}}},
				{
					Name: "second",
					Traffic: artifact.Traffic{
						Intakes:  artifact.Intakes{{Position: 1, Kind: artifact.HandlingIteration}},
						Forwards: artifact.Forwards{{Position: 1, Through: items.Calling("Sort"), To: 0}, {Position: 0, Through: call("first"), To: 0}},
					},
				},
				{Name: "Sort", Signature: artifact.Signature{Receiver: artifact.Receiver{Type: "Items"}}, Traffic: artifact.Traffic{Intakes: artifact.Intakes{{Position: 0, Kind: artifact.HandlingMutation}}}},
				{Name: "spin", Traffic: artifact.Traffic{Forwards: artifact.Forwards{{Position: 0, Through: call("spin"), To: 0}}}},
				{Name: "lost", Traffic: artifact.Traffic{Forwards: artifact.Forwards{{Position: 0, Through: call("nowhere"), To: 0}}}},
			},
		},
	}
	project := artifact.Assemble([]*artifact.Artifact{shop})

	render := func(name string) string {
		relays := project.Relays(shop, artifact.Handover{Through: call(name), Position: 0})
		seen := make([]string, 0, len(relays))
		for _, relay := range relays {
			performer := relay.Performer
			seen = append(seen, fmt.Sprintf("%s by %q in %s", relay.Kind, performer.Name, relay.Routine))
		}
		return strings.Join(seen, "; ")
	}

	if got, want := render("first"), `ITERATION by "" in first; MUTATION by "Items" in first`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := render("spin"); got != "" {
		t.Errorf("a function that only passes the parameter to itself handles nothing, got %s", got)
	}
	if got := render("lost"); got != "" {
		t.Errorf("a parameter passed to an unknown function is not followed, got %s", got)
	}
}

func TestIntakes_AllYieldsEveryIntakeInOrder(t *testing.T) {
	intakes := artifact.Intakes{
		{Position: 1, Kind: artifact.HandlingIteration},
		{Position: 0, Kind: artifact.HandlingMutation, Via: artifact.Named("", "byPrice")},
		{Position: 1, Kind: artifact.HandlingIteration},
	}
	var got []artifact.Intake
	for intake := range intakes.All() {
		got = append(got, intake)
	}
	if fmt.Sprint(got) != fmt.Sprint([]artifact.Intake(intakes)) {
		t.Errorf("got %+v, want every intake in the order it was recorded: %+v", got, intakes)
	}
}

func TestForwards_AllYieldsEveryForwardInOrder(t *testing.T) {
	forwards := artifact.Forwards{
		{Position: 1, Through: artifact.Access{Root: artifact.Named("", "order")}, To: 0},
		{Position: 0, Through: artifact.Access{Root: artifact.Named("", "Cart")}, To: artifact.ReceiverPosition},
		{Position: 1, Through: artifact.Access{Root: artifact.Named("", "order")}, To: 0},
	}
	var got []artifact.Forward
	for forward := range forwards.All() {
		got = append(got, forward)
	}
	if fmt.Sprint(got) != fmt.Sprint([]artifact.Forward(forwards)) {
		t.Errorf("got %+v, want every forward in the order it was recorded: %+v", got, forwards)
	}
}

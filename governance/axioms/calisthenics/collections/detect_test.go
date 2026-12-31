package collections_test

import (
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

const shop = "example.com/shop"

var (
	direct = artifact.Reference{Shape: artifact.ShapeCollection}
	text   = artifact.Named("", "string")
)

func field(name string, ref artifact.Reference) artifact.FieldSpec {
	return artifact.FieldSpec{
		Name: name,
		Type: ref,
		At:   artifact.Location{Path: "shop.go", Line: 7},
	}
}

func structure(name string, fields ...artifact.FieldSpec) artifact.TypeSpec {
	return artifact.TypeSpec{Name: name, Definition: artifact.Definition{Underlying: artifact.Reference{Shape: artifact.ShapeStruct}, Fields: fields}}
}

func defined(name string, underlying artifact.Reference) artifact.TypeSpec {
	return artifact.TypeSpec{Name: name, Definition: artifact.Definition{Underlying: underlying}}
}

func alias(name string, underlying artifact.Reference) artifact.TypeSpec {
	return artifact.TypeSpec{Name: name, Definition: artifact.Definition{Underlying: underlying, IsAlias: true}}
}

// handles builds a behavior owned by owner (empty for a function) that handles root.path once.
func handles(owner string, kind artifact.HandlingKind, root string, path ...string) artifact.Behavior {
	return artifact.Behavior{
		Name:      "Work",
		Signature: artifact.Signature{Receiver: artifact.Receiver{Type: owner}},
		Traffic: artifact.Traffic{Handlings: []artifact.Handling{{
			Kind:    kind,
			Subject: artifact.Access{Root: artifact.Named("", root), Path: path},
			At:      artifact.Location{Path: "shop.go", Line: 20},
		}}},
	}
}

func source(types []artifact.TypeSpec, behaviors ...artifact.Behavior) *artifact.Artifact {
	return &artifact.Artifact{
		Path:        "shop.go",
		Package:     shop,
		PackageName: "shop",
		Contents: artifact.Contents{
			Types:     types,
			Behaviors: behaviors,
		},
	}
}

func custody(t *testing.T, level string, dedicated ...artifact.Identity) collections.Custody {
	t.Helper()
	c, err := collections.Establish(level, dedicated)
	if err != nil {
		t.Fatalf("unexpected error establishing custody: %v", err)
	}
	return c
}

func TestDetect_DefaultLevel(t *testing.T) {
	mixedCart := structure("Cart", field("owner", text), field("items", direct))
	loneCart := structure("Cart", field("items", direct))
	typedCart := structure("Cart", field("owner", text), field("items", artifact.Named("", "Items")))
	items := defined("Items", direct)

	tests := []struct {
		name      string
		dedicated []artifact.Identity
		target    *artifact.Artifact
		want      []string // one substring of the guidance per expected breach
	}{
		{
			name:   "violation: struct with other fields mutates its direct collection",
			target: source([]artifact.TypeSpec{mixedCart}, handles("Cart", artifact.HandlingMutation, "Cart", "items")),
			want:   []string{"'Cart.items' is mutated in 'Work' outside a First-Class Collection"},
		},
		{
			name:   "violation: iteration and aggregation are judged like mutation",
			target: source([]artifact.TypeSpec{mixedCart}, handles("Cart", artifact.HandlingIteration, "Cart", "items"), handles("Cart", artifact.HandlingAggregation, "Cart", "items")),
			want:   []string{"is iterated in", "is aggregated in"},
		},
		{
			name:   "compliant: single-field struct is dedicated automatically",
			target: source([]artifact.TypeSpec{loneCart}, handles("Cart", artifact.HandlingMutation, "Cart", "items")),
		},
		{
			name:   "violation: stranger handles the collection of a dedicated struct",
			target: source([]artifact.TypeSpec{loneCart, structure("Checkout")}, handles("Checkout", artifact.HandlingIteration, "Cart", "items")),
			want:   []string{"outside its dedicated type 'Cart'; move this behavior into 'Cart'"},
		},
		{
			name:   "violation: package-level function is not the dedicated type",
			target: source([]artifact.TypeSpec{loneCart}, handles("", artifact.HandlingMutation, "Cart", "items")),
			want:   []string{"outside its dedicated type 'Cart'"},
		},
		{
			name:   "violation: enclosing struct handles a field of a defined collection type",
			target: source([]artifact.TypeSpec{typedCart, items}, handles("Cart", artifact.HandlingIteration, "Cart", "items")),
			want:   []string{"outside its dedicated type 'Items'; move this behavior into 'Items'"},
		},
		{
			name:   "compliant: the defined collection type handles a field of its own type",
			target: source([]artifact.TypeSpec{typedCart, items}, handles("Items", artifact.HandlingIteration, "Cart", "items")),
		},
		{
			name:   "violation: an alias does not create a dedicated type",
			target: source([]artifact.TypeSpec{structure("Cart", field("owner", text), field("items", artifact.Named("", "Items"))), alias("Items", direct)}, handles("Cart", artifact.HandlingMutation, "Cart", "items")),
			want:   []string{"outside a First-Class Collection"},
		},
		{
			name:      "compliant: configured dedicated struct with auxiliary fields",
			dedicated: []artifact.Identity{{Package: shop, Name: "Cart"}},
			target:    source([]artifact.TypeSpec{mixedCart}, handles("Cart", artifact.HandlingMutation, "Cart", "items")),
		},
		{
			name:      "violation: configured dedicated struct handled by a stranger",
			dedicated: []artifact.Identity{{Package: shop, Name: "Cart"}},
			target:    source([]artifact.TypeSpec{mixedCart, structure("Checkout")}, handles("Checkout", artifact.HandlingMutation, "Cart", "items")),
			want:      []string{"outside its dedicated type 'Cart'"},
		},
		{
			name:   "violation: collection reached through a nested path",
			target: source([]artifact.TypeSpec{mixedCart, structure("Order", field("cart", artifact.Named("", "Cart")))}, handles("Order", artifact.HandlingIteration, "Order", "cart", "items")),
			want:   []string{"'Cart.items' is iterated"},
		},
		{
			name:   "violation: collection promoted from an embedded struct",
			target: source([]artifact.TypeSpec{mixedCart, structure("Basket", artifact.FieldSpec{Name: "Cart", Type: artifact.Named("", "Cart"), Kind: artifact.FieldEmbedded}, field("note", text))}, handles("Basket", artifact.HandlingMutation, "Basket", "items")),
			want:   []string{"'Cart.items' is mutated"},
		},
		{
			name:   "compliant: the field is not a collection",
			target: source([]artifact.TypeSpec{mixedCart}, handles("Cart", artifact.HandlingIteration, "Cart", "owner")),
		},
		{
			name:   "compliant: unresolved root type, missing field and external field type are skipped",
			target: source([]artifact.TypeSpec{structure("Cart", field("owner", text), field("rows", artifact.Named("sql", "Rows")))}, handles("Cart", artifact.HandlingMutation, "Unknown", "items"), handles("Cart", artifact.HandlingMutation, "Cart", "missing"), handles("Cart", artifact.HandlingIteration, "Cart", "rows")),
		},
		{
			name:   "compliant: default level lets a collection coexist with other fields",
			target: source([]artifact.TypeSpec{mixedCart}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := artifact.Assemble([]*artifact.Artifact{tt.target})
			got := collections.Detect(custody(t, collections.LevelDefault, tt.dedicated...), project, tt.target)
			assertBreaches(t, got, tt.want)
		})
	}
}

func TestDetect_RestrictiveLevel(t *testing.T) {
	tests := []struct {
		name      string
		dedicated []artifact.Identity
		target    *artifact.Artifact
		want      []string
	}{
		{
			name:   "violation: direct collection shares the struct even when never handled",
			target: source([]artifact.TypeSpec{structure("Cart", field("owner", text), field("note", text), field("items", direct))}),
			want:   []string{"'Cart.items' shares its struct with 2 other field(s)"},
		},
		{
			name:   "violation: every direct collection in the struct is reported",
			target: source([]artifact.TypeSpec{structure("Cart", field("items", direct), field("prices", direct))}),
			want:   []string{"'Cart.items' shares", "'Cart.prices' shares"},
		},
		{
			name:   "violation: an alias counts as a direct collection",
			target: source([]artifact.TypeSpec{structure("Cart", field("owner", text), field("items", artifact.Named("", "Items"))), alias("Items", direct)}),
			want:   []string{"'Cart.items' shares"},
		},
		{
			name:      "violation: configured dedicated struct is not exempt from isolation",
			dedicated: []artifact.Identity{{Package: shop, Name: "Cart"}},
			target:    source([]artifact.TypeSpec{structure("Cart", field("owner", text), field("items", direct))}, handles("Cart", artifact.HandlingMutation, "Cart", "items")),
			want:      []string{"'Cart.items' shares its struct with 1 other field(s)"},
		},
		{
			name:   "compliant: collection is the only field",
			target: source([]artifact.TypeSpec{structure("Cart", field("items", direct))}),
		},
		{
			name:   "compliant: field of a defined collection type may have companions",
			target: source([]artifact.TypeSpec{structure("Cart", field("owner", text), field("items", artifact.Named("", "Items"))), defined("Items", direct)}),
		},
		{
			name:   "violation: default-level checks still apply",
			target: source([]artifact.TypeSpec{structure("Cart", field("items", direct)), structure("Checkout")}, handles("Checkout", artifact.HandlingIteration, "Cart", "items")),
			want:   []string{"outside its dedicated type 'Cart'"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			project := artifact.Assemble([]*artifact.Artifact{tt.target})
			got := collections.Detect(custody(t, collections.LevelRestrictive, tt.dedicated...), project, tt.target)
			assertBreaches(t, got, tt.want)
		})
	}
}

func TestDetect_ResolvesTypesAcrossPackages(t *testing.T) {
	const cartPkg = "example.com/shop/cart"
	cart := &artifact.Artifact{
		Path:        "cart/cart.go",
		Package:     cartPkg,
		PackageName: "cart",
		Contents:    artifact.Contents{Types: []artifact.TypeSpec{structure("Cart", field("Owner", text), field("Items", direct))}},
	}
	checkout := &artifact.Artifact{
		Path:        "checkout.go",
		Package:     shop,
		PackageName: "shop",
		Contents: artifact.Contents{
			Imports: []artifact.Import{{Path: cartPkg}},
			Behaviors: []artifact.Behavior{{
				Name: "Total",
				Traffic: artifact.Traffic{Handlings: []artifact.Handling{{
					Kind:    artifact.HandlingIteration,
					Subject: artifact.Access{Root: artifact.Named("cart", "Cart"), Path: []string{"Items"}},
					At:      artifact.Location{Path: "checkout.go", Line: 9},
				}}},
			}},
		},
	}

	project := artifact.Assemble([]*artifact.Artifact{cart, checkout})
	got := collections.Detect(custody(t, collections.LevelDefault), project, checkout)
	assertBreaches(t, got, []string{"'Cart.Items' is iterated in 'Total'"})

	alone := artifact.Assemble([]*artifact.Artifact{checkout})
	if got := collections.Detect(custody(t, collections.LevelDefault), alone, checkout); len(got) != 0 {
		t.Errorf("a type outside the project must stay unresolved, got %d breach(es)", len(got))
	}
}

func TestEstablish_RejectsUnknownLevel(t *testing.T) {
	if _, err := collections.Establish("strict", nil); err == nil {
		t.Fatal("expected an error for an unknown level")
	}
	if _, err := collections.Establish("", nil); err != nil {
		t.Fatalf("an empty level must mean the default level, got %v", err)
	}
}

func TestDetect_ToleratesMissingInput(t *testing.T) {
	c := custody(t, collections.LevelRestrictive)
	if got := collections.Detect(c, nil, source(nil)); got != nil {
		t.Errorf("expected nil without a project, got %v", got)
	}
	if got := collections.Detect(c, artifact.Assemble(nil), nil); got != nil {
		t.Errorf("expected nil without a target, got %v", got)
	}
}

func assertBreaches(t *testing.T, got []collections.Breach, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d breach(es), want %d: %+v", len(got), len(want), guidances(got))
	}
	for i, fragment := range want {
		assertBreach(t, i, got[i], fragment)
	}
}

// assertBreach checks that the breach at position has a location and a guidance holding fragment.
func assertBreach(t *testing.T, position int, breach collections.Breach, fragment string) {
	t.Helper()
	if breach.At.Line == 0 {
		t.Errorf("breach %d: missing location", position)
	}
	if !strings.Contains(breach.Guidance(), fragment) {
		t.Errorf("breach %d: guidance %q does not contain %q", position, breach.Guidance(), fragment)
	}
}

func guidances(breaches []collections.Breach) []string {
	out := make([]string, 0, len(breaches))
	for _, b := range breaches {
		out = append(out, b.Guidance())
	}
	return out
}

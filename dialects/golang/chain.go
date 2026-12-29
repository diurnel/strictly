package golang

import (
	"go/ast"
	"go/token"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// span is the stretch of source an expression occupies; it tells apart expressions that start
// at the same place (load and load()).
type span struct {
	from, to token.Pos
}

func spanOf(expr ast.Expr) span {
	return span{from: expr.Pos(), to: expr.End()}
}

// origins holds what the expressions of a function stand for, as known where each is written.
type origins map[span]artifact.Access

// mark remembers what an expression stands for at this point of the function, so that a chain
// that starts at it knows the type its first hop is asked of. A composite literal stands for the
// type it builds. Nothing is remembered while surveying, when there are no origins.
func (o origins) mark(expr ast.Expr, names *lexicon) {
	if o == nil {
		return
	}
	stood, known := names.access(expr)
	if literal, isLiteral := expr.(*ast.CompositeLit); isLiteral {
		built, isBuilt := constructedType(literal)
		stood, known = artifact.Access{Root: built}, isBuilt
	}
	if known {
		o[spanOf(expr)] = stood
	}
}

// of returns what an expression stands for; nothing that can be traced when it is not known.
func (o origins) of(expr ast.Expr) artifact.Access {
	if expr == nil {
		return artifact.Access{}
	}
	return o[spanOf(expr)]
}

// itinerary collects the chains of a function body, in source order.
type itinerary struct {
	locator  locator
	packages map[string]bool
	origins  origins
	chains   route
}

// route holds the chains found so far.
type route []artifact.Chain

func (r *route) add(chain artifact.Chain) {
	*r = append(*r, chain)
}

// chainsIn returns every chain written under a node, including the ones inside the arguments
// of a call and inside function literals. The origins give each chain the type it starts at.
func chainsIn(at locator, node ast.Node, packages map[string]bool, known origins) artifact.Chains {
	travelled := &itinerary{locator: at, packages: packages, origins: known}
	ast.Inspect(node, travelled.visit)
	return artifact.Chains(travelled.chains)
}

func (i *itinerary) visit(node ast.Node) bool {
	switch expr := node.(type) {
	case *ast.CallExpr:
		i.follow(expr)
		return false
	case *ast.SelectorExpr:
		i.follow(expr)
		return false
	}
	return true
}

// follow records the chain that ends at an expression and visits what hangs off it.
func (i *itinerary) follow(expr ast.Expr) {
	i.record(expr)
	i.descend(expr)
}

func (i *itinerary) record(expr ast.Expr) {
	start, taken := unwindChain(expr, nil, false)
	if start.name == "" || !taken.isChain() {
		return
	}
	i.chains.add(artifact.Chain{
		Initiator:     start.name,
		IsPackageCall: start.isIdentifier && i.packages[start.name],
		Steps:         taken.names(),
		Route:         start.route(taken, i.origins),
		At:            i.locator.at(start.node.Pos()),
	})
}

// descend follows the spine of a recorded chain down to its origin. The hops on the spine are
// already part of that chain; only what hangs off it (arguments, indexes, the origin) is visited.
func (i *itinerary) descend(expr ast.Expr) {
	switch node := expr.(type) {
	case *ast.CallExpr:
		i.inspect(node.Args...)
		i.descend(node.Fun)
	case *ast.SelectorExpr:
		i.descend(node.X)
	case *ast.ParenExpr:
		i.descend(node.X)
	case *ast.StarExpr:
		i.descend(node.X)
	case *ast.TypeAssertExpr:
		i.descend(node.X)
	case *ast.IndexExpr:
		i.inspect(node.Index)
		i.descend(node.X)
	default:
		i.inspect(expr)
	}
}

func (i *itinerary) inspect(exprs ...ast.Expr) {
	for _, expr := range exprs {
		ast.Inspect(expr, i.visit)
	}
}

// origin is where a chain starts.
type origin struct {
	name         string
	node         ast.Expr
	isIdentifier bool     // A bare name, the only origin that can be a package
	asserted     ast.Expr // The last type assertion on the way (v.(T)); nil when there is none
	after        int      // Hops written after that assertion
}

// assertedAt remembers the type assertion a chain passes through: from there on, the type is
// the one the assertion names, whatever led to it.
func (o origin) assertedAt(assertion *ast.TypeAssertExpr, after int) origin {
	o.asserted, o.after = assertion, after
	return o
}

// typedAt is the expression that gives the chain its type: the assertion, or the origin itself.
func (o origin) typedAt() ast.Expr {
	if o.asserted != nil {
		return o.asserted
	}
	return o.node
}

// route writes the chain as the Access it reaches, from the type it is known to have.
func (o origin) route(taken trail, known origins) artifact.Access {
	typed := o.typedHops(taken)
	return typed.from(known.of(o.typedAt()))
}

// typedHops keeps the hops whose type is known from where the chain is typed.
func (o origin) typedHops(taken trail) trail {
	if o.asserted == nil {
		return taken
	}
	return taken[len(taken)-o.after:]
}

// hop is one step of a chain as written: a call, the read of a field, or the element taken by
// indexing, which is not a hop of its own but changes the type the next hop is asked of.
type hop struct {
	name    string
	called  bool
	element bool
}

// trail holds the hops of a chain, first to last.
type trail []hop

// before returns the trail with a hop placed ahead of the others.
func (t trail) before(first hop) trail {
	return append(trail{first}, t...)
}

// names lists the hops by name, leaving out the elements taken along the way.
func (t trail) names() artifact.Steps {
	names := make(artifact.Steps, 0, len(t))
	for _, taken := range t {
		names = taken.namedAmong(names)
	}
	return names
}

// calls counts the hops that are calls.
func (t trail) calls() int {
	calls := 0
	for _, taken := range t {
		calls += taken.callCount()
	}
	return calls
}

// isChain reports whether the trail is worth recording: any chain with a call, and a chain of
// reads when it has two hops or more.
func (t trail) isChain() bool {
	hops := len(t.names())
	return hops >= 2 || (hops == 1 && t.calls() == 1)
}

// from writes the trail as the Access it reaches, starting at what the origin stands for.
func (t trail) from(start artifact.Access) artifact.Access {
	reached := start
	for _, taken := range t {
		reached = taken.beyond(reached)
	}
	return reached
}

// namedAmong adds the name of the hop to the names; an element has none.
func (h hop) namedAmong(names artifact.Steps) artifact.Steps {
	if h.element {
		return names
	}
	return append(names, h.name)
}

func (h hop) callCount() int {
	if h.called {
		return 1
	}
	return 0
}

func (h hop) beyond(reached artifact.Access) artifact.Access {
	if h.element {
		return reached.Element()
	}
	if h.called {
		return reached.Calling(h.name)
	}
	return reached.Reaching(h.name)
}

// unwindChain walks a chain from its last hop back to its origin. Slicing, dereferencing,
// parentheses and type assertions are transparent, and indexing takes an element:
// orders[0].Customer().Wallet() starts at orders. A chain that starts at a function, a composite
// literal or a called function literal starts there; any other origin has no name and is not
// reported. The called flag says whether the expression is the function of a call.
func unwindChain(expr ast.Expr, taken trail, called bool) (origin, trail) {
	switch node := expr.(type) {
	case *ast.CallExpr:
		return unwindCall(node, taken)
	case *ast.SelectorExpr:
		return unwindChain(node.X, taken.before(hop{name: node.Sel.Name, called: called}), false)
	case *ast.IndexExpr:
		return unwindChain(node.X, taken.before(hop{element: true}), false)
	case *ast.CompositeLit:
		return origin{name: literalName(node), node: node}, taken
	case *ast.FuncLit:
		return origin{name: "func", node: node}, taken
	case *ast.Ident:
		return origin{name: node.Name, node: node, isIdentifier: true}, taken
	case *ast.TypeAssertExpr:
		start, whole := unwindChain(node.X, taken, false)
		return start.assertedAt(node, len(taken)), whole
	}
	if wrapped, isWrapper := wrappedBy(expr); isWrapper {
		return unwindChain(wrapped, taken, false)
	}
	return origin{}, nil
}

// unwindCall continues through a call. A call to a plain function is where the chain starts:
// what the function returns is the value the first hop is asked of.
func unwindCall(call *ast.CallExpr, taken trail) (origin, trail) {
	if function, plain := call.Fun.(*ast.Ident); plain {
		return origin{name: function.Name, node: call, isIdentifier: true}, taken
	}
	return unwindChain(call.Fun, taken, true)
}

// wrappedBy returns the expression inside a form that does not change which value a chain is
// called on: (x), *x, &x, x.(T), x[i, j] and x[a:b].
func wrappedBy(expr ast.Expr) (ast.Expr, bool) {
	switch node := expr.(type) {
	case *ast.ParenExpr:
		return node.X, true
	case *ast.StarExpr:
		return node.X, true
	case *ast.UnaryExpr:
		return node.X, true
	case *ast.IndexListExpr:
		return node.X, true
	case *ast.SliceExpr:
		return node.X, true
	}
	return nil, false
}

// literalName names the type built by a composite literal (Cart{} => Cart, shop.Cart{} => Cart).
func literalName(lit *ast.CompositeLit) string {
	if qualified, ok := lit.Type.(*ast.SelectorExpr); ok {
		return qualified.Sel.Name
	}
	if lit.Type == nil {
		return ""
	}
	return unwrapTypeName(lit.Type)
}

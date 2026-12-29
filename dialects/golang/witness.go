package golang

import (
	"go/ast"
	"go/token"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// witness walks one function body in source order, following simple aliases,
// and records the mutations, iterations and aggregations applied to fields.
type witness struct {
	names    *lexicon
	clerk    *clerk
	binder   binder
	courier  courier
	closures int // Function literals currently open; their returns are not the function's
}

// newWitness is a witness that records in the transcript what it sees. The package-level
// variables are given while surveying the declarations of a file, and are nil in a function.
func newWitness(at locator, names *lexicon, record *transcript, variables *declared) *witness {
	recording := &clerk{locator: at, names: names, record: record}
	return &witness{
		names:   names,
		clerk:   recording,
		binder:  binder{names: names, clerk: recording, inventory: inventory{variables: variables, locator: at}},
		courier: courier{names: names, clerk: recording, imported: names.imported},
	}
}

// visit keeps the lexical scopes in step with the walk: ast.Inspect announces the end of a node
// with nil, which is when the scope that node opened is closed.
func (w *witness) visit(node ast.Node) bool {
	if node == nil {
		w.names.leave()
		return false
	}
	w.names.enter(node)
	if w.observe(node) {
		return true
	}
	w.names.leave()
	return false
}

// observe records what a node does and reports whether its children are still to be walked.
func (w *witness) observe(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.AssignStmt:
		w.assign(n)
		return false
	case *ast.DeclStmt:
		w.admitDeclaration(n.Decl)
		return false
	case *ast.IncDecStmt:
		w.clerk.noteElementWrite(n.X)
	case *ast.RangeStmt:
		w.clerk.iterate(n.X, n.For)
		w.binder.loop(n)
	case *ast.ForStmt:
		w.clerk.countedLoop(n)
	case *ast.CallExpr:
		w.courier.call(n)
	case *ast.ReturnStmt:
		w.yield(n)
	case *ast.FuncLit:
		w.enclose(n)
		return false
	case *ast.Ident, *ast.CompositeLit, *ast.TypeAssertExpr:
		w.names.mark(n.(ast.Expr))
	}
	return true
}

// enclose walks a function literal as part of the function that holds it, except for its
// returns, which are the literal's own.
func (w *witness) enclose(literal *ast.FuncLit) {
	w.names.admitFields(literal.Type.Params, unseated)
	w.closures++
	ast.Inspect(literal.Body, w.visit)
	w.closures--
}

// yield records the field or package variable a function returns as it is; the returns of a
// function literal are its own.
func (w *witness) yield(stmt *ast.ReturnStmt) {
	if w.closures > 0 || len(stmt.Results) == 0 {
		return
	}
	w.clerk.yield(stmt.Results[0])
}

func (w *witness) assign(stmt *ast.AssignStmt) {
	for _, value := range stmt.Rhs {
		ast.Inspect(value, w.visit)
	}
	for _, target := range stmt.Lhs {
		ast.Inspect(target, w.visit)
		w.clerk.noteElementWrite(target)
	}
	w.binder.assign(stmt)
}

func (w *witness) admitDeclaration(decl ast.Decl) {
	gen, ok := decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.VAR {
		return
	}
	for _, spec := range gen.Specs {
		w.admitVariables(spec.(*ast.ValueSpec))
	}
}

func (w *witness) admitVariables(spec *ast.ValueSpec) {
	for _, value := range spec.Values {
		ast.Inspect(value, w.visit)
	}
	w.binder.admitVariables(spec)
}

// clerk writes down, in the transcript of the function, what is done to the fields, the package
// variables and the parameters the expressions stand for, and where.
type clerk struct {
	locator locator
	names   *lexicon
	record  *transcript
}

func (c *clerk) note(kind artifact.HandlingKind, subject artifact.Access, pos token.Pos) {
	c.record.note(artifact.Handling{Kind: kind, Subject: subject, At: c.locator.at(pos)})
}

// handle records an operation applied to an expression, when the expression is a field or a
// parameter of the function. It reports whether there was something to record.
func (c *clerk) handle(kind artifact.HandlingKind, expr ast.Expr, pos token.Pos) bool {
	c.absorbConverted(kind, expr)
	absorbed := c.absorb(kind, expr)
	if subject, found := c.names.subject(expr); found {
		c.note(kind, subject, pos)
		return true
	}
	return absorbed
}

// absorb records an operation applied to a parameter itself, through slicing, pointers and
// aliases. The caller that passes a field in that position is the one that answers for it.
func (c *clerk) absorb(kind artifact.HandlingKind, expr ast.Expr) bool {
	held, via := c.names.parameterOf(expr)
	if !held.taken() {
		return false
	}
	c.record.absorb(artifact.Intake{Position: held.position(), Kind: kind, Via: via})
	return true
}

// absorbConverted records an operation applied to a parameter converted to another type
// (sort.Sort(byPrice(items))): it counts only when the Project knows the type.
func (c *clerk) absorbConverted(kind artifact.HandlingKind, expr ast.Expr) {
	found := c.names.conversion(expr)
	if held, target, converted := found.parameter(c.names.horizon); converted {
		c.record.absorb(artifact.Intake{Position: held.position(), Kind: kind, Via: target})
	}
}

// iterate records the iteration of what a range ranges over, also through len(...).
func (c *clerk) iterate(ranged ast.Expr, pos token.Pos) {
	if !c.handle(artifact.HandlingIteration, ranged, pos) {
		c.handleMeasured(ranged, pos)
	}
}

// handleMeasured records an iteration over what len(...) measures: for range len(f).
func (c *clerk) handleMeasured(expr ast.Expr, pos token.Pos) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 || !callsBuiltin(call, "len") {
		return false
	}
	return c.handle(artifact.HandlingIteration, call.Args[0], pos)
}

// countedLoop records for i := 0; i < len(f); i++.
func (c *clerk) countedLoop(stmt *ast.ForStmt) {
	if stmt.Cond == nil {
		return
	}
	noted := false
	ast.Inspect(stmt.Cond, func(node ast.Node) bool {
		expr, ok := node.(ast.Expr)
		if !ok || noted {
			return !noted
		}
		noted = c.handleMeasured(expr, stmt.For)
		return !noted
	})
}

// noteElementWrite records f[k] = v, f[k] += v and f[k]++.
func (c *clerk) noteElementWrite(target ast.Expr) {
	index, ok := target.(*ast.IndexExpr)
	if !ok {
		return
	}
	c.handle(artifact.HandlingMutation, unindexed(index.X), target.Pos())
}

// noteTruncation records f = f[a:b], the idiom for dropping elements in place.
func (c *clerk) noteTruncation(target, value ast.Expr) {
	if _, isVariable := target.(*ast.Ident); isVariable {
		return
	}
	if _, isSlicing := value.(*ast.SliceExpr); !isSlicing {
		return
	}
	written, known := c.names.subject(target)
	read, found := c.names.subject(value)
	if known && found && written.Matches(read) {
		c.note(artifact.HandlingMutation, written, target.Pos())
	}
}

// yield records the field or package variable returned as it is. A returned copy resolves to
// nothing and yields nothing.
func (c *clerk) yield(result ast.Expr) {
	if returned, known := c.names.returnedAsIs(result); known {
		c.record.yield(returned)
	}
}

func (c *clerk) deliver(subject, through artifact.Access, position int, arg ast.Expr) {
	c.record.deliver(artifact.Handover{Subject: subject, Through: through, Position: position, At: c.locator.at(arg.Pos())})
}

// forward records a parameter passed on to a function, unless it is not a parameter.
func (c *clerk) forward(held seat, through artifact.Access, position int, via artifact.Reference) {
	if held.taken() {
		c.record.forward(artifact.Forward{Position: held.position(), Through: through, To: position, Via: via})
	}
}

// binder learns what each name stands for from the statements that give it a value: assignments,
// var declarations and the variables of a range.
type binder struct {
	names     *lexicon
	clerk     *clerk
	inventory inventory
}

// assign learns what the targets of an assignment or a short variable declaration stand for.
func (b binder) assign(stmt *ast.AssignStmt) {
	if stmt.Tok != token.ASSIGN && stmt.Tok != token.DEFINE {
		return
	}
	declares := stmt.Tok == token.DEFINE
	if len(stmt.Lhs) != len(stmt.Rhs) {
		b.spread(stmt, declares)
		return
	}
	for i, target := range stmt.Lhs {
		b.settle(target, stmt.Rhs[i], declares)
	}
}

// spread handles one value given to several targets (cart, err := repo.Cart(); v, ok := m[k]):
// the first target stands for the value, the others for nothing that can be traced.
func (b binder) spread(stmt *ast.AssignStmt, declares bool) {
	b.settle(stmt.Lhs[0], stmt.Rhs[0], declares)
	for _, target := range stmt.Lhs[1:] {
		b.names.give(target, binding{}, declares)
	}
}

func (b binder) settle(target, value ast.Expr, declares bool) {
	b.clerk.noteTruncation(target, value)
	ident, ok := target.(*ast.Ident)
	if !ok {
		return
	}
	b.names.give(ident, b.valued(ident.Name, value), declares)
}

// valued is what a name stands for after it receives a value. A name that receives a function
// or a method (load := repo.Load) gives, when it is called, what that function or method returns.
func (b binder) valued(name string, value ast.Expr) binding {
	if literal, isFunction := value.(*ast.FuncLit); isFunction {
		return b.inventory.holding(name, literal)
	}
	if held, isAlias := b.names.aliased(value); isAlias {
		return held
	}
	found := b.names.conversion(value)
	if held, converted := found.binding(b.names); converted {
		return held
	}
	if access, ok := b.names.access(value); ok {
		held, calls := standingFor(access), b.names.calls()
		held.returns, _ = calls.calledThrough(value)
		return held
	}
	if ref, ok := constructedType(value); ok {
		return standingFor(artifact.Access{Root: ref})
	}
	if derivesFrom(name, value) {
		return b.names.held(name)
	}
	return binding{}
}

// admitVariables declares the names of one var declaration.
func (b binder) admitVariables(spec *ast.ValueSpec) {
	for i, name := range spec.Names {
		b.admitVariable(name, b.variable(spec, i), writtenType(spec, i))
	}
}

// variable is what the i-th name of a var declaration stands for.
func (b binder) variable(spec *ast.ValueSpec, index int) binding {
	if spec.Type != nil {
		return declaredAs(spec.Type)
	}
	if len(spec.Values) != len(spec.Names) {
		return binding{}
	}
	return b.valued(spec.Names[index].Name, spec.Values[index])
}

// admitVariable declares one name of a var declaration; a package-level variable is counted.
func (b binder) admitVariable(name *ast.Ident, held binding, written artifact.Reference) {
	if b.inventory.surveying() && name.Name != "_" {
		held = b.inventory.count(name, held, written)
	}
	b.names.declare(name.Name, held)
}

// inventory keeps the package-level variables of a file seen while its declarations are surveyed.
type inventory struct {
	variables *declared // Nil in a function, where a var is a local variable
	locator   locator
}

// surveying reports whether the inventory is kept while the package-level declarations of a
// file are walked, where a var is a package variable.
func (i inventory) surveying() bool {
	return i.variables != nil
}

// count records a package-level variable with its type and returns what it stands for: itself,
// so the Project can tell which variable is handled. A collection written in the declaration is
// recorded as such whatever its elements, like a field.
func (i inventory) count(name *ast.Ident, held binding, written artifact.Reference) binding {
	recorded := typeOf(held)
	if written.Shape == artifact.ShapeCollection {
		recorded = written
	}
	i.variables.record(artifact.VariableSpec{Name: name.Name, Type: recorded, At: i.locator.at(name.Pos())})
	itself := standingFor(artifact.Access{Root: artifact.Variable("", name.Name)})
	itself.returns = held.returns
	return itself
}

// holding is what a name stands for after it receives a function literal. A package-level
// variable is called like the function it holds, which the Project knows by the variable's name.
func (i inventory) holding(name string, literal *ast.FuncLit) binding {
	if i.surveying() {
		return binding{returns: artifact.Access{Root: artifact.Result("", name)}}
	}
	return calling(literal.Type)
}

// loop learns what the variables of a range stand for: the value variable is an element of the
// collection being ranged over. A range without a key or a value gives it nothing.
func (b binder) loop(stmt *ast.RangeStmt) {
	if stmt.Tok != token.DEFINE && stmt.Tok != token.ASSIGN {
		return
	}
	declares := stmt.Tok == token.DEFINE
	leading, element := b.ranged(stmt.X)
	b.names.give(stmt.Key, leading, declares)
	b.names.give(stmt.Value, element, declares)
}

// ranged is what the variables of a range over a collection stand for: the value variable is an
// element; the first variable is the element too when the range is over an iterator that
// delivers one value at a time, which the Project tells apart.
func (b binder) ranged(over ast.Expr) (leading, element binding) {
	source, known := b.names.access(unsliced(over))
	if !known {
		return binding{}, binding{}
	}
	return standingFor(source.Leading()), standingFor(source.Element())
}

// courier follows what a call is given: the fields and the parameters handed over to a function
// of the Project, and what the builtins and the toolkits do to the Collections they receive.
type courier struct {
	names    *lexicon
	clerk    *clerk
	imported imported
}

func (c courier) call(call *ast.CallExpr) {
	c.names.mark(call)
	c.handOver(call)
	if fun, ok := call.Fun.(*ast.Ident); ok {
		c.builtinCall(fun.Name, call)
		return
	}
	c.toolkitCall(call)
}

// handOver records each field passed as an argument to a call that may be resolved to a
// function or method of the Project.
func (c courier) handOver(call *ast.CallExpr) {
	through, traceable := c.names.access(call)
	if !traceable {
		return
	}
	c.handOverReceiver(call, through)
	for position, arg := range call.Args {
		c.handOverArgument(through, position, arg)
	}
}

func (c courier) handOverArgument(through artifact.Access, position int, arg ast.Expr) {
	if held, via := c.names.parameterOf(arg); held.taken() {
		c.clerk.forward(held, through, position, via)
		return
	}
	c.passOnConverted(through, position, arg)
	subject, isField := c.names.subject(arg)
	if !isField {
		return
	}
	c.clerk.deliver(subject, through, position, arg)
}

// handOverReceiver records the value a method is called on, when it is a conversion or a
// variable given one: byPrice(c.items).Swap(0, 1) hands c.items over to Swap, as its receiver.
func (c courier) handOverReceiver(call *ast.CallExpr, through artifact.Access) {
	method, isMethod := call.Fun.(*ast.SelectorExpr)
	if !isMethod {
		return
	}
	if held, via := c.names.parameterOf(method.X); via.IsNamed() {
		c.clerk.forward(held, through, artifact.ReceiverPosition, via)
	}
	c.passOnConverted(through, artifact.ReceiverPosition, method.X)
	if subject, found := c.names.subject(method.X); found && subject.IsConverted() {
		c.clerk.deliver(subject, through, artifact.ReceiverPosition, method.X)
	}
}

// passOnConverted records a parameter converted to another type and passed on
// (sortAll(byPrice(items))): it is followed only when the Project knows the type.
func (c courier) passOnConverted(through artifact.Access, position int, expr ast.Expr) {
	found := c.imported.conversion(expr)
	held, target, _ := found.parameter(c.names.horizon)
	c.clerk.forward(held, through, position, target)
}

func (c courier) builtinCall(name string, call *ast.CallExpr) {
	if !mutatingBuiltins[name] || len(call.Args) == 0 {
		return
	}
	c.clerk.handle(artifact.HandlingMutation, call.Args[0], call.Pos())
}

// toolkitCall records what a function of a toolkit does to each Collection it receives.
func (c courier) toolkitCall(call *ast.CallExpr) {
	kit, function := c.imported.tool(call.Fun)
	if !kit.handles(function) {
		return
	}
	for position, arg := range call.Args {
		c.clerk.handle(kit.kindAt(function, position), c.imported.behind(arg), call.Pos())
	}
}

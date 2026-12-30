package golang

import (
	"go/ast"
	"go/token"
	"slices"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// lexicon is what every expression stands for at the point of a function being walked: the
// names of the lexical scopes open there, the imported packages with their toolkits, and what
// each expression stood for where it was written.
type lexicon struct {
	*horizon
	imported imported
	origins  origins // What each name, call and literal stands for where it is written; nil while surveying
}

// newLexicon is the lexicon of a walk that starts with the scopes given.
func newLexicon(known scopes, packages map[string]bool, kits toolkits, seen origins) *lexicon {
	names := &horizon{known: known}
	return &lexicon{
		horizon:  names,
		imported: imported{packages: packages, toolkits: kits, shadowing: names},
		origins:  seen,
	}
}

// mark remembers what an expression stands for at this point of the function.
func (l *lexicon) mark(expr ast.Expr) {
	l.origins.mark(expr, l)
}

// calls resolves what the calls written at this point of the function give.
func (l *lexicon) calls() invocation {
	return invocation{names: l}
}

// function resolves what names a function of the package or of an imported one, written at this
// point of the function.
func (l *lexicon) function(fun ast.Expr) (artifact.Reference, bool) {
	return l.imported.function(fun)
}

// conversion recognizes T(x), written at this point of the function.
func (l *lexicon) conversion(expr ast.Expr) conversion {
	return l.imported.conversion(expr)
}

// returnedAsIs resolves a returned expression to what it stands for, looking through a conversion
// (return byPrice(c.items)), which keeps the value it converts.
func (l *lexicon) returnedAsIs(result ast.Expr) (artifact.Access, bool) {
	found := l.conversion(result)
	if converted, isConversion := found.access(l); isConversion {
		return converted, true
	}
	return l.access(result)
}

// subject resolves an expression to what may hold a collection (a field, a package variable or
// the result of a call), looking through slicing (f[a:b]) and conversions (byPrice(c.items)).
func (l *lexicon) subject(expr ast.Expr) (artifact.Access, bool) {
	found := l.conversion(expr)
	if converted, isConversion := found.access(l); isConversion {
		return converted, true
	}
	access, known := l.access(unsliced(expr))
	return access, known && access.IsSubject()
}

// access resolves an expression to the variable, field, element or result it denotes, when known.
func (l *lexicon) access(expr ast.Expr) (artifact.Access, bool) {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return l.access(e.X)
	case *ast.StarExpr:
		return l.access(e.X)
	case *ast.UnaryExpr:
		return l.addressed(e)
	case *ast.TypeAssertExpr:
		return asserted(e)
	case *ast.Ident:
		return l.named(e)
	case *ast.SelectorExpr:
		return l.selected(e)
	case *ast.IndexExpr:
		return l.indexed(e)
	case *ast.CallExpr:
		calls := l.calls()
		return calls.returned(e)
	}
	return artifact.Access{}, false
}

// named resolves a name. One that nothing in the function or the file declares, and that is
// not an imported package, may be a package-level variable declared in another file.
func (l *lexicon) named(name *ast.Ident) (artifact.Access, bool) {
	if l.declares(name.Name) {
		held := l.held(name.Name)
		return held.access, held.known
	}
	if l.imported.names(name.Name) || builtins[name.Name] || predeclared[name.Name] {
		return artifact.Access{}, false
	}
	return artifact.Access{Root: artifact.Variable("", name.Name)}, true
}

// addressed resolves &x to x, and <-ch to what the channel delivers.
func (l *lexicon) addressed(unary *ast.UnaryExpr) (artifact.Access, bool) {
	if unary.Op == token.AND {
		return l.access(unary.X)
	}
	if unary.Op == token.ARROW {
		return l.received(unary.X)
	}
	return artifact.Access{}, false
}

// received resolves a receive from a channel to the value it delivers.
func (l *lexicon) received(channel ast.Expr) (artifact.Access, bool) {
	source, known := l.access(channel)
	if !known {
		return artifact.Access{}, false
	}
	return source.Leading(), true
}

// asserted resolves v.(T) to a value of type T; the type switch form v.(type) names no type.
func asserted(assertion *ast.TypeAssertExpr) (artifact.Access, bool) {
	if assertion.Type == nil {
		return artifact.Access{}, false
	}
	asserted := referenceOf(assertion.Type)
	return artifact.Access{Root: asserted}, asserted.IsTraceable()
}

func (l *lexicon) selected(selector *ast.SelectorExpr) (artifact.Access, bool) {
	if base, known := l.access(selector.X); known {
		return base.Reaching(selector.Sel.Name), true
	}
	if pkg, ok := selector.X.(*ast.Ident); ok && l.imported.imports(pkg.Name) {
		return artifact.Access{Root: artifact.Variable(artifact.Qualifier(pkg.Name), selector.Sel.Name)}, true
	}
	return artifact.Access{}, false
}

// indexed resolves f[i] to an element of f.
func (l *lexicon) indexed(index *ast.IndexExpr) (artifact.Access, bool) {
	base, known := l.access(index.X)
	if !known {
		return artifact.Access{}, false
	}
	return base.Element(), true
}

// horizon is the names a function can see at the point being walked: the lexical scopes open
// there, kept in step with the walk.
type horizon struct {
	known  scopes
	walked nesting
}

// enter opens a scope when the node starts one.
func (h *horizon) enter(node ast.Node) {
	opened := opensScope(node)
	h.walked.push(opened)
	if opened {
		h.known = h.known.opened()
	}
}

// leave closes the scope the node being left opened, if any.
func (h *horizon) leave() {
	if h.walked.pop() {
		h.known = h.known.closed()
	}
}

// held returns what a name stands for; the zero binding when nothing declares it.
func (h *horizon) held(name string) binding {
	return h.known.held(name)
}

// declare introduces a name in the innermost scope.
func (h *horizon) declare(name string, held binding) {
	h.known.declare(name, held)
}

// declares reports whether the function or the file declares a name.
func (h *horizon) declares(name string) bool {
	_, declared := h.known.frameOf(name)
	return declared
}

// give records that a target receives a value; only plain variables are tracked.
func (h *horizon) give(target ast.Expr, held binding, declares bool) {
	if ident, ok := target.(*ast.Ident); ok {
		h.known.set(ident.Name, held, declares)
	}
}

// aliased is what a name stands for when it receives another name: the parameter or the variable
// that name stands for.
func (h *horizon) aliased(value ast.Expr) (binding, bool) {
	if held, _ := h.parameterOf(value); held.taken() {
		return h.held(unwrapped(value).(*ast.Ident).Name), true
	}
	alias, isName := value.(*ast.Ident)
	if !isName || !h.declares(alias.Name) {
		return binding{}, false
	}
	return h.held(alias.Name), true
}

// seatOf returns the parameter or the receiver an expression stands for; none otherwise.
func (h *horizon) seatOf(expr ast.Expr) seat {
	held, _ := h.parameterOf(expr)
	return held
}

// parameterOf returns the parameter or the receiver an expression stands for, with the type it
// was converted to on the way (sorted := byPrice(items)); none otherwise.
func (h *horizon) parameterOf(expr ast.Expr) (seat, artifact.Reference) {
	name, isName := unwrapped(expr).(*ast.Ident)
	if !isName {
		return unseated, artifact.Reference{}
	}
	held := h.known.held(name.Name)
	return held.seat, held.via
}

// admitSignature declares what a function declaration brings into scope.
func (h *horizon) admitSignature(function *ast.FuncDecl) {
	if function == nil {
		return
	}
	h.admitFields(function.Recv, receiverSeat)
	h.admitParameters(function.Type.Params)
	h.admitFields(function.Type.Results, unseated)
}

// admitFields declares the names of a receiver, of the results or of the parameters of a
// function literal, all in the same seat.
func (h *horizon) admitFields(list *ast.FieldList, sitting seat) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		h.admitField(field, sitting)
	}
}

// admitParameters declares the parameters of the function, each with its position.
// A parameter without a name still takes a position.
func (h *horizon) admitParameters(list *ast.FieldList) {
	position := 0
	for _, field := range list.List {
		position = h.admitParameter(field, position)
	}
}

// admitParameter declares the names of one parameter declaration (a, b T) and returns the
// position after them.
func (h *horizon) admitParameter(field *ast.Field, position int) int {
	held := declaredAs(field.Type)
	for offset, name := range field.Names {
		held.seat = parameterSeat(position + offset)
		h.known.declare(name.Name, held)
	}
	return position + max(len(field.Names), 1)
}

func (h *horizon) admitField(field *ast.Field, sitting seat) {
	held := declaredAs(field.Type)
	held.seat = sitting
	for _, name := range field.Names {
		h.known.declare(name.Name, held)
	}
}

// imported is the packages a file imports, by their local names, with the toolkits among them.
// A variable that shadows one of those names hides the package.
type imported struct {
	packages  map[string]bool // Local names of the imported packages
	toolkits  toolkits
	shadowing *horizon // The names that may hide a package
}

// names reports whether a package is imported under a name, shadowed or not.
func (i imported) names(name string) bool {
	return i.packages[name]
}

// imports reports whether a name is an imported package, and not a variable that shadows it.
func (i imported) imports(name string) bool {
	return i.packages[name] && !i.shadowing.declares(name)
}

// function resolves what names a function of the package (load) or of an imported one
// (shop.Load), never a variable, a builtin or a method. The same name may be that of a type,
// when the call is a conversion.
func (i imported) function(fun ast.Expr) (artifact.Reference, bool) {
	switch f := fun.(type) {
	case *ast.Ident:
		return artifact.Result("", f.Name), !i.shadowing.declares(f.Name) && !builtins[f.Name] && !predeclared[f.Name]
	case *ast.SelectorExpr:
		return i.importedFunction(f)
	}
	return artifact.Reference{}, false
}

// importedFunction resolves pkg.Name to a function of an imported package, when pkg is not a
// variable that shadows the package.
func (i imported) importedFunction(selector *ast.SelectorExpr) (artifact.Reference, bool) {
	pkg, isName := selector.X.(*ast.Ident)
	if !isName || !i.imports(pkg.Name) {
		return artifact.Reference{}, false
	}
	return artifact.Result(artifact.Qualifier(pkg.Name), selector.Sel.Name), true
}

// conversion recognizes T(x): a call of one argument to a name that may be a type. Only the
// Project can tell it from a call to a function named T.
func (i imported) conversion(expr ast.Expr) conversion {
	call, isCall := unsliced(expr).(*ast.CallExpr)
	if !isCall || len(call.Args) != 1 || call.Ellipsis.IsValid() {
		return conversion{}
	}
	target, named := i.function(call.Fun)
	if !named {
		return conversion{}
	}
	return conversion{value: call.Args[0], target: artifact.Named(target.Qualifier, target.Name)}
}

// tool resolves what a call names to a function of a toolkit; to the empty toolkit otherwise.
func (i imported) tool(fun ast.Expr) (toolkit, string) {
	selector, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return toolkit{}, ""
	}
	pkg, ok := selector.X.(*ast.Ident)
	if !ok || !i.imports(pkg.Name) {
		return toolkit{}, ""
	}
	return i.toolkits[pkg.Name], selector.Sel.Name
}

// behind looks through the wrappers of a toolkit: sort.Reverse(sort.IntSlice(f)) => f.
func (i imported) behind(arg ast.Expr) ast.Expr {
	call, ok := arg.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return arg
	}
	if kit, function := i.tool(call.Fun); !kit.wraps(function) {
		return arg
	}
	return i.behind(call.Args[0])
}

// conversion is T(x), a call that may convert x to a type T of the Project; the zero conversion
// when the expression is no such call.
type conversion struct {
	value  ast.Expr
	target artifact.Reference
}

// access resolves T(x) to x converted to T, when x may hold a collection: a field, a package
// variable or an element.
func (c conversion) access(names *lexicon) (artifact.Access, bool) {
	if c.value == nil {
		return artifact.Access{}, false
	}
	stood, known := names.access(unsliced(c.value))
	return stood.Converted(c.target), known && stood.IsSubject()
}

// parameter resolves T(p) to the parameter or the receiver p, converted to T.
func (c conversion) parameter(names *horizon) (seat, artifact.Reference, bool) {
	if c.value == nil {
		return unseated, artifact.Reference{}, false
	}
	held := names.seatOf(c.value)
	return held, c.target, held.taken()
}

// binding is what a name stands for after it receives T(x): x itself, converted to T, when x is
// a field, a package variable, an element or a parameter. The name is an alias of x until it is
// assigned something else.
func (c conversion) binding(names *lexicon) (binding, bool) {
	if converted, isConversion := c.access(names); isConversion {
		return standingFor(converted), true
	}
	held, target, isParameter := c.parameter(names.horizon)
	if !isParameter {
		return binding{}, false
	}
	converted := standingFor(artifact.Access{Root: artifact.Result(target.Qualifier, target.Name)})
	converted.seat, converted.via = held, target
	return converted, true
}

// invocation resolves a call to what it returns: the result of a method of a known value
// (repo.Cart()), of a function of this package (load()) or of an imported one (shop.Load()), of
// a generic function (Map[Order](xs)) or of a variable that holds a function.
type invocation struct {
	names *lexicon
}

// returned resolves a call to what it returns. The types of the arguments go with the call of a
// function, so that the Project can infer its type parameters.
func (i invocation) returned(call *ast.CallExpr) (artifact.Access, bool) {
	called, known := i.calledThrough(call.Fun)
	return called.Passing(arguments(call.Args).types(i.names)...), known
}

// calledThrough resolves what calling an expression gives. Anything that is neither a name, a
// selector nor a generic function written with its type arguments is a value of a function type
// (loaders["db"](), makeLoader(r)()), which gives what its type returns.
func (i invocation) calledThrough(fun ast.Expr) (artifact.Access, bool) {
	switch f := fun.(type) {
	case *ast.Ident:
		return i.returnedByFunction(f)
	case *ast.SelectorExpr:
		return i.returnedByMember(f)
	case *ast.IndexExpr:
		return i.indexedCall(f)
	case *ast.IndexListExpr:
		return i.instantiating(f.X, f.Indices...)
	}
	return i.invoked(fun)
}

// indexedCall resolves a call of x[i]: a generic function written with its type argument
// (First[Cart](xs)) or an element of a collection of functions (loaders["db"]()).
func (i invocation) indexedCall(index *ast.IndexExpr) (artifact.Access, bool) {
	if generic, isGeneric := i.instantiating(index.X, index.Index); isGeneric {
		return generic, true
	}
	return i.invoked(index)
}

// invoked resolves the call of a value of a function type to what the type returns.
func (i invocation) invoked(fun ast.Expr) (artifact.Access, bool) {
	value, known := i.names.access(fun)
	return value.Invoking(), known && value.IsTraceable()
}

// instantiating resolves a call to a generic function written with its type arguments
// (Map[Order](xs)). An index on a variable (handlers[kind](x)), or by a value that cannot be a
// type (loaders["db"]()), is not such a call.
func (i invocation) instantiating(generic ast.Expr, arguments ...ast.Expr) (artifact.Access, bool) {
	function, named := i.names.function(generic)
	if !named || slices.ContainsFunc(arguments, isValue) {
		return artifact.Access{}, false
	}
	written := make([]artifact.Reference, 0, len(arguments))
	for _, argument := range arguments {
		written = append(written, referenceOf(argument))
	}
	function.Arguments = artifact.ArgumentsOf(written...)
	return artifact.Access{Root: function}, true
}

func (i invocation) returnedByFunction(fun *ast.Ident) (artifact.Access, bool) {
	if i.names.declares(fun.Name) {
		return i.returnedByVariable(fun.Name)
	}
	function, named := i.names.function(fun)
	return artifact.Access{Root: function}, named
}

// returnedByVariable resolves a call through a variable that holds a function: what the function
// or the method it was given returns (load := repo.Load), the result of the function a
// package-level variable holds, or a value of the type its function type returns, written where
// the variable is declared (load func() *Cart) or where its value comes from (load := loaders["db"]).
func (i invocation) returnedByVariable(name string) (artifact.Access, bool) {
	held := i.names.held(name)
	if held.returns.IsTraceable() {
		return held.returns, true
	}
	return held.access.Invoking(), held.known && held.access.IsTraceable()
}

func (i invocation) returnedByMember(fun *ast.SelectorExpr) (artifact.Access, bool) {
	if receiver, known := i.names.access(fun.X); known {
		return receiver.Calling(fun.Sel.Name), true
	}
	pkg, isName := fun.X.(*ast.Ident)
	if !isName || i.names.declares(pkg.Name) {
		return artifact.Access{}, false
	}
	return artifact.Access{Root: artifact.Result(artifact.Qualifier(pkg.Name), fun.Sel.Name)}, true
}

// isValue reports whether an expression written in brackets cannot be a type: a literal, a call or
// an operation is a value, which the brackets index.
func isValue(index ast.Expr) bool {
	switch index.(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.StarExpr, *ast.ParenExpr, *ast.IndexExpr, *ast.IndexListExpr,
		*ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.StructType, *ast.InterfaceType:
		return false
	}
	return true
}

// arguments are the arguments written in a call.
type arguments []ast.Expr

// types lists the types of the arguments, as far as the function knows them: a variable whose
// type is written in it, or a value built with its type. Anything else has no type the Project
// could infer from.
func (a arguments) types(names *lexicon) []artifact.Reference {
	types := make([]artifact.Reference, 0, len(a))
	for _, argument := range a {
		types = append(types, a.typeOf(argument, names))
	}
	return types
}

func (a arguments) typeOf(argument ast.Expr, names *lexicon) artifact.Reference {
	if built, known := constructedType(argument); known {
		return built
	}
	stood, known := names.access(argument)
	if !known || len(stood.Path) > 0 {
		return artifact.Reference{}
	}
	return stood.Root
}

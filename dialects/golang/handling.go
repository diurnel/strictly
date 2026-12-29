package golang

import (
	"go/ast"
	"go/token"
	"maps"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// mutatingBuiltins are the builtins that change the collection given as their first argument.
var mutatingBuiltins = map[string]bool{"append": true, "delete": true, "clear": true, "copy": true}

// builtins are the predeclared functions of Go. A call to one of them is never a call to a
// function of the Project, so its result is never traced.
var builtins = map[string]bool{
	"append": true, "cap": true, "clear": true, "close": true, "complex": true, "copy": true,
	"delete": true, "imag": true, "len": true, "make": true, "max": true, "min": true, "new": true,
	"panic": true, "print": true, "println": true, "real": true, "recover": true,
}

// predeclared are the predeclared values of Go, which no package declares.
var predeclared = map[string]bool{"nil": true, "true": true, "false": true, "iota": true, "_": true}

// binding is what a name stands for: a value of known type, a field reached from one,
// or nothing that can be traced.
type binding struct {
	access  artifact.Access
	known   bool
	seat    seat               // The parameter or the receiver of the function the name stands for; none otherwise
	via     artifact.Reference // The type that parameter was converted to (sorted := byPrice(items)); zero otherwise
	returns artifact.Access    // What calling the name gives, when it holds a function; zero otherwise
}

// seat is the parameter of the function being walked that a name stands for: none, the
// receiver, or a parameter by its 1-based position.
type seat int

const (
	unseated     seat = 0
	receiverSeat seat = -1
)

// parameterSeat is the seat of the parameter at a 0-based position.
func parameterSeat(position int) seat {
	return seat(position + 1)
}

// taken reports whether the name stands for a parameter or the receiver.
func (s seat) taken() bool {
	return s != unseated
}

// position is the position the Project gives the parameter: from 0, without the receiver,
// which has a position of its own.
func (s seat) position() int {
	if s == receiverSeat {
		return artifact.ReceiverPosition
	}
	return int(s) - 1
}

// calling is what a name that holds a function stands for: nothing by itself, and a value of
// the type the function returns when it is called.
func calling(signature *ast.FuncType) binding {
	return binding{returns: artifact.Access{Root: firstResult(signature)}}
}

// declaredAs is what a variable declared with a type stands for. A function type that is not an
// iterator gives, when the variable is called, the first value it returns.
func declaredAs(declared ast.Expr) binding {
	signature, isFunction := declared.(*ast.FuncType)
	ref := referenceOf(declared)
	if isFunction && ref.Shape == artifact.ShapeFunction {
		return calling(signature)
	}
	return typed(ref)
}

func standingFor(access artifact.Access) binding {
	return binding{access: access, known: true}
}

// frame holds the names declared in one lexical scope.
type frame map[string]binding

func (f frame) clone() frame {
	return maps.Clone(f)
}

// scopes is the stack of lexical scopes open at a point of a function, innermost last.
// A name declared in an inner scope shadows the outer one only until that scope closes.
type scopes []frame

// opened returns the stack with a new innermost scope.
func (s scopes) opened() scopes {
	return append(s, frame{})
}

// closed returns the stack without its innermost scope.
func (s scopes) closed() scopes {
	return s[:len(s)-1]
}

// frameOf finds the innermost scope that declares a name.
func (s scopes) frameOf(name string) (frame, bool) {
	if len(s) == 0 {
		return nil, false
	}
	innermost := s[len(s)-1]
	if _, declared := innermost[name]; declared {
		return innermost, true
	}
	return s[:len(s)-1].frameOf(name)
}

// held returns what a name stands for; the zero binding when nothing declares it.
func (s scopes) held(name string) binding {
	declaring, _ := s.frameOf(name)
	return declaring[name]
}

// declare introduces a name in the innermost scope (parameters, var and :=).
func (s scopes) declare(name string, held binding) {
	if name == "" || name == "_" {
		return
	}
	s[len(s)-1][name] = held
}

// assign changes what an existing name stands for, in the scope that declares it.
func (s scopes) assign(name string, held binding) {
	declaring, declared := s.frameOf(name)
	if !declared {
		s.declare(name, held)
		return
	}
	declaring[name] = held
}

// set declares or assigns, as the statement that gives the name its value does.
func (s scopes) set(name string, held binding, declares bool) {
	if declares {
		s.declare(name, held)
		return
	}
	s.assign(name, held)
}

// nesting remembers, for each node being walked, whether it opened a lexical scope.
type nesting []bool

func (n *nesting) push(opened bool) {
	*n = append(*n, opened)
}

func (n *nesting) pop() bool {
	last := len(*n) - 1
	opened := (*n)[last]
	*n = (*n)[:last]
	return opened
}

// absorbed collects what one function does to its own parameters.
type absorbed []artifact.Intake

func (a *absorbed) record(intake artifact.Intake) {
	*a = append(*a, intake)
}

// passed collects the parameters one function passes on to other functions.
type passed []artifact.Forward

func (p *passed) record(forward artifact.Forward) {
	*p = append(*p, forward)
}

// declared collects the package-level variables of a file.
type declared []artifact.VariableSpec

func (d *declared) record(variable artifact.VariableSpec) {
	*d = append(*d, variable)
}

// delivered collects the fields one function hands over to other functions.
type delivered []artifact.Handover

func (d *delivered) record(handover artifact.Handover) {
	*d = append(*d, handover)
}

// testimony collects the Handlings observed in one function.
type testimony []artifact.Handling

func (t *testimony) record(handling artifact.Handling) {
	*t = append(*t, handling)
}

// scope is what every function of a file starts out knowing: the package-level variables,
// the imported packages and, among them, the toolkits.
type scope struct {
	globals   frame
	packages  map[string]bool
	toolkits  toolkits
	variables artifact.Variables
}

func surveyScope(at locator, file *ast.File, packages map[string]bool) scope {
	kits := toolkits{}
	for _, imported := range extractImports(file) {
		kits.admit(imported)
	}
	globals := frame{}
	variables := &declared{}
	names := newLexicon(scopes{globals}, packages, kits, nil)
	survey := newWitness(at, names, &transcript{}, variables)
	for _, decl := range file.Decls {
		survey.admitDeclaration(decl)
	}
	return scope{
		globals:   globals,
		packages:  packages,
		toolkits:  kits,
		variables: artifact.Variables(*variables),
	}
}

// observed is what a function does with collections (to fields, to its own parameters, by
// handing fields over to other functions and by returning them as they are) and the types the
// variables its chains start at were given.
type observed struct {
	traffic artifact.Traffic
	origins origins
}

// observe reports every collection-style operation of a function.
func (s scope) observe(at locator, function *ast.FuncDecl) observed {
	if function.Body == nil {
		return observed{}
	}
	return s.witnessing(at, function, function.Body)
}

// witnessing reports every collection-style operation written under the nodes. The function
// that declares them gives its receiver, parameters and results; the initializer of a
// package-level variable has none.
func (s scope) witnessing(at locator, function *ast.FuncDecl, nodes ...ast.Node) observed {
	seen := origins{}
	names := newLexicon(scopes{s.globals.clone(), frame{}}, s.packages, s.toolkits, seen)
	record := &transcript{}
	w := newWitness(at, names, record, nil)
	names.admitSignature(function)
	for _, node := range nodes {
		ast.Inspect(node, w.visit)
	}
	return observed{traffic: record.traffic(), origins: seen}
}

// locator tells where a position of the file being read lies.
type locator struct {
	fset *token.FileSet
	path string
}

func (l locator) at(pos token.Pos) artifact.Location {
	if l.fset == nil {
		return artifact.Location{}
	}
	position := l.fset.Position(pos)
	return artifact.Location{Path: l.path, Line: position.Line, Column: position.Column}
}

// span tells where a node starts and where it ends.
func (l locator) span(node ast.Node) (start, end token.Position) {
	return l.fset.Position(node.Pos()), l.fset.Position(node.End())
}

// transcript is the Traffic observed in one function, as it is recorded.
type transcript struct {
	handlings testimony
	intakes   absorbed
	handovers delivered
	forwards  passed
	yields    artifact.Access
}

func (t *transcript) note(handling artifact.Handling) {
	t.handlings.record(handling)
}

func (t *transcript) absorb(intake artifact.Intake) {
	t.intakes.record(intake)
}

func (t *transcript) deliver(handover artifact.Handover) {
	t.handovers.record(handover)
}

func (t *transcript) forward(forward artifact.Forward) {
	t.forwards.record(forward)
}

// yield records the field or package variable a function returns as it is. The first such
// return is the one remembered; anything else returned yields nothing.
func (t *transcript) yield(returned artifact.Access) {
	if t.yields.IsSubject() || !returned.IsSubject() {
		return
	}
	t.yields = returned
}

func (t *transcript) traffic() artifact.Traffic {
	return artifact.Traffic{
		Handlings: artifact.Handlings(t.handlings),
		Handovers: artifact.Handovers(t.handovers),
		Intakes:   artifact.Intakes(t.intakes),
		Forwards:  artifact.Forwards(t.forwards),
		Yields:    t.yields,
	}
}

// opensScope reports whether names declared under a node stop existing when the node ends.
func opensScope(node ast.Node) bool {
	switch node.(type) {
	case *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
		*ast.TypeSwitchStmt, *ast.SelectStmt, *ast.CaseClause, *ast.CommClause, *ast.FuncLit:
		return true
	}
	return false
}

// typed is what a variable of a declared type stands for: nothing, unless the type can be traced.
func typed(ref artifact.Reference) binding {
	if !ref.IsTraceable() {
		return binding{}
	}
	return standingFor(artifact.Access{Root: ref})
}

// typeOf is the type a binding gives a variable: known only when the variable stands for a whole
// value, not for a field reached from one.
func typeOf(held binding) artifact.Reference {
	if !held.known || len(held.access.Path) > 0 {
		return artifact.Reference{Shape: artifact.ShapeOpaque}
	}
	return held.access.Root
}

// writtenType is the type the i-th name of a var declaration is given in writing: by the
// declaration (var hooks []func()) or by the value it is built with (make([]func(), n)).
func writtenType(spec *ast.ValueSpec, index int) artifact.Reference {
	if spec.Type != nil {
		return referenceOf(spec.Type)
	}
	if len(spec.Values) != len(spec.Names) {
		return artifact.Reference{}
	}
	return builtType(spec.Values[index])
}

// --- Syntax shapes ---

// unsliced strips parentheses and slicing: (f[a:b])[c:] => f.
func unsliced(expr ast.Expr) ast.Expr {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return unsliced(e.X)
	case *ast.SliceExpr:
		return unsliced(e.X)
	}
	return expr
}

// unwrapped strips what does not change which variable an expression names:
// parentheses, slicing, dereference and address-of.
func unwrapped(expr ast.Expr) ast.Expr {
	bare := unsliced(expr)
	if pointed, ok := bare.(*ast.StarExpr); ok {
		return unwrapped(pointed.X)
	}
	if taken, ok := bare.(*ast.UnaryExpr); ok && taken.Op == token.AND {
		return unwrapped(taken.X)
	}
	return bare
}

// unindexed strips element access: f[i][j] => f.
func unindexed(expr ast.Expr) ast.Expr {
	index, ok := expr.(*ast.IndexExpr)
	if !ok {
		return expr
	}
	return unindexed(index.X)
}

func callsBuiltin(call *ast.CallExpr, name string) bool {
	fun, ok := call.Fun.(*ast.Ident)
	return ok && fun.Name == name
}

// constructedType recognizes T{...}, &T{...}, new(T) and make(T, ...).
func constructedType(value ast.Expr) (artifact.Reference, bool) {
	ref := builtType(value)
	return ref, ref.IsTraceable()
}

// builtType is the type of a value built with it (T{}, &T{}, new(T), make(T, n)), whether or not
// it leads to a declared type; zero for any other value.
func builtType(value ast.Expr) artifact.Reference {
	if unary, ok := value.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		value = unary.X
	}
	switch v := value.(type) {
	case *ast.CompositeLit:
		return literalType(v)
	case *ast.CallExpr:
		return allocatedType(v)
	}
	return artifact.Reference{}
}

func literalType(lit *ast.CompositeLit) artifact.Reference {
	if lit.Type == nil {
		return artifact.Reference{}
	}
	return referenceOf(lit.Type)
}

func allocatedType(call *ast.CallExpr) artifact.Reference {
	if len(call.Args) == 0 || (!callsBuiltin(call, "new") && !callsBuiltin(call, "make")) {
		return artifact.Reference{}
	}
	return referenceOf(call.Args[0])
}

// derivesFrom recognizes x = append(x, ...) and x = x[a:b], which keep x standing for the same field.
func derivesFrom(name string, value ast.Expr) bool {
	if call, ok := value.(*ast.CallExpr); ok && callsBuiltin(call, "append") && len(call.Args) > 0 {
		value = call.Args[0]
	}
	ident, ok := unsliced(value).(*ast.Ident)
	return ok && ident.Name == name
}

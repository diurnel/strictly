package golang

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Inspect translates a Go source file into a language-agnostic artifact.Artifact.
func Inspect(path string, source []byte) (*artifact.Artifact, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, source, 0)
	if err != nil {
		return nil, err
	}

	importedPkgs := extractPackageNames(file)
	scope := surveyScope(fset, path, file, importedPkgs)
	lines := codeLinesOf(source)

	var types artifact.Types
	var behaviors artifact.Behaviors
	for _, decl := range file.Decls {
		types = append(types, typesDeclaredBy(fset, path, decl, lines)...)
		behaviors = append(behaviors, behaviorsDeclaredBy(fset, path, decl, importedPkgs, scope, lines)...)
	}

	return &artifact.Artifact{
		Path:        path,
		PackageName: file.Name.Name,
		Role: artifact.Role{
			Generated: isGenerated(source[:fset.Position(file.Package).Offset]),
			Test:      IsTest(filepath.Base(path)),
		},
		Contents: artifact.Contents{
			Imports:   extractImports(file),
			Types:     types,
			Variables: scope.variables,
			Behaviors: behaviors,
		},
	}, nil
}

// generatedMarker is the line the Go tools agree on to mark a file as written by a program
// (https://go.dev/s/generatedcode).
var generatedMarker = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.\r?$`)

// isGenerated reports whether the text before the package clause carries the marker.
func isGenerated(preamble []byte) bool {
	return generatedMarker.Match(preamble)
}

// typesDeclaredBy returns the types of a type declaration, and nothing for any other declaration.
func typesDeclaredBy(fset *token.FileSet, path string, decl ast.Decl, lines codeLines) artifact.Types {
	gen, ok := decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.TYPE {
		return nil
	}
	return extractTypes(fset, path, gen, lines)
}

// behaviorsDeclaredBy returns the behavior of a function declaration and the behaviors written
// in the initializers of package-level variables, and nothing for any other declaration.
func behaviorsDeclaredBy(
	fset *token.FileSet,
	path string,
	decl ast.Decl,
	importedPkgs map[string]bool,
	scope scope,
	lines codeLines,
) artifact.Behaviors {
	if gen, ok := decl.(*ast.GenDecl); ok {
		return initializing{fset: fset, path: path, packages: importedPkgs, scope: scope, lines: lines}.behaviorsOf(gen)
	}
	fn, ok := decl.(*ast.FuncDecl)
	if !ok {
		return nil
	}
	seen := scope.observe(fset, path, fn)
	var chains artifact.Chains
	if fn.Body != nil {
		chains = chainsIn(fset, path, fn.Body, importedPkgs, seen.origins)
	}
	return artifact.Behaviors{extractBehavior(fset, path, fn, lines, chains, seen.traffic)}
}

// initializing reads the code written where package-level variables are initialized: the
// function literals and the chains of `var handle = func() { ... }` or of a table of handlers.
// That code runs like any function body, so it is a Behavior named after the variable.
type initializing struct {
	fset     *token.FileSet
	path     string
	packages map[string]bool
	scope    scope
	lines    codeLines
}

// behaviorsOf returns one Behavior for each variable of the declaration whose initializer does something.
func (i initializing) behaviorsOf(gen *ast.GenDecl) artifact.Behaviors {
	if gen.Tok != token.VAR {
		return nil
	}
	var behaviors artifact.Behaviors
	for _, spec := range gen.Specs {
		behaviors = append(behaviors, i.behaviorOf(spec.(*ast.ValueSpec))...)
	}
	return behaviors
}

// behaviorOf returns the Behavior of one initializer, or nothing when it holds no control block,
// no chain and no handling of a collection.
func (i initializing) behaviorOf(spec *ast.ValueSpec) artifact.Behaviors {
	if len(spec.Values) == 0 {
		return nil
	}
	if held, isFunction := functionHeldBy(spec); isFunction {
		return behaviorsDeclaredBy(i.fset, i.path, held, i.packages, i.scope, i.lines)
	}
	written := make([]ast.Node, 0, len(spec.Values))
	for _, value := range spec.Values {
		written = append(written, value)
	}
	seen := i.scope.witnessing(i.fset, i.path, nil, written...)
	var chains artifact.Chains
	for _, value := range written {
		chains = append(chains, chainsIn(i.fset, i.path, value, i.packages, seen.origins)...)
	}
	start, end := i.fset.Position(spec.Pos()), i.fset.Position(spec.End())
	behavior := artifact.Behavior{
		Name: spec.Names[0].Name,
		At:   artifact.Location{Path: i.path, Line: start.Line, Column: start.Column},
		Body: artifact.Body{
			Lines:  i.lines.within(start, end),
			Blocks: blocksIn(i.fset, i.path, written...),
			Chains: chains,
		},
		Traffic: artifact.Traffic{Handlings: seen.traffic.Handlings, Handovers: seen.traffic.Handovers},
	}
	if behavior.IsIdle() {
		return nil
	}
	return artifact.Behaviors{behavior}
}

// functionHeldBy reads `var name = func(...) { ... }` as the function it declares in all but
// syntax: the same name, parameters, results and body.
func functionHeldBy(spec *ast.ValueSpec) (*ast.FuncDecl, bool) {
	if len(spec.Names) != 1 || len(spec.Values) != 1 {
		return nil, false
	}
	literal, isFunction := spec.Values[0].(*ast.FuncLit)
	if !isFunction {
		return nil, false
	}
	return &ast.FuncDecl{Name: spec.Names[0], Type: literal.Type, Body: literal.Body}, true
}

func extractImports(file *ast.File) artifact.Imports {
	imports := make(artifact.Imports, 0, len(file.Imports))
	for _, imp := range file.Imports {
		imports = append(imports, importOf(imp))
	}
	return imports
}

func importOf(imp *ast.ImportSpec) artifact.Import {
	declared := artifact.Import{Path: strings.Trim(imp.Path.Value, "`\"")}
	if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
		declared.Alias = imp.Name.Name
	}
	return declared
}

func extractPackageNames(file *ast.File) map[string]bool {
	pkgs := make(map[string]bool, len(file.Imports))
	for _, imp := range file.Imports {
		pkgs[localPackageName(imp)] = true
	}
	return pkgs
}

// localPackageName is the name an import is cited by: its alias, or the last element of its path.
func localPackageName(imp *ast.ImportSpec) string {
	if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
		return imp.Name.Name
	}
	return filepath.Base(strings.Trim(imp.Path.Value, `"`))
}

func extractTypes(fset *token.FileSet, path string, gen *ast.GenDecl, lines codeLines) artifact.Types {
	specs := make(artifact.Types, 0, len(gen.Specs))
	for _, spec := range gen.Specs {
		specs = append(specs, extractType(fset, path, spec.(*ast.TypeSpec), lines))
	}
	return specs
}

func extractType(fset *token.FileSet, path string, spec *ast.TypeSpec, lines codeLines) artifact.TypeSpec {
	start := fset.Position(spec.Pos())
	end := fset.Position(spec.End())
	return artifact.TypeSpec{
		Name:       spec.Name.Name,
		IsExported: spec.Name.IsExported(),
		Definition: artifact.Definition{
			Underlying: referenceOf(spec.Type),
			IsAlias:    spec.Assign != token.NoPos,
			Parameters: namesOf(spec.TypeParams),
			Fields:     extractFields(fset, path, spec.Type),
			Methods:    extractMethods(spec.Type),
		},
		LineCount: lines.within(start, end),
		At:        artifact.Location{Path: path, Line: start.Line, Column: start.Column},
	}
}

// extractMethods lists the methods an interface declares, each with what it returns.
func extractMethods(expr ast.Expr) artifact.Methods {
	declared, ok := expr.(*ast.InterfaceType)
	if !ok || declared.Methods == nil {
		return nil
	}
	var methods artifact.Methods
	for _, member := range declared.Methods.List {
		methods = append(methods, methodsDeclaredBy(member)...)
	}
	return methods
}

// methodsDeclaredBy returns the methods of one interface member; an embedded interface or a
// type constraint declares none.
func methodsDeclaredBy(member *ast.Field) artifact.Methods {
	signature, ok := member.Type.(*ast.FuncType)
	if !ok {
		return nil
	}
	methods := make(artifact.Methods, 0, len(member.Names))
	for _, name := range member.Names {
		methods = append(methods, artifact.MethodSpec{Name: name.Name, Result: firstResult(signature)})
	}
	return methods
}

// firstResult is the shape of the first value a function returns; opaque when it returns nothing.
func firstResult(signature *ast.FuncType) artifact.Reference {
	if signature.Results == nil || len(signature.Results.List) == 0 {
		return artifact.Reference{}
	}
	return referenceOf(signature.Results.List[0].Type)
}

func extractFields(fset *token.FileSet, path string, expr ast.Expr) artifact.Fields {
	st, ok := expr.(*ast.StructType)
	if !ok || st.Fields == nil {
		return nil
	}
	var fields artifact.Fields
	for _, f := range st.Fields.List {
		fields = append(fields, fieldsDeclaredBy(fset, path, f)...)
	}
	return fields
}

// fieldsDeclaredBy expands one struct field declaration (a, b T) into one FieldSpec per name.
// An embedded field has no name of its own and is known by its type name.
func fieldsDeclaredBy(fset *token.FileSet, path string, field *ast.Field) []artifact.FieldSpec {
	ref := referenceOf(field.Type)
	spec := artifact.FieldSpec{Type: ref, Primitive: primitiveNamed(field.Type)}
	if len(field.Names) == 0 {
		pos := fset.Position(field.Pos())
		spec.Name = ref.Name
		spec.Kind = artifact.FieldEmbedded
		spec.At = artifact.Location{Path: path, Line: pos.Line, Column: pos.Column}
		return []artifact.FieldSpec{spec}
	}
	fields := make([]artifact.FieldSpec, 0, len(field.Names))
	for _, name := range field.Names {
		pos := fset.Position(name.Pos())
		spec.Name = name.Name
		spec.Kind = kindOfName(name)
		spec.At = artifact.Location{Path: path, Line: pos.Line, Column: pos.Column}
		fields = append(fields, spec)
	}
	return fields
}

// kindOfName tells whether a field declared with a name of its own is visible outside the package.
func kindOfName(name *ast.Ident) artifact.FieldKind {
	if name.IsExported() {
		return artifact.FieldExported
	}
	return artifact.FieldUnexported
}

// referenceOf translates a Go type expression into the structural shape the axioms reason about.
// Pointers and generic instantiations are transparent; []byte and []rune are raw text, not collections.
func referenceOf(expr ast.Expr) artifact.Reference {
	switch t := pointed(expr).(type) {
	case *ast.IndexExpr:
		return instantiated(t.X, t.Index)
	case *ast.IndexListExpr:
		return instantiated(t.X, t.Indices...)
	case *ast.ArrayType:
		return sequenceReference(t)
	case *ast.MapType:
		return artifact.CollectionOf(referenceOf(t.Value))
	case *ast.ChanType:
		return artifact.SequenceOf(referenceOf(t.Value))
	case *ast.FuncType:
		return iteratorReference(t)
	case *ast.StructType:
		return artifact.Reference{Shape: artifact.ShapeStruct}
	case *ast.Ident:
		return artifact.Named("", t.Name)
	case *ast.SelectorExpr:
		return qualifiedReference(t)
	}
	return artifact.Reference{Shape: artifact.ShapeOpaque}
}

// iteratorReference recognizes an iterator written by hand, without the names of package iter:
// func(yield func(T) bool) delivers T, and func(yield func(K, V) bool) delivers pairs of V.
// Any other function type is known by the first value it returns.
func iteratorReference(signature *ast.FuncType) artifact.Reference {
	delivered := deliveredBy(signature)
	switch len(delivered) {
	case 1:
		return artifact.SequenceOf(referenceOf(delivered[0]))
	case 2:
		return artifact.PairsOf(referenceOf(delivered[1]))
	}
	return artifact.FunctionOf(firstResult(signature))
}

// deliveredBy lists the types an iterator function hands to its yield function, one per value;
// nothing when the signature is not that of an iterator.
func deliveredBy(signature *ast.FuncType) []ast.Expr {
	if signature.Results != nil && len(signature.Results.List) > 0 {
		return nil
	}
	if signature.Params == nil || len(signature.Params.List) != 1 {
		return nil
	}
	yield, isFunction := signature.Params.List[0].Type.(*ast.FuncType)
	if !isFunction || !returnsBool(yield) || yield.Params == nil {
		return nil
	}
	var delivered []ast.Expr
	for _, parameter := range yield.Params.List {
		delivered = append(delivered, slices.Repeat([]ast.Expr{parameter.Type}, max(len(parameter.Names), 1))...)
	}
	return delivered
}

// returnsBool reports whether a function type returns exactly one bool.
func returnsBool(signature *ast.FuncType) bool {
	if signature.Results == nil || len(signature.Results.List) != 1 {
		return false
	}
	result, isName := signature.Results.List[0].Type.(*ast.Ident)
	return isName && result.Name == "bool"
}

// pointed strips the parentheses and the pointers written around a type: (T), *T and **T are T.
func pointed(expr ast.Expr) ast.Expr {
	switch t := expr.(type) {
	case *ast.ParenExpr:
		return pointed(t.X)
	case *ast.StarExpr:
		return pointed(t.X)
	}
	return expr
}

// instantiated translates a generic instantiation. The iterators of the standard library are
// known by what they deliver (iter.Seq[T], iter.Seq2[K, V]); any other generic type is known by
// its own name, and its type arguments are dropped.
func instantiated(generic ast.Expr, arguments ...ast.Expr) artifact.Reference {
	if isIterator(generic, "Seq") && len(arguments) == 1 {
		return artifact.SequenceOf(referenceOf(arguments[0]))
	}
	if isIterator(generic, "Seq2") && len(arguments) == 2 {
		return artifact.PairsOf(referenceOf(arguments[1]))
	}
	named := referenceOf(generic)
	written := make([]artifact.Reference, 0, len(arguments))
	for _, argument := range arguments {
		written = append(written, referenceOf(argument))
	}
	named.Arguments = artifact.ArgumentsOf(written...)
	return named
}

func isIterator(generic ast.Expr, name string) bool {
	qualified, ok := generic.(*ast.SelectorExpr)
	if !ok || qualified.Sel.Name != name {
		return false
	}
	pkg, ok := qualified.X.(*ast.Ident)
	return ok && pkg.Name == "iter"
}

func sequenceReference(array *ast.ArrayType) artifact.Reference {
	if elem, ok := array.Elt.(*ast.Ident); ok && (elem.Name == "byte" || elem.Name == "rune") {
		return artifact.Reference{Shape: artifact.ShapeOpaque}
	}
	return artifact.CollectionOf(referenceOf(array.Elt))
}

func qualifiedReference(selector *ast.SelectorExpr) artifact.Reference {
	pkg, ok := selector.X.(*ast.Ident)
	if !ok {
		return artifact.Reference{Shape: artifact.ShapeOpaque}
	}
	return artifact.Named(pkg.Name, selector.Sel.Name)
}

// primitiveNamed names the predeclared primitive a type expression writes directly, also behind
// pointers (*int => int). A slice, a map, a named type or a variadic parameter writes none.
func primitiveNamed(declared ast.Expr) string {
	name, isName := pointed(declared).(*ast.Ident)
	if !isName || !isGoPrimitive(name.Name) {
		return ""
	}
	return name.Name
}

// inputsOf lists the parameters a function declares; an unnamed parameter keeps an empty name.
func inputsOf(fset *token.FileSet, path string, list *ast.FieldList) artifact.Inputs {
	if list == nil {
		return nil
	}
	var inputs artifact.Inputs
	for _, declared := range list.List {
		inputs = append(inputs, inputsDeclaredBy(fset, path, declared)...)
	}
	return inputs
}

// inputsDeclaredBy expands one parameter declaration (a, b T) into one Input per name.
func inputsDeclaredBy(fset *token.FileSet, path string, declared *ast.Field) artifact.Inputs {
	primitive := primitiveNamed(declared.Type)
	declaredType := referenceOf(declared.Type)
	if len(declared.Names) == 0 {
		at := fset.Position(declared.Pos())
		return artifact.Inputs{{Type: declaredType, Primitive: primitive, At: artifact.Location{Path: path, Line: at.Line, Column: at.Column}}}
	}
	inputs := make(artifact.Inputs, 0, len(declared.Names))
	for _, name := range declared.Names {
		at := fset.Position(name.Pos())
		inputs = append(inputs, artifact.Input{
			Name:      name.Name,
			Type:      declaredType,
			Primitive: primitive,
			At:        artifact.Location{Path: path, Line: at.Line, Column: at.Column},
		})
	}
	return inputs
}

func isGoPrimitive(name string) bool {
	switch name {
	case "string", "bool", "byte", "rune",
		"int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "uintptr",
		"float32", "float64", "complex64", "complex128":
		return true
	default:
		return false
	}
}

// extractBehavior builds the Behavior of a function declaration from its signature, its body
// and the chains and collection traffic already read from that body.
func extractBehavior(
	fset *token.FileSet,
	path string,
	function *ast.FuncDecl,
	lines codeLines,
	chains artifact.Chains,
	traffic artifact.Traffic,
) artifact.Behavior {
	start, end := fset.Position(function.Pos()), fset.Position(function.End())
	body := artifact.Body{Lines: lines.within(start, end), Chains: chains, Accessor: accessorOf(function)}
	if function.Body != nil {
		body.Blocks = blocksIn(fset, path, function.Body)
	}
	return artifact.Behavior{
		Name:      function.Name.Name,
		At:        artifact.Location{Path: path, Line: start.Line, Column: start.Column},
		Signature: signatureOf(fset, path, function),
		Body:      body,
		Traffic:   traffic,
	}
}

// signatureOf reads who receives a function, whether it is exported, what it takes and the
// shape of the first value it returns.
func signatureOf(fset *token.FileSet, path string, function *ast.FuncDecl) artifact.Signature {
	signature := artifact.Signature{
		IsExported: function.Name.IsExported(),
		Parameters: namesOf(function.Type.TypeParams),
		Inputs:     inputsOf(fset, path, function.Type.Params),
		Result:     firstResult(function.Type),
	}
	if function.Recv != nil && len(function.Recv.List) > 0 {
		signature.Receiver = receiverOf(function.Recv.List[0])
	}
	return signature
}

// namesOf lists the names declared by a list of type parameters ([K comparable, V any] => K, V).
func namesOf(list *ast.FieldList) artifact.Parameters {
	if list == nil {
		return nil
	}
	var names artifact.Parameters
	for _, declared := range list.List {
		names = append(names, identifiers(declared.Names)...)
	}
	return names
}

func identifiers(written []*ast.Ident) []string {
	names := make([]string, 0, len(written))
	for _, name := range written {
		names = append(names, name.Name)
	}
	return names
}

// receiverParameters lists the type parameters as a method names them on its receiver:
// func (s *Stack[E]) names the parameter of Stack as E, whatever the type declaration calls it.
func receiverParameters(receiver ast.Expr) artifact.Parameters {
	var written []ast.Expr
	switch generic := pointed(receiver).(type) {
	case *ast.IndexExpr:
		written = []ast.Expr{generic.Index}
	case *ast.IndexListExpr:
		written = generic.Indices
	}
	names := make(artifact.Parameters, 0, len(written))
	for _, parameter := range written {
		names = append(names, unwrapTypeName(parameter))
	}
	return names
}

// receiverOf reads the receiver of a method: the name it is given, its type and the type
// parameters as the method names them.
func receiverOf(recv *ast.Field) artifact.Receiver {
	receiver := artifact.Receiver{Type: unwrapTypeName(recv.Type), Parameters: receiverParameters(recv.Type)}
	if len(recv.Names) > 0 {
		receiver.Alias = recv.Names[0].Name
	}
	return receiver
}

func unwrapTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return unwrapTypeName(t.X)
	case *ast.IndexExpr:
		return unwrapTypeName(t.X)
	case *ast.IndexListExpr:
		return unwrapTypeName(t.X)
	case *ast.Ident:
		return t.Name
	default:
		return ""
	}
}

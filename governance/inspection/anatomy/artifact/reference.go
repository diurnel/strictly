package artifact

// Shape classifies the structural shape of a type.
type Shape string

// Structural shapes a Reference can have.
const (
	ShapeStruct     Shape = "STRUCT"
	ShapeCollection Shape = "COLLECTION"
	ShapeNamed      Shape = "NAMED"
	ShapeOpaque     Shape = "OPAQUE"
	ShapeResult     Shape = "RESULT"
	ShapeSequence   Shape = "SEQUENCE" // Iterator of one value at a time (iter.Seq[T])
	ShapePairs      Shape = "PAIRS"    // Iterator of pairs (iter.Seq2[K, V])
	ShapeVariable   Shape = "VARIABLE" // Package-level variable
	ShapeFunction   Shape = "FUNCTION" // Function type written in the code (func() *Cart), by what it returns
)

// Reference describes how a field, variable or declaration points to a type.
// Pointers are transparent: *Cart and Cart produce the same Reference.
//
// The qualified name says different things depending on the shape: the declared type (NAMED),
// the type of the elements (COLLECTION, SEQUENCE, PAIRS), the type a function of that type returns
// (FUNCTION), the function whose result is the type (RESULT) or the package-level variable whose
// type is the one pointed to (VARIABLE).
type Reference struct {
	Shape     Shape
	Qualifier Qualifier // Local name of the imported package; empty when it is from the package itself
	Name      string
	Depth     Depth     // What stands between this one and the named type it holds or returns
	Arguments Arguments // Types passed to a generic type (Stack[Order]); zero when there are none
}

// Qualifier is the local name by which a file cites an imported package; empty when the name is
// declared in the file's own package.
type Qualifier string

// withinPackage reports whether the qualified name is declared in the file's own package.
func (q Qualifier) withinPackage() bool {
	return q == ""
}

// cites reports whether the file cites the imported package by this name, given the name the
// package declares.
func (q Qualifier) cites(imported Import, declared string) bool {
	return imported.localName(declared) == q
}

// Depth is what stands between a Reference and the named type it holds or returns: the collections
// below the first and, at the innermost level, a function that returns the named type.
type Depth struct {
	Collections int  // 1 in [][]Order
	Calls       bool // []func() *Order
}

// wrapped returns the depth with one more collection outside.
func (d Depth) wrapped() Depth {
	d.Collections++
	return d
}

// unwrapped returns the depth with one collection less.
func (d Depth) unwrapped() Depth {
	d.Collections--
	return d
}

// called returns the depth of something that holds or returns a function with this depth:
// only a function that returns the named type itself is remembered.
func (d Depth) called() (Depth, bool) {
	return Depth{Calls: true}, d == Depth{}
}

// Named builds the Reference of a declared type, qualified or not.
func Named(qualifier Qualifier, name string) Reference {
	return Reference{Shape: ShapeNamed, Qualifier: qualifier, Name: name}
}

// withinPackage reports whether the Reference names something declared in the file's own package.
func (r Reference) withinPackage() bool {
	return r.Qualifier.withinPackage()
}

// isInstance reports whether the Reference carries passed types or the types of the values given to a call.
func (r Reference) isInstance() bool {
	return !r.Arguments.isZero()
}

// IsNamed reports whether the Reference points to a type declared by name.
func (r Reference) IsNamed() bool {
	return r.Shape == ShapeNamed && r.Name != ""
}

// CollectionOf builds the Reference of a collection. The type of the elements is kept only
// when it is a type declared by name ([]Order, map[string]*Order).
func CollectionOf(element Reference) Reference {
	return holding(ShapeCollection, element)
}

// SequenceOf builds the Reference of an iterator that yields one value at a time (iter.Seq[T]).
func SequenceOf(element Reference) Reference {
	return holding(ShapeSequence, element)
}

// PairsOf builds the Reference of an iterator of pairs (iter.Seq2[K, V]), by the type of the values.
func PairsOf(value Reference) Reference {
	return holding(ShapePairs, value)
}

// FunctionOf builds the Reference of a function type written in the code (func() *Cart), by the
// first value it returns.
func FunctionOf(result Reference) Reference {
	return holding(ShapeFunction, result)
}

// holding builds the Reference of something that holds elements or of a function that returns a
// value. What is held or returned is remembered only when it is a named type, a collection of a
// named type or a function that returns a named type.
func holding(shape Shape, element Reference) Reference {
	depth, kept := element.depthBelow()
	if !kept {
		return Reference{Shape: shape}
	}
	return Reference{Shape: shape, Qualifier: element.Qualifier, Name: element.Name, Depth: depth}
}

// depthBelow returns the depth of something that holds or returns this Reference; false when
// there is nothing to remember: no named type, or a function that does not return the named type
// itself.
func (r Reference) depthBelow() (Depth, bool) {
	switch {
	case r.IsNamed():
		return Depth{}, true
	case r.Name == "":
		return Depth{}, false
	case r.Shape == ShapeCollection:
		return r.Depth.wrapped(), true
	case r.Shape == ShapeFunction:
		return r.Depth.called()
	}
	return Depth{}, false
}

// Variable builds the Reference of the type of a package-level variable (e.g. registry, shop.Registry).
func Variable(qualifier Qualifier, name string) Reference {
	return Reference{Shape: ShapeVariable, Qualifier: qualifier, Name: name}
}

// Result builds the Reference of the type returned by a package function (e.g. load(), repo.Load()).
// Since the syntax of a conversion is the same (Cart(x)), the name may also be that of a type.
func Result(qualifier Qualifier, name string) Reference {
	return Reference{Shape: ShapeResult, Qualifier: qualifier, Name: name}
}

// Element returns the Reference of the elements of a collection; opaque when they have no declared type.
func (r Reference) Element() Reference {
	if r.Shape != ShapeCollection && r.Shape != ShapePairs {
		return Reference{Shape: ShapeOpaque}
	}
	return r.held()
}

// Leading returns the Reference of what an iterator gives to the first variable of a range.
// Only iter.Seq gives the element there; collections and iter.Seq2 give the index or the key.
func (r Reference) Leading() Reference {
	if r.Shape != ShapeSequence {
		return Reference{Shape: ShapeOpaque}
	}
	return r.held()
}

// Returned returns the Reference of what a function of a function type written in the code
// returns; opaque when the Reference is not that of a function type or the result has no declared
// type.
func (r Reference) Returned() Reference {
	if r.Shape != ShapeFunction {
		return Reference{Shape: ShapeOpaque}
	}
	return r.held()
}

// held returns the Reference of what is held or returned: the named type, the collection one level
// below or the function that returns the named type.
func (r Reference) held() Reference {
	switch {
	case r.Name == "":
		return Reference{Shape: ShapeOpaque}
	case r.Depth.Collections > 0:
		return Reference{Shape: ShapeCollection, Qualifier: r.Qualifier, Name: r.Name, Depth: r.Depth.unwrapped()}
	case r.Depth.Calls:
		return Reference{Shape: ShapeFunction, Qualifier: r.Qualifier, Name: r.Name}
	}
	return Named(r.Qualifier, r.Name)
}

// holdsFunctions reports whether, at the innermost level, the Reference holds functions ([]func() *Order).
func (r Reference) holdsFunctions() bool {
	return r.Depth.Calls
}

// Holds reports whether the Reference holds elements: a collection or an iterator.
func (r Reference) Holds() bool {
	return r.Shape == ShapeCollection || r.Shape == ShapeSequence || r.Shape == ShapePairs
}

// IsTraceable reports whether the Reference leads to some declared type: its own, that of the
// elements or that of the result of a function.
func (r Reference) IsTraceable() bool {
	return r.Name != ""
}

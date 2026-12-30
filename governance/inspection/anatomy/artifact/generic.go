package artifact

import "slices"

// Argument is a type passed to a generic type or function (the Order of Stack[Order]) or the
// type of an argument of a call, from which the passed type is deduced ([]Order in First(orders)).
type Argument struct {
	Shape     Shape
	Qualifier Qualifier
	Name      string
	Depth     Depth // What stands between the argument's type and the named type it holds
}

// fits reports whether the argument's type has the shape of the declared type of the parameter
// that receives it: T receives a named type, []T and map[K]V a collection of a named type, at the
// same depth.
func (a Argument) fits(declared Reference) bool {
	return a.Name != "" && a.Shape == declared.Shape && a.Depth == declared.Depth && !declared.isInstance()
}

// argumentTypes holds, by position, the first two passed types or the types of the first two
// values given to a call.
type argumentTypes [2]Argument

// placing returns the types with the one at the given position replaced, when the position fits.
func (t argumentTypes) placing(position int, argument Argument) argumentTypes {
	if position < 0 || position >= len(t) {
		return t
	}
	t[position] = argument
	return t
}

// isEmpty reports whether no type was kept.
func (t argumentTypes) isEmpty() bool {
	return t == argumentTypes{}
}

// inferredFor deduces, from the types of the values given to a call, the types passed to the type
// parameters of the function that declares those parameters and receives those values.
func (t argumentTypes) inferredFor(parameters Parameters, inputs Inputs) Arguments {
	var bound Arguments
	for position, given := range t {
		declared := inputs.typeAt(position)
		bound = bound.inferring(parameters.position(declared), declared, given)
	}
	return bound
}

// Arguments are the passed types of a Reference, by the position of the parameter. Only the first
// two are kept, and only when they are named types. When the call of a generic function does not
// write the passed types, they hold the types of the first two values given in the call, from
// which the passed types are deduced.
type Arguments struct {
	types    argumentTypes
	inferred bool // The types are those of the values given in the call, by the position of the argument
}

// ArgumentsOf keeps the passed types written in an instantiation.
func ArgumentsOf(written ...Reference) Arguments {
	var arguments Arguments
	for position, argument := range written {
		arguments = arguments.with(position, argument)
	}
	return arguments
}

// InferredFrom keeps the types of the values given to a call that does not write the passed types.
// Only a named type or a collection of a named type helps the deduction; without any, there is
// nothing to keep.
func InferredFrom(given ...Reference) Arguments {
	arguments := Arguments{inferred: true}
	for position, argument := range given {
		arguments = arguments.giving(position, argument)
	}
	if arguments.isEmpty() {
		return Arguments{}
	}
	return arguments
}

// isEmpty reports whether no type was kept, deduced or not.
func (a Arguments) isEmpty() bool {
	return a.types.isEmpty()
}

// isZero reports whether there is no passed type and no argument type kept.
func (a Arguments) isZero() bool {
	return a == Arguments{}
}

// with keeps the passed type at the given position, when it fits and is a named type.
func (a Arguments) with(position int, argument Reference) Arguments {
	if !argument.IsNamed() {
		return a
	}
	a.types = a.types.placing(position, Argument{Shape: ShapeNamed, Qualifier: argument.Qualifier, Name: argument.Name})
	return a
}

// giving keeps the type of the argument at the given position, when it fits and can deduce a parameter.
func (a Arguments) giving(position int, argument Reference) Arguments {
	if !argument.IsTraceable() || argument.isInstance() {
		return a
	}
	if !argument.IsNamed() && (argument.Shape != ShapeCollection || argument.holdsFunctions()) {
		return a
	}
	given := Argument{Shape: argument.Shape, Qualifier: argument.Qualifier, Name: argument.Name, Depth: argument.Depth}
	a.types = a.types.placing(position, given)
	return a
}

// at returns the passed type at the given position, when it was kept.
func (a Arguments) at(position int) (Argument, bool) {
	if position < 0 || position >= len(a.types) || a.types[position].Name == "" {
		return Argument{}, false
	}
	return a.types[position], true
}

// boundTo returns the types passed to the type parameters of a function: those written in the call
// or, when it does not write them, those deduced from the values given in the call. A parameter is
// deduced from the first value whose parameter is declared as T, *T, []T or map[K]V (only V) and
// whose type has that shape.
func (a Arguments) boundTo(parameters Parameters, inputs Inputs) Arguments {
	if !a.inferred {
		return a
	}
	return a.types.inferredFor(parameters, inputs)
}

// inferring keeps the type deduced for the type parameter at the given position, when the argument
// has the shape of the declared type and the parameter has not been deduced yet.
func (a Arguments) inferring(position int, declared Reference, given Argument) Arguments {
	if _, taken := a.at(position); taken || position < 0 || !given.fits(declared) {
		return a
	}
	return a.with(position, Named(given.Qualifier, given.Name))
}

// Parameters are the names of the type parameters of a declaration, in the order they were written.
type Parameters []string

// position returns the position of the parameter the Reference names: a name without a package,
// equal to that of a parameter.
func (p Parameters) position(ref Reference) int {
	if !ref.withinPackage() || ref.Name == "" {
		return -1
	}
	return slices.Index(p, ref.Name)
}

// instance is the instance of a generic type: the passed types and the Artifact where they were
// written, which is where their names resolve.
type instance struct {
	arguments Arguments
	written   *Artifact
}

// resolve replaces a type parameter with the type passed to this instance: in Stack[Order], the T of
// `items []T` and of `Pop() T` is Order. It returns the Reference and the Artifact where it
// resolves; what does not name a parameter comes back as it came.
func (i instance) resolve(parameters Parameters, ref Reference, written *Artifact) (Reference, *Artifact) {
	argument, bound := i.arguments.at(parameters.position(ref))
	if !bound {
		return ref, written
	}
	ref.Qualifier, ref.Name = argument.Qualifier, argument.Name
	return ref, i.written
}

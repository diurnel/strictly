package primitives

import (
	"slices"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// writtenParameter is a parameter type of a standard-library interface method: a primitive
// ("int", "string") or a type of another package, known by its import path and its name.
type writtenParameter struct {
	primitive string
	origin    artifact.Identity
}

// primitive returns the parameter type written with the given primitive.
func primitive(name string) writtenParameter {
	return writtenParameter{primitive: name}
}

// qualified returns the parameter type written with the named type of the given import path.
func qualified(importPath, name string) writtenParameter {
	return writtenParameter{origin: artifact.Identity{Package: importPath, Name: name}}
}

// writes reports whether a parameter is written with this type, with no pointer before it. A
// qualified type matches through the imports of the file, under whatever name it imports the
// package.
func (p writtenParameter) writes(input artifact.Input, target *artifact.Artifact) bool {
	if input.Pointers != 0 {
		return false
	}
	if p.primitive != "" {
		return input.Primitive == p.primitive
	}
	origin, found := target.Origin(input.Type)
	return found && origin == p.origin
}

// writtenParameters are the parameter types of a standard-library interface method, in order.
type writtenParameters []writtenParameter

// match reports whether a behavior declares exactly these parameter types, in this order.
// Parameter names and results are not compared.
func (p writtenParameters) match(behavior artifact.Behavior, target *artifact.Artifact) bool {
	matched, position := true, 0
	for input := range behavior.AllInputs() {
		matched = matched && p.writtenAt(position, input, target)
		position++
	}
	return matched && position == len(p)
}

// writtenAt reports whether the parameter at the given position is written with the type these
// parameters hold there.
func (p writtenParameters) writtenAt(position int, input artifact.Input, target *artifact.Artifact) bool {
	return position < len(p) && p[position].writes(input, target)
}

// imposedMethod is a method of a standard-library interface whose signature repeats a primitive:
// a type that implements the interface must declare it as it is.
type imposedMethod struct {
	name       string
	parameters writtenParameters
}

// matches reports whether a behavior has the name and the ordered parameter types of the method.
func (m imposedMethod) matches(behavior artifact.Behavior, target *artifact.Artifact) bool {
	return behavior.Name == m.name && m.parameters.match(behavior, target)
}

// imposedMethods are the standard-library interface methods the axiom accepts.
type imposedMethods []imposedMethod

// excuses reports whether a behavior is a method that matches one of the imposed methods; a
// function without a receiver implements no interface.
func (m imposedMethods) excuses(behavior artifact.Behavior, target *artifact.Artifact) bool {
	return behavior.OwnerType() != "" && slices.ContainsFunc(m, func(method imposedMethod) bool {
		return method.matches(behavior, target)
	})
}

// imposed holds the methods of the public standard-library interfaces that code outside the
// standard library can implement and whose signature repeats a primitive.
var imposed = imposedMethods{
	// sort.Interface, embedded by container/heap.Interface.
	{name: "Less", parameters: writtenParameters{primitive("int"), primitive("int")}},
	// sort.Interface, embedded by container/heap.Interface.
	{name: "Swap", parameters: writtenParameters{primitive("int"), primitive("int")}},
	// image.Image.
	{name: "At", parameters: writtenParameters{primitive("int"), primitive("int")}},
	// image.RGBA64Image.
	{name: "RGBA64At", parameters: writtenParameters{primitive("int"), primitive("int")}},
	// image.PalettedImage.
	{name: "ColorIndexAt", parameters: writtenParameters{primitive("int"), primitive("int")}},
	// image/draw.Image.
	{name: "Set", parameters: writtenParameters{primitive("int"), primitive("int"), qualified("image/color", "Color")}},
	// image/draw.RGBA64Image.
	{name: "SetRGBA64", parameters: writtenParameters{primitive("int"), primitive("int"), qualified("image/color", "RGBA64")}},
	// go/types.ImporterFrom.
	{name: "ImportFrom", parameters: writtenParameters{primitive("string"), primitive("string"), qualified("go/types", "ImportMode")}},
}

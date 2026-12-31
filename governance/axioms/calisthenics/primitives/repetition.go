package primitives

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// primitiveType is the primitive a parameter is written with, in its canonical name, and the
// pointers before it. Two parameters of one primitiveType take each other's argument without the
// compiler noticing; *int and int, or int and int64, are different types.
type primitiveType struct {
	name     string
	pointers int
}

// aliases maps the predeclared aliases to the primitive they are equivalent to in all ways.
var aliases = map[string]string{"byte": "uint8", "rune": "int32"}

// typeOf returns the primitive type a parameter is written with; false when it is written with
// no primitive: a named type, a collection, an interface or a variadic parameter.
func typeOf(input artifact.Input) (primitiveType, bool) {
	return primitiveType{name: canonical(input.Primitive), pointers: input.Pointers}, input.Primitive != ""
}

// canonical returns the name a primitive is counted by: byte counts as uint8 and rune as int32;
// every other primitive keeps its written name.
func canonical(written string) string {
	if equivalent, isAlias := aliases[written]; isAlias {
		return equivalent
	}
	return written
}

// tally counts the exposed parameters of one behavior by the primitive type they are written
// with.
type tally map[primitiveType]int

// tallied counts the exposed parameters of a behavior by their primitive type.
func tallied(behavior artifact.Behavior) tally {
	counted := tally{}
	for input := range behavior.ExposedInputs() {
		counted.add(input)
	}
	return counted
}

// add counts a parameter written with a primitive; it leaves out every other parameter.
func (t tally) add(input artifact.Input) {
	if kind, isPrimitive := typeOf(input); isPrimitive {
		t[kind]++
	}
}

// shares reports whether another counted parameter is written with the primitive type of this
// one.
func (t tally) shares(input artifact.Input) bool {
	kind, isPrimitive := typeOf(input)
	return isPrimitive && t[kind] > 1
}

// repeated returns one Breach for each exposed parameter of a behavior whose primitive type
// another exposed parameter shares, in declaration order.
func repeated(behavior artifact.Behavior) []Breach {
	counted := tallied(behavior)
	var found []Breach
	for input := range behavior.ExposedInputs() {
		found = append(found, counted.breachedBy(behavior.Name, input)...)
	}
	return found
}

// breachedBy returns the Breach of a parameter that shares its primitive type; none otherwise.
func (t tally) breachedBy(behavior string, input artifact.Input) []Breach {
	if !t.shares(input) {
		return nil
	}
	subject := fmt.Sprintf("parameter '%s' of '%s'", input.Name, behavior)
	return []Breach{{Subject: subject, Primitive: input.Primitive, At: input.At}}
}

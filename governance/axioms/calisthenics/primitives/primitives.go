// Package primitives judges the axiom calisthenics/wrap-primitives: the public interface of a
// package does not speak in raw primitives.
package primitives

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/wrap-primitives"

// Breach is a primitive exposed in the public interface: in a field or in a parameter.
type Breach struct {
	Subject   string // Where the primitive appears (e.g. field 'Order.Total')
	Primitive string
	At        artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	return fmt.Sprintf("primitive '%s' exposed by %s; wrap it in a type that names the concept", b.Primitive, b.Subject)
}

// Detect audits the exported fields of the exported structs and the parameters of the exported
// functions and methods of an Artifact.
func Detect(target *artifact.Artifact) []Breach {
	if target == nil {
		return nil
	}
	var found []Breach
	for spec := range target.AllTypes() {
		found = append(found, exposedFields(spec)...)
	}
	for behavior := range target.AllBehaviors() {
		found = append(found, exposedInputs(behavior)...)
	}
	return found
}

// exposedFields returns the exported fields of an exported type declared with a primitive.
func exposedFields(spec artifact.TypeSpec) []Breach {
	if !spec.IsExported {
		return nil
	}
	var found []Breach
	for field := range spec.AllFields() {
		found = append(found, exposedField(spec.Name, field)...)
	}
	return found
}

func exposedField(owner string, field artifact.FieldSpec) []Breach {
	if !field.Kind.IsExported() || field.Primitive == "" {
		return nil
	}
	subject := fmt.Sprintf("field '%s.%s'", owner, field.Name)
	return []Breach{{Subject: subject, Primitive: field.Primitive, At: field.At}}
}

// exposedInputs returns the parameters of an exported Behavior declared with a primitive.
func exposedInputs(behavior artifact.Behavior) []Breach {
	var found []Breach
	for input := range behavior.ExposedInputs() {
		found = append(found, exposedInput(behavior.Name, input)...)
	}
	return found
}

func exposedInput(behavior string, input artifact.Input) []Breach {
	if input.Primitive == "" {
		return nil
	}
	subject := fmt.Sprintf("parameter '%s' of '%s'", input.Name, behavior)
	return []Breach{{Subject: subject, Primitive: input.Primitive, At: input.At}}
}

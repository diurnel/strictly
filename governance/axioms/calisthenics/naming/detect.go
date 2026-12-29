package naming

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Breach is a declared name that the Glossary refuses.
type Breach struct {
	Kind   string // type, field, function or parameter
	Name   string
	Word   string
	Reason string
	At     artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	if b.Word == b.Name {
		return fmt.Sprintf("%s '%s' %s; write the word in full", b.Kind, b.Name, b.Reason)
	}
	return fmt.Sprintf("%s '%s': '%s' %s; write the word in full", b.Kind, b.Name, b.Word, b.Reason)
}

// findings accumulates the breaches of an Artifact.
type findings []Breach

// name judges a declared name. An empty or blank (`_`) name names nothing.
func (f *findings) name(glossary Glossary, kind, name string, at artifact.Location) {
	if name == "" || name == "_" {
		return
	}
	objection, refused := glossary.judge(name)
	if !refused {
		return
	}
	*f = append(*f, Breach{Kind: kind, Name: name, Word: objection.word, Reason: objection.reason, At: at})
}

// Detect audits the names an Artifact declares: types, fields, functions, methods and parameters.
// The receiver of a method and local variables are left out.
func Detect(glossary Glossary, target *artifact.Artifact) []Breach {
	if target == nil {
		return nil
	}
	var found findings
	for spec := range target.AllTypes() {
		found.typeNames(glossary, spec)
	}
	for behavior := range target.AllBehaviors() {
		found.behaviorNames(glossary, target, behavior)
	}
	return found
}

func (f *findings) typeNames(glossary Glossary, spec artifact.TypeSpec) {
	f.name(glossary, "type", spec.Name, spec.At)
	for field := range spec.AllFields() {
		f.fieldName(glossary, field)
	}
}

// fieldName judges the name of a field; an embedded field takes the name of its type, judged where
// the type is declared.
func (f *findings) fieldName(glossary Glossary, field artifact.FieldSpec) {
	if field.Kind.IsEmbedded() {
		return
	}
	f.name(glossary, "field", field.Name, field.At)
}

func (f *findings) behaviorNames(glossary Glossary, written *artifact.Artifact, behavior artifact.Behavior) {
	f.name(glossary, "function", behavior.Name, behavior.At)
	for input := range behavior.AllInputs() {
		f.parameterName(glossary, written, input)
	}
}

// parameterName judges the name of a parameter, unless it is the name Go established for
// its type.
func (f *findings) parameterName(glossary Glossary, written *artifact.Artifact, input artifact.Input) {
	if isIdiom(written, input) {
		return
	}
	f.name(glossary, "parameter", input.Name, input.At)
}

// idioms are the short names Go established for the parameter of some types of the standard
// library: read in the code of the whole community, they tell what the parameter holds.
var idioms = map[artifact.Identity]string{
	{Package: "testing", Name: "T"}:               "t",
	{Package: "testing", Name: "B"}:               "b",
	{Package: "testing", Name: "F"}:               "f",
	{Package: "testing", Name: "M"}:               "m",
	{Package: "testing", Name: "TB"}:              "tb",
	{Package: "net/http", Name: "Request"}:        "r",
	{Package: "net/http", Name: "ResponseWriter"}: "w",
	{Package: "io", Name: "Reader"}:               "r",
	{Package: "io", Name: "Writer"}:               "w",
}

// isIdiom reports whether the parameter has the name Go established for its type.
func isIdiom(written *artifact.Artifact, input artifact.Input) bool {
	origin, found := written.Origin(input.Type)
	return found && idioms[origin] == input.Name
}

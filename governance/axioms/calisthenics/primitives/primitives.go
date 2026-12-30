// Package primitives judges the axiom calisthenics/wrap-primitives: the public interface of a
// package does not speak in raw primitives that a caller can swap without the compiler noticing.
package primitives

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/wrap-primitives"

// Breach is a primitive exposed in the public interface by a parameter that shares it with
// another parameter of the same signature.
type Breach struct {
	Subject   string // Where the primitive appears (e.g. parameter 'from' of 'Transfer')
	Primitive string
	At        artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	return fmt.Sprintf("primitive '%s' exposed by %s; wrap it in a type that names the concept", b.Primitive, b.Subject)
}

// Detect audits the parameters of the exported functions and methods of an Artifact: it reports
// each parameter whose primitive another parameter of the same signature shares. A method whose
// signature a standard-library interface imposes is accepted. Fields are not judged.
func Detect(target *artifact.Artifact) []Breach {
	if target == nil {
		return nil
	}
	var found []Breach
	for behavior := range target.AllBehaviors() {
		found = append(found, judged(behavior, target)...)
	}
	return found
}

// judged returns the breaches of one behavior; none when a standard-library interface imposes its
// signature.
func judged(behavior artifact.Behavior, target *artifact.Artifact) []Breach {
	if imposed.excuses(behavior, target) {
		return nil
	}
	return repeated(behavior)
}

// Package encapsulation judges the axiom calisthenics/no-getters-setters: a type neither hands out
// nor takes in its fields through accessor methods.
package encapsulation

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/no-getters-setters"

// Breach is a method whose whole body returns or writes a field of its owner.
type Breach struct {
	Kind   artifact.AccessorKind
	Owner  string
	Method string
	Field  string
	At     artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	if b.Kind == artifact.AccessorSetter {
		return fmt.Sprintf(
			"setter '%s.%s' only stores field '%s'; replace it with a method that names the change and guards it",
			b.Owner, b.Method, b.Field,
		)
	}
	return fmt.Sprintf(
		"getter '%s.%s' only returns field '%s'; move the behavior that needs it into '%s' (tell, don't ask)",
		b.Owner, b.Method, b.Field, b.Owner,
	)
}

// Detect audits the methods of an Artifact. The Project tells which names are fields of the
// owner of each method, which may be declared in another file of the package.
func Detect(project *artifact.Project, target *artifact.Artifact) []Breach {
	if target == nil {
		return nil
	}
	if project == nil {
		project = artifact.Assemble([]*artifact.Artifact{target})
	}
	var found []Breach
	for behavior := range target.AllBehaviors() {
		found = append(found, judge(project.FieldsOwnedBy(target, behavior.OwnerType()), behavior)...)
	}
	return found
}

// judge returns the breach of a method that accesses a field of its own owner.
func judge(owned map[string]bool, behavior artifact.Behavior) []Breach {
	accessor, accesses := behavior.Accesses(owned)
	if !accesses {
		return nil
	}
	return []Breach{{
		Kind:   accessor.Kind,
		Owner:  behavior.OwnerType(),
		Method: behavior.Name,
		Field:  accessor.Field,
		At:     behavior.At,
	}}
}

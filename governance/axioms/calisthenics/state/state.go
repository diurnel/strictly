// Package state judges the axiom calisthenics/max-instance-variables: a type holds few
// instance variables.
package state

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/max-instance-variables"

// DefaultFields is Jeff Bay's limit: two instance variables per type.
const DefaultFields = 2

// Limit governs how many fields a struct may declare.
type Limit struct {
	maxFields int
}

// Allow sets the limit of fields per struct.
func Allow(maxFields int) Limit {
	if maxFields <= 0 {
		maxFields = DefaultFields
	}
	return Limit{maxFields: maxFields}
}

// exceededBy reports whether the number of fields goes past the limit.
func (l Limit) exceededBy(fields int) bool {
	return fields > l.maxFields
}

// Breach is a struct with more fields than the limit.
type Breach struct {
	Type   string
	Fields int
	Max    int
	At     artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	return fmt.Sprintf(
		"type '%s' holds %d instance variables (max %d); group the ones that change together into a type of their own",
		b.Type, b.Fields, b.Max,
	)
}

// Detect audits the structs declared in an Artifact against the Limit.
func Detect(limit Limit, target *artifact.Artifact) []Breach {
	if target == nil {
		return nil
	}
	var found []Breach
	for spec := range target.AllTypes() {
		found = append(found, limit.judge(spec)...)
	}
	return found
}

// judge returns the breach of a type, or nothing when it keeps within the limit.
func (l Limit) judge(spec artifact.TypeSpec) []Breach {
	fields := spec.FieldCount()
	if !l.exceededBy(fields) {
		return nil
	}
	return []Breach{{Type: spec.Name, Fields: fields, Max: l.maxFields, At: spec.At}}
}

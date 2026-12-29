// Package indentation judges the axiom calisthenics/one-level-indentation:
// one level of control Block per Behavior.
package indentation

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Breach is a Behavior that has turned into arrow code.
type Breach struct {
	Behavior    string
	ActualDepth int
	MaxAllowed  int
	At          artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	return fmt.Sprintf(
		"arrow code detected in '%s': indentation depth %d exceeds limit of %d; extract nested block into a cohesive helper",
		b.Behavior, b.ActualDepth, b.MaxAllowed,
	)
}

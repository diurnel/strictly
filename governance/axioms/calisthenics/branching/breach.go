// Package branching judges the axiom calisthenics/no-else: no else branch.
package branching

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Breach is an else branch where a guard clause should be.
type Breach struct {
	Behavior string
	At       artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	return fmt.Sprintf(
		"avoid 'else' in '%s': handle edge cases upfront with an early return (guard clause)",
		b.Behavior,
	)
}

// Package collections judges the axiom calisthenics/first-class-collections:
// every Collection has a type of its own, which owns all behavior over it.
package collections

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

var verbs = map[artifact.HandlingKind]string{
	artifact.HandlingMutation:    "mutated",
	artifact.HandlingIteration:   "iterated",
	artifact.HandlingAggregation: "aggregated",
}

// Breach is a Collection handled outside its dedicated type,
// or sharing a structure with other fields at the strict level.
type Breach struct {
	Collection string // Field with its owner (e.g. Cart.items)
	Scene      Scene  // Where and how the Collection was handled; empty when the breach is one of isolation
	Home       string // Dedicated type of the Collection; empty when it has none
	Companions int    // Other fields that share the structure (isolation)
	At         artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	if b.Scene.isEmpty() {
		return fmt.Sprintf(
			"collection '%s' shares its struct with %d other field(s); isolate it as the only field of a dedicated type",
			b.Collection, b.Companions,
		)
	}
	if b.Home == "" {
		return fmt.Sprintf(
			"collection '%s' is %s outside a First-Class Collection; wrap it in a dedicated type that owns this behavior",
			b.Collection, b.Scene,
		)
	}
	return fmt.Sprintf(
		"collection '%s' is %s outside its dedicated type '%s'; move this behavior into '%s'",
		b.Collection, b.Scene, b.Home, b.Home,
	)
}

// handedTo returns the breach as caused by the function that received the field.
func (b Breach) handedTo(routine string) Breach {
	b.Scene = b.Scene.handedTo(routine)
	return b
}

// Scene is the Handling of a Collection outside its Home: the Behavior that made it, its
// Nature and, when the Behavior handed the field over to another function, the function that
// performed it.
type Scene struct {
	Behavior string
	Kind     artifact.HandlingKind
	Through  string // Function that received the field and handled it; empty for a direct Handling
}

// isEmpty reports whether there was no Handling: the breach is one of isolation.
func (s Scene) isEmpty() bool {
	return s.Behavior == ""
}

// String describes the Handling and where it happens: in the Behavior itself, or in the function
// it handed the field over to (e.g. mutated in 'Add' through 'grow').
func (s Scene) String() string {
	if s.Through == "" {
		return fmt.Sprintf("%s in '%s'", verbs[s.Kind], s.Behavior)
	}
	return fmt.Sprintf("%s in '%s' through '%s'", verbs[s.Kind], s.Behavior, s.Through)
}

// handedTo returns the Handling as performed by the function that received the field.
func (s Scene) handedTo(routine string) Scene {
	s.Through = routine
	return s
}

func misplaced(behavior artifact.Behavior, handling artifact.Handling, possession artifact.Possession, home artifact.Identity) Breach {
	return Breach{
		Collection: possession.Label(),
		Scene:      Scene{Behavior: behavior.Name, Kind: handling.Kind},
		Home:       home.Name,
		At:         handling.At,
	}
}

func crowded(possession artifact.Possession) Breach {
	return Breach{
		Collection: possession.Label(),
		Companions: possession.Companions(),
		At:         possession.Field.At,
	}
}

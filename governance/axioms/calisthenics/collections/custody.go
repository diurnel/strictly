package collections

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/first-class-collections"

// Levels of strictness of the axiom: the default judges who handles the Collection;
// the strict one also requires a Direct Collection to be alone in its structure.
const (
	LevelDefault     = "default"
	LevelRestrictive = "restrictive"
)

// Custody is the Aggregate Root that governs who may handle a Collection
// and whether it may share a structure with other fields.
type Custody struct {
	isolated  bool
	entrusted map[artifact.Identity]bool
}

// Establish sets the Custody at the level asked for. The dedicated types are structures with auxiliary
// fields that the project accepts as the Home of their Direct Collections.
func Establish(level string, dedicated []artifact.Identity) (Custody, error) {
	if level != "" && level != LevelDefault && level != LevelRestrictive {
		return Custody{}, fmt.Errorf(
			"unknown level %q for %s (want %q or %q)", level, Axiom, LevelDefault, LevelRestrictive,
		)
	}
	entrusted := make(map[artifact.Identity]bool, len(dedicated))
	for _, id := range dedicated {
		entrusted[id] = true
	}
	return Custody{isolated: level == LevelRestrictive, entrusted: entrusted}, nil
}

// homeOf returns the one type allowed to handle the Collection of the field, if there is one.
func (c Custody) homeOf(possession artifact.Possession) (artifact.Identity, bool) {
	if !possession.HoldsDirectCollection() {
		return possession.CollectionType(), true
	}
	owner := possession.OwnerType()
	if !possession.IsOwned() {
		// A Direct Collection in a package-level variable belongs to no type.
		return artifact.Identity{}, false
	}
	if possession.Companions() == 0 || c.entrusted[owner] {
		return owner, true
	}
	return artifact.Identity{}, false
}

// permits reports whether the Behavior belongs to the Home of the Collection.
func (c Custody) permits(performer artifact.Identity, possession artifact.Possession) bool {
	home, exists := c.homeOf(possession)
	return exists && performer.Name != "" && performer == home
}

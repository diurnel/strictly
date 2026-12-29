package collections

import (
	"slices"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Detect audits an Artifact against the Custody: every Handling of a Collection field must
// happen in its dedicated type and, at the strict level, a Direct Collection must stand alone.
// The Project resolves types declared in other files and packages.
func Detect(custody Custody, project *artifact.Project, target *artifact.Artifact) []Breach {
	if project == nil || target == nil {
		return nil
	}

	var breaches []Breach
	for behavior := range target.AllBehaviors() {
		breaches = append(breaches, custody.misplacedIn(project, target, behavior)...)
	}
	if !custody.isolated {
		return breaches
	}
	for spec := range target.AllTypes() {
		breaches = append(breaches, crowdedIn(project, target, spec)...)
	}
	return breaches
}

func (c Custody) misplacedIn(project *artifact.Project, target *artifact.Artifact, behavior artifact.Behavior) []Breach {
	performer := artifact.Identity{Package: target.Package, Name: behavior.OwnerType()}

	var breaches []Breach
	for handling := range behavior.AllHandlings() {
		possession, found := project.Locate(target, handling.Subject)
		breaches = append(breaches, c.misplacedBy(performer, behavior, handling, possession, found)...)
	}
	for handover := range behavior.AllHandovers() {
		breaches = append(breaches, c.relayedBy(project, target, behavior, handover)...)
	}
	return breaches
}

// relayedBy returns the breach of a field handed over to a function that handles it, itself or
// another one it passes the field on to. Whoever performs the Handling answers for it: handing the
// Collection over to a method of its Home is allowed.
func (c Custody) relayedBy(
	project *artifact.Project,
	target *artifact.Artifact,
	behavior artifact.Behavior,
	handover artifact.Handover,
) []Breach {
	possession, found := project.Locate(target, handover.Subject)
	if !found || !possession.HoldsCollection() {
		return nil
	}
	offence, offended := c.strongestOffence(project.Relays(target, handover), possession)
	if !offended {
		return nil
	}
	home, _ := c.homeOf(possession)
	handling := artifact.Handling{Kind: offence.Kind, Subject: handover.Subject, At: handover.At}
	return []Breach{misplaced(behavior, handling, possession, home).handedTo(offence.Routine)}
}

// strongestOffence picks the strongest of the Handlings made outside the Home of the Collection.
func (c Custody) strongestOffence(relays []artifact.Relay, possession artifact.Possession) (artifact.Relay, bool) {
	var strongest artifact.Relay
	for _, relay := range relays {
		strongest = c.worse(strongest, relay, possession)
	}
	return strongest, strongest.Kind != ""
}

// worse returns the candidate when it is a stronger breach than the current one.
func (c Custody) worse(current, candidate artifact.Relay, possession artifact.Possession) artifact.Relay {
	if c.permits(candidate.Performer, possession) || !candidate.StrongerThan(current) {
		return current
	}
	return candidate
}

// misplacedBy returns the breach of a Handling, or nothing when it is allowed or not on a Collection.
func (c Custody) misplacedBy(
	performer artifact.Identity,
	behavior artifact.Behavior,
	handling artifact.Handling,
	possession artifact.Possession,
	found bool,
) []Breach {
	if !found || !possession.HoldsCollection() || c.permits(performer, possession) {
		return nil
	}
	home, _ := c.homeOf(possession)
	return []Breach{misplaced(behavior, handling, possession, home)}
}

// crowdedIn returns one breach for each Direct Collection that shares its structure with other fields.
func crowdedIn(project *artifact.Project, target *artifact.Artifact, spec artifact.TypeSpec) []Breach {
	offenders := slices.DeleteFunc(project.Possessions(target, spec), func(possession artifact.Possession) bool {
		return !possession.HoldsDirectCollection() || possession.Companions() == 0
	})
	breaches := make([]Breach, 0, len(offenders))
	for _, possession := range offenders {
		breaches = append(breaches, crowded(possession))
	}
	return breaches
}

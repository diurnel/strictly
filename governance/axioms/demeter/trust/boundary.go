// Package trust judges the axiom demeter/train-wreck: a Behavior does not talk to Strangers.
package trust

import "github.com/diurnel/strictly/governance/inspection/anatomy/artifact"

// Axiom identifies the axiom this package judges.
const Axiom = "demeter/train-wreck"

// Boundary is the Aggregate Root that governs how far an object may navigate through collaborators.
type Boundary struct {
	maxDepth    int
	allowFluent bool
}

// Establish sets the trust boundary of the Law of Demeter.
func Establish(maxDepth int, allowFluent bool) Boundary {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	return Boundary{
		maxDepth:    maxDepth,
		allowFluent: allowFluent,
	}
}

// encounter is a Chain before the Boundary: its Hops already resolved in the Project and what the
// Behavior that writes it possesses.
type encounter struct {
	chain         artifact.Chain
	hops          artifact.Hops
	behavior      artifact.Behavior
	ownedFields   map[string]bool
	fluentMethods map[string]bool
}

// depth measures how many Strangers the Chain crosses beyond an immediate friend.
func (b Boundary) depth(met encounter) int {
	if met.chain.IsPackageCall {
		return 0
	}
	if b.allowFluent && met.hops.StayOnReceiver(met.fluentMethods) {
		return 0
	}
	strangers := met.hops.Strangers()
	if met.behavior.ReachesOwnedField(met.chain, met.ownedFields) {
		return max(strangers-1, 0)
	}
	return strangers
}
